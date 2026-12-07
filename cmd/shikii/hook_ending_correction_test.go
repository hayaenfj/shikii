package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// A lesson that quotes a person's correction takes one field more in the work record of the conversation's own agent:
// correction_result, whether the work went the way the correction says. It is the number behind the corrections line of the status.
// A real agent that was given only the memory form {ref,result} wrote result: helpful for a correction and no correction_result, and
// the store kept unknown. The notice of the request now gives a quote that carries a correction the field and one sentence that says
// what it takes, and the lessons_to_assess of a reply says the same while such a lesson is left to assess. A request none of whose
// quotes carries a correction gets exactly the words it got before.

// correctionSentenceWanted is the sentence as the notice and the reply say it, written out here so that a change of its words in
// the code is a change of this test.
const correctionSentenceWanted = ` A quote that carries a correction also takes correction_result: followed, repeated, not_applicable or unknown (whether the work went the way the correction says; followed needs decision and evidence).`

const (
	correctionKeyA = "lesson:0123456789abcdef:fedcba9876543210"
	correctionKeyB = "lesson:fedcba9876543210:0123456789abcdef"
)

// memorySentenceBefore is the memory sentence of the notice as it was before the field existed, for the two keys above.
const memorySentenceBefore = ` With that record send memory:[{"ref":"` + correctionKeyA + `","result":"..."},{"ref":"` + correctionKeyB + `","result":"..."}] for the quotes delivered to you before this request, replacing each "..." with helpful, unused, harmful or unknown (helpful and harmful also take decision and evidence, as text).`

// The entry of a quote that carries a correction has correction_result, the entry of any other quote does not, and one sentence
// follows the memory sentence whatever the number of such quotes.
func TestEndingHintsGiveCorrectionResultOnlyToAQuoteThatCarriesACorrection(t *testing.T) {
	plainA := `{"ref":"` + correctionKeyA + `","result":"..."}`
	plainB := `{"ref":"` + correctionKeyB + `","result":"..."}`
	withA := `{"ref":"` + correctionKeyA + `","result":"...","correction_result":"..."}`
	withB := `{"ref":"` + correctionKeyB + `","result":"...","correction_result":"..."}`
	head, tail := ` With that record send memory:[`, `] for the quotes delivered to you before this request, replacing each "..." with helpful, unused, harmful or unknown (helpful and harmful also take decision and evidence, as text).`
	for _, c := range []struct {
		name  string
		hints endingHints
		want  string
	}{
		{"the second quote carries one", endingHints{quotes: []string{correctionKeyA, correctionKeyB}, corrections: []string{correctionKeyB}}, head + plainA + "," + withB + tail + correctionSentenceWanted},
		{"the first quote carries one", endingHints{quotes: []string{correctionKeyA, correctionKeyB}, corrections: []string{correctionKeyA}}, head + withA + "," + plainB + tail + correctionSentenceWanted},
		{"both carry one, and the sentence is said once", endingHints{quotes: []string{correctionKeyA, correctionKeyB}, corrections: []string{correctionKeyA, correctionKeyB}}, head + withA + "," + withB + tail + correctionSentenceWanted},
		{"one quote only", endingHints{quotes: []string{correctionKeyA}, corrections: []string{correctionKeyA}}, head + withA + tail + correctionSentenceWanted},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.hints.text(); got != c.want {
				t.Errorf("the memory sentence of the notice:\n got %s\nwant %s", got, c.want)
			}
			if got := strings.Count(c.hints.text(), correctionSentenceWanted); got != 1 {
				t.Errorf("the correction sentence is said %d times, want once", got)
			}
		})
	}
	t.Run("the sentence stands before the grouping sentence", func(t *testing.T) {
		h := endingHints{quotes: []string{correctionKeyA, correctionKeyB}, corrections: []string{correctionKeyB}, grouping: true}
		grouping := endingHints{grouping: true}.text()
		if got, want := h.text(), head+plainA+","+withB+tail+correctionSentenceWanted+grouping; got != want {
			t.Errorf("the memory sentence, the correction sentence and then the grouping sentence:\n got %s\nwant %s", got, want)
		}
	})
}

// With no quote that carries a correction the sentences are the words they were before, byte for byte. A key named as a correction
// that is not among the quotes changes nothing either: the notice names a quote it does not name no field for.
func TestEndingHintsWithoutACorrectionAreWordForWordAsBefore(t *testing.T) {
	both := []string{correctionKeyA, correctionKeyB}
	for _, c := range []struct {
		name  string
		hints endingHints
		want  string
	}{
		{"no correction", endingHints{quotes: both}, memorySentenceBefore},
		{"an empty list of corrections", endingHints{quotes: both, corrections: []string{}}, memorySentenceBefore},
		{"a correction that is not among the quotes", endingHints{quotes: both, corrections: []string{"lesson:aaaaaaaaaaaaaaaa:bbbbbbbbbbbbbbbb"}}, memorySentenceBefore},
		{"corrections and no quote", endingHints{corrections: []string{correctionKeyA}}, ""},
		{"nothing", endingHints{}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.hints.text(); got != c.want {
				t.Errorf("the sentences the hints add:\n got %q\nwant %q", got, c.want)
			}
		})
	}
	// the three notices carry exactly the text they carried before when no quote carries a correction
	for name, notice := range map[string]func(endingHints) string{
		"planning":  func(h endingHints) string { return planningNoticeWith("session", "0123456789abcdef", h) },
		"reasoning": func(h endingHints) string { return reasoningNoticeWith("session", "0123456789abcdef", h) },
		"prepared":  func(h endingHints) string { return hookPreparedNotice("session", "0123456789abcdef", h) },
	} {
		before := notice(endingHints{quotes: both})
		after := notice(endingHints{quotes: both, corrections: []string{}})
		if before != after || !strings.Contains(before, memorySentenceBefore) || strings.Contains(before, "correction_result") {
			t.Errorf("the %s notice with no correction is as before:\n%s", name, before)
		}
	}
}

// The sentences of the hints stay short with corrections too. Measured at the widest notice: two quotes (a lesson's key is the longest
// key), both carrying a correction, with the grouping sentence. The memory sentence and the correction sentence together measure 595
// bytes (the correction sentence alone 201); the notice grows by 915 with everything, against the notice with no hints. The limits leave
// a few words of room.
func TestTheSentencesTheHintsAddStayShortWithCorrections(t *testing.T) {
	const maxMemoryWithCorrections, maxAddedWithCorrections = 605, 925
	widest := endingHints{quotes: []string{correctionKeyA, correctionKeyB}, corrections: []string{correctionKeyA, correctionKeyB}, grouping: true}
	memory := endingHints{quotes: widest.quotes, corrections: widest.corrections}.text()
	if n := len(memory); n > maxMemoryWithCorrections {
		t.Errorf("the memory sentence with the correction sentence is %d bytes, over %d: %s", n, maxMemoryWithCorrections, memory)
	}
	for name, grown := range map[string]int{
		"planning":  len(planningNoticeWith("session", "0123456789abcdef", widest)) - len(planningNoticeWith("session", "0123456789abcdef", endingHints{})),
		"reasoning": len(reasoningNoticeWith("session", "0123456789abcdef", widest)) - len(reasoningNoticeWith("session", "0123456789abcdef", endingHints{})),
		"prepared":  len(hookPreparedNotice("session", "0123456789abcdef", widest)) - len(hookPreparedNotice("session", "0123456789abcdef", endingHints{})),
	} {
		if grown > maxAddedWithCorrections {
			t.Errorf("the %s notice grows by %d bytes with both hints and corrections, over %d", name, grown, maxAddedWithCorrections)
		}
	}
	// negative: the limit can be exceeded. A key that no delivery has (a third quote) would put the sentence over it
	third := "lesson:0123456789abcdef:0123456789abcdef"
	wider := endingHints{quotes: append(append([]string{}, widest.quotes...), third), corrections: append(append([]string{}, widest.corrections...), third)}.text()
	if len(wider) <= maxMemoryWithCorrections {
		t.Errorf("a third quote puts the memory sentence over its limit: %d bytes, limit %d", len(wider), maxMemoryWithCorrections)
	}
}

// endingCorrectionSetup is endingSetup for a project in which the lesson about indenting carries a person's correction: the words
// "use tabs" find that lesson (corrected) and the one about generated files (plain), and no other. The correction quotes the reply of
// a conversation the project has (what a correction has to quote).
func endingCorrectionSetup(t *testing.T, flow endingFlow) (f *endingFixture, plain, corrected string) {
	t.Helper()
	var repo, root string
	if flow.planning {
		repo, root, _ = planningFixture(t)
	} else {
		repo = gitRepo(t)
		root = hookEnv(t, fakeAgentModel(t, func(string) float64 { return .9 }), repo)
	}
	t.Chdir(repo)
	scope := feedbackScope(repo)
	f = &endingFixture{repo: repo, root: root, flow: flow, h: newServer(serveOpts{storeDir: root, projectScope: scope}), book: notebook.Book{Root: root, Scope: scope}}
	st := store.Store{Dir: root}
	source, _ := reviewSeed(t, st, scope, 1)
	reply := ""
	feedback, err := st.RecentFeedback(scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range feedback {
		if item.ID == source {
			reply = item.Reply
		}
	}
	if reply == "" {
		t.Fatal("precondition: the source conversation has the person's reply, which a correction quotes")
	}
	ingest := func(title, lesson, appliesTo string, correction *store.Correction) string {
		page, err := f.book.Ingest(notebook.Draft{Sources: []string{source}, Title: title, Lesson: lesson, Kind: "rule", Scene: "when editing the export", AppliesTo: appliesTo, Correction: correction})
		if err != nil {
			t.Fatalf("%s: %v", title, err)
		}
		return "lesson:" + page.Page.ID + ":" + page.Page.Revision
	}
	corrected = ingest("Indent with tabs", "Use tabs, not spaces, to indent the export code.", "use tabs when indenting the export code", &store.Correction{SourceID: source, Quote: reply, Action: "Check that the export code is indented with tabs."})
	plain = ingest("Tabs in generated files", "Use tabs there too: generated export files keep their tabs.", "use tabs in generated export files", nil)
	// two lessons on other topics, so that a word the two tab lessons share is rare among the pages
	ingest("Name release branches", "Name a release branch after its version.", "naming a release branch", nil)
	ingest("Sign commits", "Sign every commit that is pushed.", "signing a commit before a push", nil)
	return f, plain, corrected
}

// deliveredQuotes are the quotes the context shows the agent as the delivery shows them: the key and whether the quote has a correction.
func deliveredQuotes(t *testing.T, context string) map[string]bool {
	t.Helper()
	at := strings.Index(context, memoryPrefix)
	if at < 0 {
		t.Fatalf("the context delivers no quote:\n%s", context)
	}
	line, _, _ := strings.Cut(context[at+len(memoryPrefix):], "\n")
	var quotes []struct {
		Key        string          `json:"key"`
		Correction json.RawMessage `json:"correction"`
	}
	if err := json.Unmarshal([]byte(line), &quotes); err != nil {
		t.Fatalf("the quotes the context shows are not JSON: %v\n%s", err, line)
	}
	out := map[string]bool{}
	for _, q := range quotes {
		out[q.Key] = len(q.Correction) > 0
	}
	return out
}

// noticeMemoryLine is the line of the context from the memory sentence to the end of the notice's paragraph ("" when there is none),
// so that a failure shows the sentence and not the whole context.
func noticeMemoryLine(context string) string {
	_, rest, found := strings.Cut(context, "With that record send memory:[")
	if !found {
		return ""
	}
	line, _, _ := strings.Cut(rest, "\n")
	return "With that record send memory:[" + line
}

// Delivered a lesson that carries a correction and one that does not, the hook's notice gives correction_result to the first entry
// only, with the sentence, in every notice the hook writes (planning or reasoning, the work prepared by the hook or not).
func TestTheNoticeGivesCorrectionResultToTheQuoteThatCarriesACorrection(t *testing.T) {
	for _, flow := range endingFlows {
		t.Run(flow.name, func(t *testing.T) {
			f, plain, corrected := endingCorrectionSetup(t, flow)
			f.first(t)
			context := f.request(t, endingShort)
			delivered := deliveredQuotes(t, context)
			if len(delivered) != 2 || !delivered[corrected] || delivered[plain] {
				t.Fatalf("precondition: the delivery has the corrected lesson (with its correction) and the plain one (without): %v\ncorrected %s\nplain %s", delivered, corrected, plain)
			}
			entries := []string{}
			for _, key := range quoteKeys(t, context) {
				if key == corrected {
					entries = append(entries, fmt.Sprintf(`{"ref":%q,"result":"...","correction_result":"..."}`, key))
				} else {
					entries = append(entries, fmt.Sprintf(`{"ref":%q,"result":"..."}`, key))
				}
			}
			want := "memory:[" + strings.Join(entries, ",") + `] for the quotes delivered to you before this request, replacing each "..." with helpful, unused, harmful or unknown (helpful and harmful also take decision and evidence, as text).` + correctionSentenceWanted
			if !strings.Contains(context, want) {
				t.Errorf("the notice gives the memory form with correction_result on the corrected quote's entry only, and then the sentence:\n got %s\nwant %s", noticeMemoryLine(context), want)
			}
			if n := strings.Count(context, `"correction_result":"..."`); n != 1 {
				t.Errorf("one entry of the form has correction_result, not %d:\n%s", n, noticeMemoryLine(context))
			}
			if n := strings.Count(context, correctionSentenceWanted); n != 1 {
				t.Errorf("the correction sentence is in the context %d times, want once", n)
			}
		})
	}
}

// recordFor is the work object of a record that ends the request: the ids the notice carries (or, for a request the hook did not
// prepare, the receipt of the preparation the agent makes), a result, and the memory entries given.
func recordFor(t *testing.T, f *endingFixture, context string, memory []map[string]any) map[string]any {
	t.Helper()
	var work map[string]any
	if err := json.Unmarshal([]byte(noticeIDs(t, context)), &work); err != nil {
		t.Fatal(err)
	}
	work["result"] = map[string]any{"changed": "Nothing.", "checked": "Read the export."}
	if !f.flow.prepared {
		prepared := endingEntries["MCP"](t, f, "prepare", map[string]any{"session_id": work["session_id"], "turn_id": work["turn_id"], "query": "use tabs"})
		delete(work, "session_id")
		delete(work, "turn_id")
		work["receipt"] = prepared["receipt"]
	}
	if memory != nil {
		work["memory"] = memory
	}
	return work
}

// followedEntry and unusedEntry are the entries of a record for a lesson that carries a correction and one that does not.
func followedEntry(key string) map[string]any {
	return map[string]any{"ref": key, "result": "helpful", "decision": "Indented the export code with tabs.", "evidence": "The synthetic check showed tabs in the indentation.", "correction_result": "followed"}
}

func unusedEntry(key string) map[string]any { return map[string]any{"ref": key, "result": "unused"} }

// The record the notice describes for a correction (its entry filled in from the form) is saved with the correction result, and the
// delivery's assessment says followed. Before, the entry had no correction_result to fill in and the store kept unknown.
func TestTheRecordTheNoticeDescribesSavesTheCorrectionResult(t *testing.T) {
	for _, flow := range endingFlows {
		t.Run(flow.name, func(t *testing.T) {
			f, _, corrected := endingCorrectionSetup(t, flow)
			f.first(t)
			context := f.request(t, endingLong)
			if delivered := deliveredQuotes(t, context); len(delivered) != 2 || !delivered[corrected] {
				t.Fatalf("precondition: the corrected lesson and the plain one are delivered: %v", delivered)
			}
			// the form of the notice, the entry that has correction_result filled in as the sentence says
			_, rest, found := strings.Cut(context, "With that record send memory:")
			if !found {
				t.Fatalf("the notice gives no memory form:\n%s", context)
			}
			var form []map[string]any
			if err := json.NewDecoder(strings.NewReader(rest)).Decode(&form); err != nil {
				t.Fatalf("the memory form the notice gives is not JSON: %v\n%.300s", err, rest)
			}
			memory := []map[string]any{}
			for _, entry := range form {
				if _, has := entry["correction_result"]; has != (entry["ref"] == corrected) {
					t.Fatalf("correction_result is in the entry of the corrected quote only: %v", entry)
				}
				if entry["ref"] == corrected {
					memory = append(memory, followedEntry(corrected))
				} else {
					memory = append(memory, unusedEntry(entry["ref"].(string)))
				}
			}
			reply := endingEntries["MCP"](t, f, "record", recordFor(t, f, context, memory))
			if reply["complete"] != true || reply["errors"] != nil {
				t.Fatalf("the record the notice describes is saved whole: %v", reply)
			}
			if left, listed := reply["lessons_to_assess"]; listed {
				t.Errorf("no lesson is left to assess after that record: %v", left)
			}
			report, err := (store.Store{Dir: f.root}).MemoryReport(feedbackScope(f.repo))
			if err != nil {
				t.Fatal(err)
			}
			turn := loadSession(f.root, "ending").TurnID
			saw := false
			for _, o := range report.All {
				if o.SourceID != turn || o.Quote.Key != corrected {
					continue
				}
				saw = true
				if o.Assessment == nil || o.Assessment.Result != "helpful" || o.Assessment.CorrectionResult != "followed" {
					t.Errorf("the corrected lesson is assessed helpful and followed: %+v", o.Assessment)
				}
			}
			if !saw {
				t.Errorf("the delivery of the corrected lesson to this request is in the report")
			}
		})
	}
}

// lessons_to_assess says the correction sentence after its words exactly while a lesson that carries a correction is left to assess,
// and its words are what they were before when only plain lessons are left.
func TestLessonsToAssessGivesTheCorrectionSentenceOnlyWhileACorrectionIsLeft(t *testing.T) {
	for _, flow := range []endingFlow{endingFlows[0], endingFlows[3]} {
		for _, c := range []struct {
			name     string
			assess   func(plain, corrected string) []map[string]any // nil: no memory in the record
			wantLeft int
			sentence bool
		}{
			{"nothing assessed: both are left", func(string, string) []map[string]any { return nil }, 2, true},
			{"only the plain lesson assessed: the correction is left", func(plain, _ string) []map[string]any { return []map[string]any{unusedEntry(plain)} }, 1, true},
			{"only the corrected lesson assessed: the plain one is left", func(_, corrected string) []map[string]any { return []map[string]any{followedEntry(corrected)} }, 1, false},
			{"both assessed: nothing is left", func(plain, corrected string) []map[string]any {
				return []map[string]any{followedEntry(corrected), unusedEntry(plain)}
			}, 0, false},
		} {
			t.Run(flow.name+": "+c.name, func(t *testing.T) {
				f, plain, corrected := endingCorrectionSetup(t, flow)
				f.first(t)
				context := f.request(t, endingLong)
				if delivered := deliveredQuotes(t, context); len(delivered) != 2 || !delivered[corrected] || delivered[plain] {
					t.Fatalf("precondition: the corrected lesson and the plain one are delivered: %v", delivered)
				}
				reply := endingEntries["MCP"](t, f, "record", recordFor(t, f, context, c.assess(plain, corrected)))
				left, _ := reply["lessons_to_assess"].(map[string]any)
				if got := len(asList(left["refs"])); got != c.wantLeft {
					t.Fatalf("the reply lists %d lessons to assess, want %d: %v", got, c.wantLeft, reply["lessons_to_assess"])
				}
				if c.wantLeft == 0 {
					return
				}
				want := lessonsToAssessHowBefore
				if c.sentence {
					want += correctionSentenceWanted
				}
				if how, _ := left["how"].(string); how != want {
					t.Errorf("how of lessons_to_assess:\n got %s\nwant %s", how, want)
				}
			})
		}
	}
}

// lessonsToAssessHowBefore is the words of lessons_to_assess.how before the sentence existed, written out here.
const lessonsToAssessHowBefore = "Lessons delivered during this request that you have not assessed. Only you saw whether they were used: send memory:[{ref,result,decision,evidence}] with ref one of these keys in a work record of this request (result helpful, unused, harmful, or unknown when you cannot tell; decision and evidence are text, not lists)."
