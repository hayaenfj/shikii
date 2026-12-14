package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/hayaenfj/shikii/internal/decide"
	"github.com/hayaenfj/shikii/internal/rootfile"
	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// The regular agent organizes the context. The hook only keeps the original text and does not guess agreements or open questions.
type planningFrame struct {
	ReasoningOnly bool              `json:"reasoning_only,omitempty"`
	TurnID        string            `json:"turn_id"`
	Sources       map[string]string `json:"source_material"`
	At            time.Time         `json:"at"`
	Digest        string            `json:"digest,omitempty"`
	Result        *planningReceipt  `json:"result,omitempty"`
	Recent        []planningTurn    `json:"recent,omitempty"`
	// Earlier are this session's requests in this project that left Recent (id, the person's text, done-as-asked trace), kept for the
	// session's lifetime within hookSessionTTL. Never shown to the agent: only restates in hook plan submit looks a request up here (0.9.3)
	Earlier []planningTurn `json:"earlier,omitempty"`
	// how this message is grouped with the previous request; continues_previous in the submit corrects it (0.9.3)
	Grouping *requestGrouping `json:"grouping,omitempty"`
	// The last query's sources and revision inventory, so submit cannot count a later body as read.
	Knowledge      *store.KnowledgeContext `json:"knowledge,omitempty"`
	KnowledgePages []string                `json:"knowledge_pages,omitempty"`
	Work           *workState              `json:"work,omitempty"`
	// what the work of the request this one interrupted hands to this request's preparation (work_handover.go)
	Handover *workHandover `json:"handover,omitempty"`
}

type planningQuote struct {
	Source string `json:"source"`
	Quote  string `json:"quote"`
	ref    string // the quotation ref of a work record (current, history1, ...); empty in hook plan submit
}

// How much of a message the planning sources keep, and so how much of it can be quoted: the head of the current and previous
// messages, and of each earlier exchange in history.
const (
	planningQuoteBytes        = 4000
	planningHistoryQuoteBytes = 1200
)

type planningFact struct {
	Unknown  bool            `json:"unknown,omitempty"`
	Summary  string          `json:"summary,omitempty"`
	Evidence []planningQuote `json:"evidence,omitempty"`
}

type planningRequest struct {
	workPrepare bool          // Stage a query until work preparation passes its budgets.
	workNonce   string        // Internal receipt binding; never accepted from transport JSON.
	SessionID   string        `json:"session_id"`
	Query       string        `json:"query,omitempty"`
	TurnID      string        `json:"turn_id"`
	Agreed      *planningFact `json:"agreed,omitempty"`
	Open        *planningFact `json:"open,omitempty"`
	Pages       []string      `json:"pages,omitempty"`
	// ContinuesPrevious is the agent's reading of whether this message only continues or answers the previous request.
	// It only decides how messages are grouped (never a truth); omitted when unsure (the acknowledgement list decides then)
	ContinuesPrevious *bool `json:"continues_previous,omitempty"`
	// Restates is the agent's reading of which earlier request this message restates: the turn id of any earlier request of this session
	// (history:<id>:user in query, or an id the agent saw earlier in the session). shikii looks the request up in its own record of this
	// session and project, and compares the message with that request's own text by the fixed rule; a wrong or unknown id falls back (0.9.3)
	Restates   string          `json:"restates,omitempty"`
	Reflection *reflectRequest `json:"reflection,omitempty"`
}

// An internal preparation owns its staged sources until the whole work response
// has passed validation. Public query still replaces the live snapshot.
type stagedPlanningQuery struct {
	Session  *hookSession
	Revision string
	Notice   string
}

type planningReceipt struct {
	Recorded bool   `json:"recorded"`
	TraceID  string `json:"trace_id,omitempty"`
	Advice   string `json:"advice"`
	Shadow   bool   `json:"shadow"`
	Reason   string `json:"reason,omitempty"`
	// Grouping says what continues_previous did (0.9.3): recorded is about the decision only, so a minimal organizing that only
	// groups the message answered recorded:false although its grouping was applied
	Grouping   string         `json:"grouping,omitempty"`
	Reflection *reflectResult `json:"reflection,omitempty"`
}

func needsPlanningContext(sp *spec.Spec) bool {
	have := map[string]bool{}
	for _, key := range sp.State.Required {
		have[key] = true
	}
	return sp.ID == "needs-plan" && have["request"] && have["agreed"] && have["open"]
}

func legacyPlanningRecord(sp *spec.Spec, rec store.Record) bool {
	return needsPlanningContext(sp) && (strings.TrimSpace(rec.Inputs["agreed"]) == "" || strings.TrimSpace(rec.Inputs["open"]) == "")
}

func newPlanningFrame(previous *hookSession, in *hookInput, scope, turnID string) *planningFrame {
	f := &planningFrame{TurnID: turnID, At: time.Now(), Sources: map[string]string{"current_user": cut(strings.TrimSpace(in.Prompt), planningQuoteBytes)}}
	if previous.Scope == scope {
		if previous.RawPrompt != "" {
			f.Sources["previous_user"] = cut(previous.RawPrompt, planningQuoteBytes)
		}
		if previous.Completed != nil && previous.Completed.TurnID == previous.TurnID {
			f.Sources["previous_assistant"] = cut(previous.Completed.Summary, planningQuoteBytes)
		}
	}
	addPlanningContext(scope, previous, f)
	return f
}

// planningHowToSubmit comes back in the reply of hook plan query as how_to_submit: the exact shape of submit, read at the moment it is
// needed (0.11). The text every request gets (planningNotice) carries only the command and this turn's ids, so the room in front of the
// agent goes to the knowledge (the lessons and the person's decisions), not to the procedure. Before, every request carried the shape
// (855 bytes; 1,900 in the full form every 8th request) and the lessons were one or two quotes behind it.
const planningHowToSubmit = "Pass the same session_id, turn_id and query, plus agreed and open, to hook plan submit. When query includes reflection, handle it from that reply and attach its submit object as reflection in the same submit; inspect reflection.complete and reflection.left and retry failures. " + planningShape + ". Each is {summary, evidence:[{source,quote}]} quoting the original text verbatim (source: current_user, previous_user, previous_assistant, or a lesson:<id>:<revision> or article:<id>:<revision> key in this reply when it is your grounds), or {unknown:true}; an agreement needs the person's own words; open is only a concrete choice that blocks the current task (nothing blocks, or no evidence: unknown). continues_previous: true when this message only continues or answers the previous request (an acknowledgement or go-ahead asking nothing new), false when it is a new request (even a short addition such as \"add a check too\", or a restatement); omit it when unsure. restates: the <id> in history:<id>:user of an earlier request this one restates; a wrong id only falls back. The organizing is a hypothesis, never permission or the person's truth. Details: read `## Submit grounded interpretations` in the skill's references/planning.md, not the whole file."

// planningNotice is the text every request gets: the one command to run and this turn's ids (one form, 0.11; the shape of submit is in
// the reply of hook plan query). It says how the JSON reaches the command (standard input): without that, sessions began by asking
// the command for help (shikii work prepare --help was the most frequent refused call in this machine's agent sessions, 2026-11-11).
// It names the older flow only to keep it out: a real agent read "Legacy hook plan query returns how_to_submit" as one more step,
// ran both, and hook plan query replaced the receipt of work prepare (2026-11-12). It names the MCP form beside the command: an
// agent whose shell could not run the command never called shikii_wiki, although it was connected, while only the command was named.
// How to combine notes and reflection and what to check in the reply is in how_to_record of the prepare reply, not here.
func planningNotice(sessionID, turnID string) string {
	return planningNoticeWith(sessionID, turnID, endingHints{})
}

// planningNoticeWith is planningNotice with what the hook knows of the ending record (hook_ending.go) put in the sentence about it.
func planningNoticeWith(sessionID, turnID string, h endingHints) string {
	return fmt.Sprintf("shikii: prepare this task once; do not ask the person. Send the JSON below, with topic words in query added, on standard input to %s work prepare (%s). End with work record the same way, using the receipt and result:{changed,checked?,evidence?:[refs],remaining?}.%s A rule, test or procedure you make or change goes to the wiki. Do not run the legacy hook plan query: it replaces the receipt.\n", noticeCommand(), noticeMCPForm, h.text()) + planJSON(sessionID, turnID)
}

// reasoningNotice is the notice of a request that needs no planning judgment. It is shorter (the request's own context comes with
// it), and says the same three things about the call: the JSON goes on standard input, to this binary, or to the MCP tool (before,
// it named none of them: audit of 0.31.0). The MCP form is worded as in planningNotice, noticeMCPForm: "(MCP: shikii_wiki,
// operation prepare)" did not say that the ids go inside work, and an agent that put them beside operation was refused once.
func reasoningNotice(sessionID, turnID string) string {
	return reasoningNoticeWith(sessionID, turnID, endingHints{})
}

// reasoningNoticeWith is reasoningNotice with what the hook knows of the ending record (hook_ending.go) put in the sentence about it.
func reasoningNoticeWith(sessionID, turnID string, h endingHints) string {
	return fmt.Sprintf("shikii: put the JSON below, plus topic words in query, on standard input of %s work prepare (%s); it registers the start. End with work record the same way: its receipt and result.%s\n", noticeCommand(), noticeMCPForm, h.text()) + planJSON(sessionID, turnID)
}

// noticeMCPForm is how both notices name the MCP call beside the command: the JSON is the value of work, not the arguments.
const noticeMCPForm = "or as work to the MCP tool shikii_wiki, operation prepare"

// noticeCommand is this binary as a notice names it: its own path, quoted for a shell. The path comes from executablePath, the one
// place that asks the running binary's path (uninstall.go holds it; a test checks that no other file reads os.Executable), so a test
// can name a fixed binary instead of the test binary under its build folder. reflectCLI and the notices of the hook name the binary
// through it.
func noticeCommand() string {
	exe, err := executablePath()
	if err != nil {
		return "shikii"
	}
	return singleQuote(exe)
}

func cmdHookPlan(args []string) error {
	if helpAsked(args, 2) {
		return printAgentUsage("hook plan")
	}
	if problem, ok := operationProblem("hook plan", []string{"query", "submit"}, args); !ok {
		return usageRefusal("hook plan", problem)
	}
	data, err := io.ReadAll(io.LimitReader(stdin, reflectInputMax+1))
	if err != nil || len(data) > reflectInputMax {
		return errors.New("the pre-start context must be JSON of 16KB or less")
	}
	if noJSON(data) {
		return emptyInputRefusal("hook plan", "hook plan "+args[0])
	}
	var req planningRequest
	decodeErr, extra := decodeStrictObject(data, &req)
	if decodeErr != nil {
		return fmt.Errorf("cannot read the pre-start context: %v", decodeErr)
	}
	if req.Reflection == nil && len(data) > 16<<10 {
		return errors.New("the pre-start context must be JSON of 16KB or less (combined reflection: 1 MiB)")
	}
	if req.Reflection != nil && req.Reflection.Operation != "" && req.Reflection.Operation != "submit" {
		return errors.New("combined reflection accepts submit only")
	}
	if extra || req.SessionID == "" || len(req.SessionID) > 200 || len(req.TurnID) != 16 {
		return errors.New("pass one JSON object with the current session_id and turn_id")
	}
	if len(req.Query) > requestMax {
		return errors.New("the wiki search words are too long")
	}
	if len(req.Restates) > 64 {
		return errors.New("restates must be one turn id of an earlier request of this session (history:<id>:user in query)")
	}
	if _, err := hex.DecodeString(req.TurnID); err != nil {
		return errors.New("turn_id is invalid")
	}
	root, scope, err := currentProjectStore()
	if err != nil {
		return err
	}
	result, err := runPlanning(root, scope, args[0], req)
	if err != nil {
		return err
	}
	return writeReply(stdout, result)
}

func runPlanning(root, scope, operation string, req planningRequest) (any, error) {
	if operation != "query" && operation != "submit" {
		return nil, errors.New("planning operation must be query or submit")
	}
	active, err := projectActive(root, scope)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, errProjectInactive
	}
	sessions, err := planningSessionRoot(root)
	if err != nil {
		return nil, err
	}
	defer sessions.Close()
	name := filepath.Base(sessionPath(root, req.SessionID))
	s, err := readPlanningSession(sessions, name)
	if err != nil {
		return nil, err
	}
	if err := currentPlanningFrame(s, req.TurnID, scope); err != nil {
		return nil, err
	}
	if err := currentPlanningWork(s, req); err != nil {
		return nil, err
	}
	if operation == "query" {
		if s.Reasoning != nil && s.Reasoning.WikiPending && !req.workPrepare {
			return nil, errors.New("use work prepare to retain pending wiki evidence when replacing preparation, or resolve it with the current receipt")
		}
		baseRevision := workHash(s.Planning)
		notice, knowledge, err := preparePlanningKnowledge(root, scope, req, s.Planning.Sources)
		if err != nil {
			return nil, err
		}
		if req.Agreed != nil || req.Open != nil || req.ContinuesPrevious != nil || req.Restates != "" || req.Reflection != nil {
			return nil, errors.New("query does not accept organized content")
		}
		if req.workPrepare {
			s.Planning.Knowledge, s.Planning.KnowledgePages = knowledge, req.Pages
			return stagedPlanningQuery{Session: s, Revision: baseRevision, Notice: notice}, nil
		}
		if err := savePlanningQuery(sessions, name, scope, req, s.Planning.Sources, knowledge); err != nil {
			return nil, err
		}
		reply := map[string]any{"session_id": req.SessionID, "turn_id": req.TurnID, "source_material": s.Planning.Sources, "context_notice": notice, "wiki_context": planningKnowledgeReply(knowledge), "how_to_submit": planningHowToSubmit}
		reflection, err := reflectQueryAs(root, scope, req.SessionID)
		if err != nil {
			return nil, err
		}
		if len(reflection.Sources)+len(reflection.Observations) > 0 {
			reply["reflection"] = reflection
		}
		return reply, nil
	}
	// concurrent submits do not wait; they are asked to retry. A new request from the person and Stop are not blocked.
	busy, err := rootfile.OpenNoFollow(sessions, name+".planning.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	defer busy.Close()
	if info, err := busy.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("cannot check the context lock")
	}
	if err := syscall.Flock(int(busy.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.New("the context for the same request is being saved; retry")
	}
	defer syscall.Flock(int(busy.Fd()), syscall.LOCK_UN)
	// check whether another submit or a new request finished before the lock was taken.
	s, err = readPlanningSession(sessions, name)
	if err != nil {
		return nil, err
	}
	if err := currentPlanningFrame(s, req.TurnID, scope); err != nil {
		return nil, err
	}
	if err := currentPlanningWork(s, req); err != nil {
		return nil, err
	}
	organizing := req
	organizing.Reflection = nil
	canonical, _ := json.Marshal(organizing)
	digest := sha256.Sum256(canonical)
	key := hex.EncodeToString(digest[:])
	// A saved decision keeps its original evidence. Reflection may already have
	// updated that evidence; retry only the reflection, without judging again.
	if s.Planning.Result != nil && s.Planning.Digest == key {
		return planningReply(root, scope, req.SessionID, s.Planning.Result, req.Reflection)
	}
	knowledge := s.Planning.Knowledge
	if knowledge == nil || knowledge.Query != req.Query || !slices.Equal(s.Planning.KnowledgePages, req.Pages) {
		_, knowledge, err = preparePlanningKnowledge(root, scope, req, s.Planning.Sources)
		if err != nil {
			return nil, err
		}
		if knowledge != nil {
			knowledge.Read = nil // compatibility with direct submit: nothing was supplied by a matching query
		}
	}
	agreed, err := renderPlanningFact(req.Agreed, s.Planning.Sources, true)
	if err != nil {
		return nil, err
	}
	open, err := renderPlanningFact(req.Open, s.Planning.Sources, false)
	if err != nil {
		return nil, err
	}
	planningCitations(req, knowledge)
	if err := validatePlanningKnowledge(root, scope, knowledge); err != nil {
		return nil, err
	}
	if s.Planning.Result != nil && s.Planning.Result.Recorded {
		return nil, errors.New("the context for this request has already been judged")
	}
	result := &planningReceipt{Shadow: true}
	var d *decide.Decision
	sp, err := spec.Load(hookSpecPath(root, "needs-plan"))
	if err != nil {
		return nil, err
	}
	if !needsPlanningContext(sp) && !s.Planning.ReasoningOnly {
		return nil, errors.New("the current question does not use agreed and open inputs")
	}
	inputs := map[string]string{"request": cut(s.Planning.Sources["current_user"], requestMax), "agreed": agreed, "open": open}
	if s.Planning.ReasoningOnly {
		result.Reason = "The work context was saved without changing the existing planning question or making a planning judgment."
	} else if req.ContinuesPrevious != nil && *req.ContinuesPrevious {
		// the organizing says this message is a go-ahead that asks nothing new: the approach was judged with the previous request, so no question is asked for it
		result.Reason = "The message continues the previous request and asks nothing new, so no needs-plan judgment is made for it."
	} else if req.Agreed.Unknown && req.Open.Unknown {
		result.Reason = "agreed and open are both unknown, so the decision was skipped. It does not count as the person's answer."
	} else if !asksModel(root) {
		result.Reason = "No decision model is named, so the organizing was saved and no needs-plan judgment is made. It does not count as the person's answer."
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), hookDecideTimeout)
		defer cancel()
		d, err = decide.Decide(ctx, sp, inputs, decide.Session{}, hookEndpoints(root))
		if err != nil {
			// even if the decision model is busy or down, the organizing is saved (the ritual check does not get stuck). The decision is skipped and does not count as the person's answer (0.8.1)
			hookLog("plan submit: " + err.Error())
			d = nil
			result.Reason = "the decision model could not be reached, so the organizing was saved and the decision skipped. It does not count as the person's answer."
		} else if d.Band == decide.Abstain {
			return nil, errors.New("the decision inputs are incomplete")
		}
	}
	if d != nil {
		trace := sha256.Sum256([]byte("planning\x00" + scope + "\x00" + req.TurnID + "\x00" + sp.Hash() + "\x00" + key))
		d.TraceID = hex.EncodeToString(trace[:8])
		result.Recorded, result.TraceID, result.Shadow = true, d.TraceID, !d.IsCalibrated
		attachReceipt(sp, store.Store{Dir: root}, d)
		out := hookOutcome("needs-plan", d, localize(sp, d, hookLang()))
		result.Advice = joinLines(out.Context, out.System)
		result.Advice = strings.ReplaceAll(result.Advice, hookPageURL+"/", pageRef(filepath.Dir(root)))
	}
	// if the request moved on while waiting for the model, the old context is discarded without a record or advice.
	err = savePlanningResult(sessions, name, root, scope, req, sp, d, inputs, result, key, knowledge)
	if err != nil {
		return nil, err
	}
	return planningReply(root, scope, req.SessionID, result, req.Reflection)
}

func planningReply(root, scope, session string, planning *planningReceipt, reflection *reflectRequest) (any, error) {
	result := *planning
	if reflection != nil {
		r := *reflection
		r.Operation = "submit"
		r.viewer = session
		saved, err := runReflect(root, scope, r)
		if err != nil {
			result.Reflection = &reflectResult{Complete: false, LeftError: err.Error()}
		} else {
			v := saved.(reflectResult)
			result.Reflection = &v
		}
	}
	return result, nil
}

// planningQuoteLabel names a quote as its sender wrote it: agreed.quotes[i] (ref r) in a work record, evidence[i] in hook plan submit.
func planningQuoteLabel(e planningQuote, i int, agreement bool) string {
	if e.ref == "" {
		return fmt.Sprintf("evidence[%d]", i)
	}
	field := "open"
	if agreement {
		field = "agreed"
	}
	return fmt.Sprintf("%s.quotes[%d] (ref %s)", field, i, e.ref)
}

// planningPreface comes before the agent's organizing in the needs-plan input. web/src/components/ItemCard.svelte removes the same text
// (and the Japanese one of records made before 0.9.2); a test checks the two match.
const planningPreface = "AI's organizing (not permission to act, not the person's truth): "

// knowledgeSource says whether a quote's source is a wiki lesson or article rather than the conversation.
func knowledgeSource(source string) bool {
	return strings.HasPrefix(source, "lesson:") || strings.HasPrefix(source, "article:")
}

// knowledgeQuery is the query a knowledge entry of the prepare reply names for its source ("lesson:<id>:<revision>" or
// "article:<id>:<revision>"): lesson:<id>@<revision> for both.
func knowledgeQuery(source string) string {
	_, rest, _ := strings.Cut(source, ":")
	id, revision, _ := strings.Cut(rest, ":")
	return "lesson:" + id + "@" + revision
}

func renderPlanningFact(f *planningFact, sources map[string]string, agreement bool) (string, error) {
	if f == nil {
		return "", errors.New("pass agreed and open. If unknown, set unknown:true")
	}
	if f.Unknown {
		if f.Summary != "" || len(f.Evidence) != 0 {
			return "", errors.New("do not fill in an agreement or grounds for an unknown item")
		}
		return "unknown (cannot be confirmed from the current conversation)", nil
	}
	if strings.TrimSpace(f.Summary) == "" || len(f.Summary) > 600 || len(f.Evidence) == 0 || len(f.Evidence) > 3 {
		return "", errors.New("keep the organizing within 600 bytes, with 1 to 3 quoted grounds")
	}
	parts := []string{planningPreface + f.Summary}
	human := false
	for i, e := range f.Evidence {
		text, ok := sources[e.Source]
		switch {
		case !ok:
			keys := make([]string, 0, len(sources))
			for k := range sources {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return "", fmt.Errorf("the source %q of evidence[%d] is not in this request's original text. Usable sources: %s", e.Source, i, strings.Join(keys, ", "))
		case strings.TrimSpace(e.Quote) == "" || len(e.Quote) > 240:
			return "", fmt.Errorf("the quote of %s must be 1 to 240 bytes (%d bytes)", planningQuoteLabel(e, i, agreement), len(e.Quote))
		case !strings.Contains(text, e.Quote) && e.ref != "" && knowledgeSource(e.Source):
			// A knowledge ref holds what the prepare reply gave of its article, which for an entry given in passages is not the whole
			// text query returns: the words past them are given by a prepare with the receipt and the entry's query (third confirmation
			// audit of 0.34.0, A-1 and U-3: it was told to copy from conversation, and before that from what query returned).
			return "", fmt.Errorf("%s is not found verbatim in what the prepare reply gave for that ref: copy the words exactly from that knowledge entry; to quote words of the article it did not give, run prepare with this receipt and query %q, which gives the entry's text, and send the record with the receipt of that reply", planningQuoteLabel(e, i, agreement), knowledgeQuery(e.Source))
		case !strings.Contains(text, e.Quote) && e.ref != "":
			// A work record quotes the conversation by ref from the prepare reply, which has no query step: the refusal says what the
			// ref holds and where the words come from (second confirmation audit of 0.34.0, U-1: it sent the agent to query).
			limit := planningQuoteBytes
			if strings.HasPrefix(e.Source, "history:") {
				limit = planningHistoryQuoteBytes
			}
			return "", fmt.Errorf("%s is not found verbatim in what that ref holds, the first %d bytes of the message: send the record again with words copied exactly from conversation.%s in the prepare reply (when output.omitted names conversation, from the start of that message in this conversation); words after the first %d bytes cannot be quoted", planningQuoteLabel(e, i, agreement), limit, e.ref, limit)
		case !strings.Contains(text, e.Quote):
			return "", fmt.Errorf("the quote of evidence[%d] is not found verbatim in the original text of source %s. Copy it from the original text query returned, including formatting and symbols", i, e.Source)
		}
		human = human || e.Source == "current_user" || e.Source == "previous_user"
		role := map[string]string{"current_user": "the person's current message", "previous_user": "the person's previous message", "previous_assistant": "the AI's previous reply"}[e.Source]
		if strings.HasPrefix(e.Source, "history:") {
			role = "a past exchange in the same session (for reference, not the current agreement) [" + e.Source + "]"
		}
		if knowledgeSource(e.Source) {
			role = "a wiki lesson (a hypothesis with sources, not the current agreement) [" + e.Source + "]"
		}
		parts = append(parts, role+": "+e.Quote)
	}
	if agreement && !human {
		return "", errors.New("the AI's proposal alone cannot be treated as an agreement. Grounds from the person's words are needed")
	}
	return strings.Join(parts, "\n"), nil
}

func planningSessionRoot(root string) (*os.Root, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	info, err := dir.Lstat("sessions")
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("cannot check where the current session is saved")
	}
	return dir.OpenRoot("sessions")
}

func readPlanningSession(dir *os.Root, name string) (*hookSession, error) {
	f, err := rootfile.OpenNoFollow(dir, name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errors.New("there is no record of that session (check the session_id)")
		}
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > hookSessionRecordLimit {
		return nil, errors.New("cannot check the session record")
	}
	var s hookSession
	decoder := json.NewDecoder(io.LimitReader(f, hookSessionRecordLimit+1))
	if err := decoder.Decode(&s); err != nil {
		return nil, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, errors.New("the session must be saved as one JSON object")
	}
	restoreWorkReasoning(&s)
	return &s, nil
}

func currentPlanningFrame(s *hookSession, turnID, scope string) error {
	// after Judged (the end-of-turn decision is done) it is not accepted, but right after the ritual check stopped (no organizing submit yet) it is (0.8.0)
	// The refusal names which of its reasons applies and the next call (before, an agent holding the receipt of an earlier request
	// only learned that something about the request was not current).
	const refusal = "only the context of the ongoing request in the same project can be handled: "
	// A turn id is 16 random hex characters: one a few characters from the ongoing request's is that id changed while copying, not
	// an earlier request's. Before, it was refused as an earlier request's, and preparing again replaced the hook's preparation
	// (audit of 0.33.0, U-8; a receipt with its work current is loadWorkState's case). An id far from every one the session keeps
	// cannot be told from one of a request it no longer keeps, and keeps the refusal of an earlier request. A copy names the ongoing
	// request, so a closed or expired one gets that refusal at once rather than after the exact id is sent (confirmation audit, U-F).
	copied := s.TurnID != turnID && s.Planning != nil && s.Planning.TurnID == s.TurnID && copiedTurnID(turnID, s.TurnID) && !earlierTurnID(s.Planning, turnID)
	switch {
	case s.Scope != scope:
		return errors.New(refusal + "this session's request was made in another project folder; run the command in that project")
	case !copied && (s.TurnID != turnID || s.Planning == nil || s.Planning.TurnID != turnID):
		text := refusal + "a newer request has started in this session, so these ids or this receipt belong to an earlier one; prepare again with the ids of the latest hook notice"
		if s.Planning != nil && s.Planning.Handover != nil {
			text += " (that preparation takes over the pages this work read and the sources it saved, under the same references)"
		}
		return errors.New(text)
	case s.Judged && s.Planning.Result != nil:
		return errors.New(refusal + "this request was closed at the end of its turn with its organizing saved; continue from the next request's hook notice")
	case time.Since(s.Planning.At) > hookSessionTTL:
		return errors.New(refusal + "this request is older than the session limit; prepare again from a new request")
	case copied:
		return errors.New(refusal + "this turn_id is the ongoing request's with a few characters changed while copying, so no newer request has started; send session_id and turn_id exactly as the hook notice gave them")
	}
	return nil
}

// copiedTurnID says whether id is current changed in at most three places (a character changed, left out, added, or two swapped).
func copiedTurnID(id, current string) bool {
	if id == current || current == "" || len(id) > 2*len(current) {
		return false
	}
	previous := make([]int, len(current)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(id); i++ {
		row := make([]int, len(current)+1)
		row[0] = i
		for j := 1; j <= len(current); j++ {
			change := 1
			if id[i-1] == current[j-1] {
				change = 0
			}
			row[j] = min(previous[j]+1, row[j-1]+1, previous[j-1]+change)
		}
		previous = row
	}
	return previous[len(current)] <= 3
}

// earlierTurnID says whether id is the turn of an earlier request this session record keeps.
func earlierTurnID(f *planningFrame, id string) bool {
	for _, turn := range append(append([]planningTurn{}, f.Recent...), f.Earlier...) {
		if turn.ID == id {
			return true
		}
	}
	return false
}

func currentPlanningWork(s *hookSession, req planningRequest) error {
	if req.workNonce != "" && (s.Planning.Work == nil || s.Planning.Work.Nonce != req.workNonce) {
		return errors.New("the work receipt is no longer current; prepare again")
	}
	return nil
}

func savePlanningResult(dir *os.Root, name, root, scope string, req planningRequest, sp *spec.Spec, d *decide.Decision, inputs map[string]string, result *planningReceipt, digest string, knowledge *store.KnowledgeContext) error {
	unlock, err := lockPlanningSession(dir, name)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := readPlanningSession(dir, name)
	if err != nil {
		return err
	}
	if err := currentPlanningFrame(s, req.TurnID, scope); err != nil {
		return err
	}
	if err := currentPlanningWork(s, req); err != nil {
		return err
	}
	fresh, err := spec.Load(sp.Path())
	if err != nil {
		return err
	}
	if fresh.Hash() != sp.Hash() {
		return errors.New("the question changed during the decision; read the context again")
	}
	if err := validatePlanningKnowledge(root, scope, knowledge); err != nil {
		return err
	}
	if d != nil {
		st := store.Store{Dir: root}
		records, err := st.Records("needs-plan", 0)
		if err != nil {
			return err
		}
		recorded := false
		for _, prior := range records {
			if prior.TraceID != d.TraceID {
				continue
			}
			if prior.SpecHash != d.SpecHash || prior.InputsHash != d.InputsHash {
				return errors.New("cannot match the record of the same request")
			}
			recorded = true
			// a resend where only saving the completion mark failed after the record was appended. Keep the first prediction and give no new advice.
			result.Advice, result.Shadow = "", true
			result.Reason = "kept the first decision that was already saved."
			break
		}
		if !recorded {
			rec := recordOf(sp, d, inputs)
			rec.AgentPaired = true // organized under 0.11's rule: compared with the agent's answer
			rec.KnowledgeContext = knowledge
			rec.Project = filepath.Base(scope)
			l := localize(sp, d, hookLang())
			if l.Lang != "" {
				rec.Display = &store.RecordDisplay{Lang: l.Lang, Question: l.Question, Top: l.Top}
			}
			if err := recordDecisionRec(st, sp, d, rec); err != nil {
				return err
			}
		}
		if err := st.SaveRecordText(recordOf(sp, d, inputs), map[string]string{"request": s.Planning.Sources["current_user"]}); err != nil {
			return err
		}
		// the agent's organizing is its own answer, given before it saw the model's (0.11): the same answer is settled as an agreed machine
		// truth without the person; a different one waits for the person. The 1-in-20 spot check of a calibrated act stays either way
		rec := recordOf(sp, d, inputs)
		rec.AgentPaired = true
		waits := planningWaits(d, rec)
		if pair, ok := pairOf("needs-plan", rec, nil); ok && pair.agree() {
			if err := writeAgreed(st, &rec, pair.Agent); err != nil {
				return err
			}
		}
		alreadyAsked := false
		for _, item := range s.Asked {
			alreadyAsked = alreadyAsked || item.Trace == d.TraceID
		}
		if !alreadyAsked && waits {
			s.Asked = append(s.Asked, askedItem{Spec: "needs-plan", Trace: d.TraceID})
		}
	}
	if req.Restates != "" && restateDone(root, s, req.Restates) {
		if g := groupingOf(s); g != nil && !g.Settled {
			g.Previous = nil // the message restates an earlier request: it does not show the previous one was done either
		}
	}
	if req.ContinuesPrevious != nil {
		if old := regroup(root, s, *req.ContinuesPrevious); old != "" {
			if err := moveListingHeader(dir, name, old, s.Request); err != nil {
				return err
			}
		}
		if g := groupingOf(s); g != nil && g.Settled && g.Joined != *req.ContinuesPrevious {
			result.Grouping = "kept as decided at the end of the turn (the turn was already judged)"
		} else if *req.ContinuesPrevious {
			result.Grouping = "attached to the previous request"
		} else {
			result.Grouping = "kept as a request of its own"
		}
	}
	s.Planning.Digest, s.Planning.Result = digest, result
	s.At = time.Now()
	b, err := encodeHookSession(s)
	if err != nil {
		return err
	}
	temp := ".planning-" + store.NewTraceID() + ".tmp"
	f, err := dir.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(temp)
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := dir.Rename(temp, name); err != nil {
		return fmt.Errorf("saving the context: %w", err)
	}
	if !openDeferral(s) { // the organizing settled the grouping: drop its marker (a marker left behind is only cleaned by the next sweep)
		_ = dir.Remove(strings.TrimSuffix(name, ".json") + ".deferred")
	}
	return nil
}

// moveListingHeader rewrites the header of this session's working tree listing, and of the table of its uncommitted lines
// (guard_lines.go), to the regrouped request, so the Stop still compares with them (the header is the hash of the request
// they belong to). Nothing is done without them or when they belong to another request.
func moveListingHeader(dir *os.Root, name, from, to string) error {
	if err := moveHeaderIn(dir, strings.TrimSuffix(name, ".json")+".files", listingMax, from, to); err != nil {
		return err
	}
	return moveHeaderIn(dir, strings.TrimSuffix(name, ".json")+".lines", keptLinesMax, from, to)
}

func moveHeaderIn(dir *os.Root, files string, max int, from, to string) error {
	f, err := rootfile.OpenNoFollow(dir, files, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(max)+1024 {
		f.Close()
		return errors.New("cannot check the working tree listing")
	}
	b, err := io.ReadAll(f)
	f.Close()
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(b, []byte(listingHeader(from))) {
		return nil
	}
	b = append([]byte(listingHeader(to)), b[len(listingHeader(from)):]...)
	temp := ".planning-" + store.NewTraceID() + ".tmp"
	w, err := dir.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(temp)
	if _, err := w.Write(b); err != nil {
		w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return dir.Rename(temp, files)
}
