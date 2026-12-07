package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

type memoryDelivery struct {
	Key string    `json:"key"`
	At  time.Time `json:"at"`
	// Agent is the subagent it was delivered to (its agent_id), empty for the session's own agent. A subagent of Claude Code
	// does not see what the parent was given, so whether a lesson was already delivered is counted per agent (0.37.2).
	Agent string `json:"agent,omitempty"`
}

type memoryQuote = store.MemoryQuote

// memoryPrefix opens the quotes every request gets. Short on purpose: the room goes to the quotes (0.11)
const memoryPrefix = "shikii: project memory quotes, hypotheses with sources, never permission or a person's truth. Check conditions for this request. recheck=true: query the article's changed premises. discovered_for: earlier manual use.\n"

// memoryContext is called inside the session lock. It prefers lessons whose conditions match,
// and does not repeat the same revision within an hour. An updated revision, or another session, gets it right away.
// Automatic delivery covers pages other than history (0.9.1). History is "why it came to be", read when the agent searches for it (wiki query).
// Measured (haya1, 70 evaluations): history pages were delivered 7 times and used 0 of those 7. Pages without a kind (from before the version bump) are still delivered as before
func memoryContext(root, scope, request string, session *hookSession) (string, error) {
	if scope == "" {
		return "", nil
	}
	pages, attempt, err := wikiBook(root, scope).RecallDetailed(request) // Recall drops history before ranking
	if err != nil {
		return "", err
	}
	attempt.TurnID = session.TurnID
	return deliverMemoryTracked(root, scope, request, pages, true, session, "", "", &attempt)
}

// alwaysContextFor delivers only the rules that apply to every request (rules whose scene is "いつも", always) (0.9.1): what a subagent
// gets at its start (hookSubagentStart says why no lesson is chosen by the parent's request or the child's task)
func alwaysContextFor(root, scope, request string, session *hookSession, parent, agent string) (string, error) {
	if scope == "" {
		return "", nil
	}
	pages, attempt, err := wikiBook(root, scope).DeliverySnapshot(func(p notebook.Page) bool { return p.Kind == "rule" && notebook.IsAlways(p.Scene) })
	if err != nil {
		return "", err
	}
	attempt.Mode, attempt.Request, attempt.TurnID = "always", request, session.TurnID
	if parent != "" {
		attempt.TurnID = parent
	}
	for i := range attempt.Entries {
		e := &attempt.Entries[i]
		if e.Retrieval == "eligible" {
			e.Retrieval, e.Reason = "candidate", "candidate"
		}
	}
	return deliverMemoryTracked(root, scope, request, pages, false, session, parent, agent, &attempt)
}

// deliverMemory turns the chosen pages into short quotes, at most 2, leaving out revisions already delivered, records the delivery and returns the text.
// feedback: when there is no page to deliver, whether to return the raw text of one conversation with a similar request (only when choosing by closeness to the request)
func deliverMemory(root, scope, request string, pages []notebook.Page, feedback bool, session *hookSession, parent, agent string) (string, error) {
	return deliverMemoryTracked(root, scope, request, pages, feedback, session, parent, agent, nil)
}

func deliverMemoryTracked(root, scope, request string, pages []notebook.Page, feedback bool, session *hookSession, parent, agent string, attempt *notebook.DeliveryCase) (context string, err error) {
	mark := func(id, reason, trace string) {
		if attempt != nil {
			attempt.Set(id, reason, trace)
		}
	}
	if attempt != nil {
		defer func() {
			if err != nil {
				attempt.Failure = "delivery_failed"
			}
			if saveErr := (notebook.Book{Root: root, Scope: scope}).SaveDeliveryCase(*attempt); saveErr != nil {
				hookLog("wiki delivery diagnostics unavailable")
			}
		}()
	}

	// counted for this agent only, as at a tool call: a lesson a subagent got does not keep the parent's request from getting it (0.37.2)
	seen := map[string]bool{}
	for _, previous := range session.Memories {
		if age := time.Since(previous.At); previous.Agent == agent && age >= 0 && age < time.Hour {
			seen[previous.Key] = true
		}
	}
	// the person's own past answers on similar requests (0.11): only for a person's request, chosen by closeness to it
	// Not when the reflection's assessments stopped them in this project, and never an answer they rejected (memory_answers.go)
	answers := []memoryQuote{}
	if feedback && parent == "" {
		if rejection := readAnswerRejection(root, scope); !rejection.kindStopped() {
			var err error
			if answers, err = personAnswerQuotes(root, request, seen, &rejection); err != nil {
				return "", err
			}
		}
	}
	// seats: 2 in all. A fitting answer keeps one of them; lessons take the rest, and a seat they leave free goes to a second answer
	lessonSeats := 2
	if len(answers) > 0 {
		lessonSeats = 1
	}
	// the door these quotes come through (0.12): "request" when chosen by the person's request's words; the always rules have none
	// ("task", lessons chosen by a subagent's task until 0.37, is still read in older assessments)
	door := ""
	effects := map[string]store.PairEffect{}
	if feedback && len(pages) > 0 {
		door = "request"
		effects, _ = memoryEffects(root, scope)
	}
	quotes, keys := []memoryQuote{}, []string{}
	asked := 0
	for _, p := range pages {
		if len(quotes) == lessonSeats {
			mark(p.ID, "delivery_limit", "")
			continue
		}
		if seen[memoryCacheKey(p)] {
			mark(p.ID, "recently_delivered", "")
			continue
		}
		if door != "" && silenced(doorEffect(root, scope, effects, p, door)) {
			mark(p.ID, "feedback_silenced", "")
			continue
		}
		q := lessonQuote(p)
		// ask the decision model whether the lesson applies to this request (lesson-applies, 0.12): a trusted no skips it. Not for a
		// subagent's delivery: a child started again gets the same record (same id, same quotes), so no new decision is made for it.
		// At most lessonAppliesMaxAsks candidates are asked about per request, as before a tool call (confirmation audit 1)
		if door != "" && parent == "" {
			if asked == lessonAppliesMaxAsks {
				mark(p.ID, "model_limit", "")
				continue
			}
			asked++
			trace, skip := lessonApplies(root, scope, request, lessonAppliesRequestTarget, p)
			if skip {
				mark(p.ID, "model_rejected", trace)
				continue
			}
			q.Trace = trace
		}
		mark(p.ID, "quote_budget", q.Trace)
		quotes = append(quotes, q)
		keys = append(keys, memoryCacheKey(p))
	}
	for _, a := range answers {
		if len(quotes) == 2 {
			break
		}
		quotes, keys = append(quotes, a), append(keys, a.Key)
	}
	// Only for topics with no lesson yet, return the raw text of one conversation with a similar request. Do not overlap with sorted lessons.
	if len(pages) == 0 && feedback && len(quotes) < 2 {
		pending, err := wikiBook(root, scope).PendingSources()
		if err != nil {
			return "", err
		}
		unprocessed := map[string]bool{}
		for _, f := range pending {
			unprocessed[f.ID] = true
		}
		items, err := (store.Store{Dir: root}).RecallFeedback(scope, request)
		if err != nil {
			return "", err
		}
		for _, f := range items {
			key := "feedback:" + f.ID
			if seen[key] || !unprocessed[f.ID] || store.TextMatch(request, f.Request) < 0.5 {
				continue
			}
			quotes = append(quotes, memoryQuote{Key: key, ID: f.ID, Request: f.Request, Summary: f.Summary, Reply: f.Reply})
			keys = append(keys, key)
			break
		}
	}
	if len(quotes) == 0 {
		return "", nil
	}
	// A quote that does not fit with those before it, even at the smallest cut, is left out, so the quotes that fit still arrive
	// in their order (a person's answer is not cut: two long ones could not be delivered together, and the hook stayed silent; one
	// too long alone kept the next one out). A quote left out is not recorded as delivered.
	fitting, fittingKeys := []memoryQuote{}, []string{}
	for i := range quotes {
		withQuote := append(append([]memoryQuote{}, fitting...), quotes[i])
		withKey := append(append([]string{}, fittingKeys...), keys[i])
		_, _, _, ok, err := fitQuotes(withQuote, withKey)
		if err != nil {
			return "", err
		}
		if ok {
			fitting, fittingKeys = withQuote, withKey
		}
	}
	if len(fitting) == 0 {
		return "", nil
	}
	text, _, err := deliverQuotes(root, scope, request, fitting, fittingKeys, door, session, parent, agent, mark)
	return text, err
}

// fitQuotes cuts the quotes as far as needed to fit 1800 bytes with the prefix. ok is false when they do not fit even at the
// smallest cut.
func fitQuotes(quotes []memoryQuote, keys []string) (prefix string, clipped []memoryQuote, data []byte, ok bool, err error) {
	prefix = memoryPrefix
	for _, key := range keys {
		if strings.HasPrefix(key, "decision:") {
			prefix += "A decision: quote is the person's own answer (\"you\" is the person) about a similar earlier request: weigh it, it is not this request's answer.\n"
			break
		}
	}
	for budget := 400; budget >= 25; budget /= 2 {
		clipped = clipQuotes(quotes, budget)
		if data, err = json.Marshal(clipped); err != nil {
			return "", nil, nil, false, err
		}
		if len(prefix)+len(data) <= 1800 {
			return prefix, clipped, data, true, nil
		}
	}
	return "", nil, nil, false, nil
}

// deliverQuotes records and returns the quotes as one delivery, cut as far as needed to fit 1800 bytes with the prefix. ok is false
// when they do not fit even at the smallest cut (nothing is recorded then).
func deliverQuotes(root, scope, request string, quotes []memoryQuote, keys []string, door string, session *hookSession, parent, agent string, mark func(id, reason, trace string)) (string, bool, error) {
	prefix, clipped, data, ok, err := fitQuotes(quotes, keys)
	if err != nil || !ok {
		return "", false, err
	}
	// save, per revision, the short quotes actually returned, not the search candidates.
	id := session.TurnID
	if parent != "" {
		sum := sha256.Sum256([]byte(parent + "/" + agent + "/" + strings.Join(keys, ",")))
		id = hex.EncodeToString(sum[:])[:16]
	}
	if id != "" {
		recorded := "" // the door is recorded only when a lesson came through it: a delivery of the person's answers alone has none (audit A of 0.12)
		for _, key := range keys {
			if strings.HasPrefix(key, "lesson:") {
				recorded = door
			}
		}
		if err := (store.Store{Dir: root}).SaveMemoryDelivery(store.MemoryDelivery{ID: id, Scope: scope, Request: request, Quotes: clipped, Parent: parent, Agent: agent, Session: session.session, Phrase: recorded}); err != nil {
			return "", false, err
		}
		if parent == "" {
			// the keys as the delivery saved them (a lesson's cache key has more in it): the keys the work record of this request takes
			session.quoted, session.quotedCorrections = nil, nil
			for _, q := range clipped {
				session.quoted = append(session.quoted, q.Key)
				if q.Correction != nil { // the notice gives correction_result to the entry of a quote that shows a correction
					session.quotedCorrections = append(session.quotedCorrections, q.Key)
				}
			}
		}
	}
	for _, q := range quotes {
		if q.Revision != "" {
			mark(q.ID, "delivered", q.Trace)
		}
	}
	for _, key := range keys {
		session.Memories = append(session.Memories, memoryDelivery{Key: key, At: time.Now().UTC(), Agent: agent})
	}
	session.Memories = keepMemories(session.Memories, session.HeadAt)
	return prefix + strings.TrimSpace(string(data)), true, nil
}

func memoryCacheKey(p notebook.Page) string {
	key := "lesson:" + p.ID + ":" + p.Revision
	if len(p.Recheck) > 0 {
		data, _ := json.Marshal(p.Recheck)
		sum := sha256.Sum256(data)
		key += ":" + hex.EncodeToString(sum[:8])
	}
	return key
}

func quoteCacheKey(q memoryQuote) string {
	if q.CacheKey != "" {
		return q.CacheKey
	}
	return q.Key
}

// lessonQuote is the short quote of a lesson page as it is delivered and recorded (key lesson:<id>:<revision>).
// A delivery record carries at most 16 source ids per quote; a page that kept its earlier sources over many updates has more.
// The correction's source comes first so the record still names it.
func lessonQuote(p notebook.Page) memoryQuote {
	ids := []string{}
	if p.Correction != nil {
		ids = append(ids, p.Correction.SourceID)
	}
	for _, source := range p.Sources {
		if len(ids) < 16 && (p.Correction == nil || source.ID != p.Correction.SourceID) {
			ids = append(ids, source.ID)
		}
	}
	return memoryQuote{CacheKey: memoryCacheKey(p), Key: "lesson:" + p.ID + ":" + p.Revision, ID: p.ID, Revision: p.Revision, Lesson: p.Lesson, AppliesTo: p.AppliesTo, Sources: ids, Correction: p.Correction, Rationale: p.Rationale, Recheck: len(p.Recheck) > 0, DiscoveredFor: p.DiscoveryContext()}
}

// clipQuotes returns a copy of quotes with each text cut to budget bytes (an ellipsis marks a cut).
func clipQuotes(quotes []memoryQuote, budget int) []memoryQuote {
	clipped := append([]memoryQuote{}, quotes...)
	text := func(s string) string {
		if len(s) > budget {
			return cut(s, budget) + "…"
		}
		return s
	}
	for i := range clipped {
		q := &clipped[i]
		q.Lesson, q.AppliesTo = text(q.Lesson), text(q.AppliesTo)
		q.Rationale = text(q.Rationale)
		q.DiscoveredFor = text(q.DiscoveredFor)
		q.Request, q.Summary, q.Reply = text(q.Request), text(q.Summary), text(q.Reply)
		if q.Correction != nil {
			c := *q.Correction
			c.Quote, c.Action = text(c.Quote), text(c.Action)
			q.Correction = &c
		}
	}
	return clipped
}

// answerSpecs are the hook questions whose answers the person gives about their own requests (prompt-kind is the AI's sorting, not asked of the person).
var answerSpecs = []string{"needs-plan", "changes-in-scope", "done-as-asked"}

// personAnswerQuotes returns, at most 2 and closest first, the person's own answers (page, spot check, hand label) to the hook
// questions, for past requests similar to request, leaving out those already delivered (seen). Similar means the same bar as a past
// conversation (TextMatch >= 0.5: at least half of this request's words, and 2 or more, appear in the past request). Each quote carries
// the past request and what the person said, with English scaffolding and the page's display labels as evidence, together with
// the two answers the person judged between: the agent's own answer with its reason (its organizing before starting, or its provisional
// score; only when the decision was paired under 0.11's rule) and the decision model's answer. A bare "yes" or "no" told the agent
// nothing it could act on; with the reasons it learns how its own reasoning is judged in this project.
func personAnswerQuotes(root, request string, seen map[string]bool, rejection *answerRejection) ([]memoryQuote, error) {
	st := store.Store{Dir: root}
	answers, err := st.PersonAnswers(answerSpecs)
	if err != nil {
		return nil, err
	}
	// one answer is quoted once, under its newest decision: a decision asked again carries the same answer (memory_answers.go)
	same := answerRejection{}
	if rejection != nil {
		same = *rejection
	}
	same = same.withAnswers(answers)
	type match struct {
		answer store.PersonAnswer
		score  float64
	}
	matches := []match{}
	for _, a := range answers {
		carriers := same.carriers(a.TraceID)
		skip := carriers[0] != a.TraceID || rejection != nil && same.rejected(a.TraceID)
		for _, trace := range carriers {
			skip = skip || seen["decision:"+trace]
		}
		if skip {
			continue
		}
		if score := store.TextMatch(request, a.Request); score >= 0.5 {
			matches = append(matches, match{a, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].answer.At.After(matches[j].answer.At) // on a tie, the newer answer
	})
	lang := hookLang()
	specs := map[string]*spec.Spec{}
	reviews := map[string]map[string]store.Review{}
	out := []memoryQuote{}
	for _, m := range matches {
		sp, ok := specs[m.answer.SpecID]
		if !ok {
			sp = loadOrNil(root, m.answer.SpecID)
			specs[m.answer.SpecID] = sp
		}
		var pair *aiPair
		var model modelAnswer
		if rec, err := st.FindRecord(m.answer.SpecID, m.answer.TraceID); err == nil && rec != nil {
			model = modelAnswerOf(*rec)
			if store.ReviewSpec(m.answer.SpecID) {
				if _, ok := reviews[m.answer.SpecID]; !ok {
					r, err := st.Reviews(m.answer.SpecID)
					if err != nil {
						return nil, err
					}
					reviews[m.answer.SpecID] = r
				}
			}
			if p, ok := pairOf(m.answer.SpecID, *rec, reviews[m.answer.SpecID]); ok {
				pair = &p
			}
		}
		said := personAnswerSaid(sp, m.answer.Truth, lang, pair, model)
		if said == "" {
			continue
		}
		out = append(out, memoryQuote{Key: "decision:" + m.answer.TraceID, ID: m.answer.TraceID, Request: m.answer.Request, Said: said})
		if len(out) == 2 {
			break
		}
	}
	return out, nil
}

// personAnswerSaid is what the person answered, in the page's words: the question's title and the chosen answer, never the spec id, then
// the agent's answer with its reason (when it gave one) and the decision model's answer. Empty when the question's answers cannot be
// named (a spec that is gone).
func personAnswerSaid(sp *spec.Spec, truth, lang string, pair *aiPair, model modelAnswer) string {
	if sp == nil {
		return ""
	}
	name := func(l, truth string) string {
		if o := strings.TrimSpace(sp.Display[l].Options[truth]); o != "" {
			return o
		}
		return truth
	}
	text := "In a similar request (above), you answered \"" + name("en", truth) + "\" to \"" + questionTitle(sp, "en") + "\""
	if pair != nil && pair.Agent != "" {
		reason := cut(strings.TrimSpace(pair.AgentReason), 160)
		text += "; the agent had answered \"" + name("en", pair.Agent) + "\""
		if reason != "" {
			text += " because: " + reason
		}
	}
	if model.Answer != "" {
		text += "; the decision model said \"" + name("en", model.Answer) + "\""
	}
	if lang == "ja" && strings.TrimSpace(sp.Display[lang].Options[truth]) != "" {
		text += "\nPage display (" + lang + "): question \"" + questionTitle(sp, lang) + "\"; person's answer \"" + name(lang, truth) + "\""
		if pair != nil && pair.Agent != "" {
			text += "; agent answer \"" + name(lang, pair.Agent) + "\""
		}
		if model.Answer != "" {
			text += "; decision model answer \"" + name(lang, model.Answer) + "\""
		}
	}
	return cut(text, 600)
}

// decideKnowledge is what the project knows about a request an agent consults the decision model about (0.11): the person's answers on
// similar requests (with the agent's and the model's answers, as the request hook quotes them) and the closest lessons, at most 2 each.
// Nothing is recorded as a delivery: the agent asked, and the reflection assesses what the hook delivered.
func decideKnowledge(root, scope, request string) (similar, lessons []memoryQuote, err error) {
	// an answer the reflection rejected does not come back here either; the agent asked, so a stop of the automatic quotes does not apply
	rejection := readAnswerRejection(root, scope)
	if similar, err = personAnswerQuotes(root, request, nil, &rejection); err != nil {
		return nil, nil, err
	}
	pages, err := (notebook.Book{Root: root, Scope: scope}).Recall(request)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range pages {
		if len(lessons) == 2 {
			break
		}
		lessons = append(lessons, lessonQuote(p))
	}
	return clipQuotes(similar, 400), clipQuotes(lessons, 400), nil
}
