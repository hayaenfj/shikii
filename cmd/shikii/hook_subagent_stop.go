package main

// hook subagent-stop: a lesson delivered to a subagent is assessed by the subagent itself. Only the one a lesson was delivered to can
// tell whether it was used: the parent sees the child's report, not how the child worked, and when the parent's reflection was asked
// it answered "unknown" for more than half of these deliveries. The child ends its final report with one line per lesson
// (subagentAssessNotice, delivered at SubagentStart); this hook reads those lines from the child's last message and saves them. It
// outputs nothing and never keeps the child working, so the report the parent receives is the one the child wrote. For a lesson that
// quotes a person's correction the line carries one word more, whether the work went the way the correction says (the same word the
// work record of the conversation's own agent takes as correction_result). Most deliveries of a correction go to subagents, and
// without that word their assessments never said whether a correction was followed.

import (
	"regexp"
	"strings"

	"github.com/hayaenfj/shikii/internal/store"
)

// subagentAssessNotice tells a subagent how to report what it did with the lessons shikii delivers to it.
const subagentAssessNotice = "shikii: Only you can tell whether a lesson shikii delivers to you (here, or right before a command or a file) was used. End your final report with one line for each such lesson: `shikii: <its key> helpful - <what you did because of it>`, or `shikii: <its key> unused`. When the lesson quotes a person's correction (its quote has a `correction` field with the person's words and the action), add one word after the result: `followed` when your work did what the correction's action says, `repeated` when your work made the mistake the person corrected, `not_applicable` when the correction did not apply to your task; for example `shikii: <its key> helpful followed - <what you did because of it>` or `shikii: <its key> unused not_applicable`. Leave the word out for any other lesson. Leave out a lesson you cannot judge."

// subagentAssessLine is one such line: the exact key of a lesson revision, one of the three results a subagent can observe, optionally
// one of the three words of a correction (followed, repeated, not_applicable) and, after " - ", what it did (which may hold code
// spans: a model writes its commands in them). A line wrapped whole in one code span is read without the wrapping. Anything else in
// the report is not read, a line with another word included. A line may end with CRLF.
var subagentAssessLine = regexp.MustCompile("(?m)^[ \\t]*(?:[-*][ \\t]+)?(`?)shikii: (lesson:[0-9a-f]{16}:[0-9a-f]{16}) (helpful|unused|harmful)(?:[ \\t]+(followed|repeated|not_applicable))?(?:[ \\t]+-[ \\t]+([^\\r\\n]*)|`)?[ \\t\\r]*$")

// subagentAssessMax is how many lessons one report assesses (a child receives two lessons at its start and one per tool call), and
// subagentReportMax how much of the end of a report is read for their lines.
const (
	subagentAssessMax = 16
	subagentReportMax = 1 << 18
)

// hookSubagentStop saves the assessments in the child's last message for the lessons delivered to that child. A line assesses
// every delivery of its lesson to the child (the same lesson can reach it at its start and again right before a command or a
// file). A delivery is tied to the child and the session it runs under, not to the turn that is open when the child ends: a child
// that runs in the background can end after the person's next request, and another session's child can carry the same id. A key that was not delivered to this child is not saved (the store refuses it too) and
// does not count toward subagentAssessMax, and a lesson already assessed stays as it is. What the child says is also the answer
// to the delivery's own question (lesson-applies), as an assessment from the reflection is.
func hookSubagentStop(agent string, in *hookInput, snapshot *hookSession) {
	if in.AgentID == "" || in.SessionID == "" || snapshot.Scope == "" || snapshot.TurnID == "" {
		return
	}
	report := in.LastAssistantMessage
	if len(report) > subagentReportMax {
		start := len(report) - subagentReportMax
		whole := report[start-1] == '\n' // the part read starts at the head of a line
		report = report[start:]
		if !whole { // the line the limit falls in is not read: its head is outside, so the form cannot be checked from the line's head
			_, report, _ = strings.Cut(report, "\n")
		}
	}
	lines := subagentAssessLine.FindAllStringSubmatch(report, -1)
	if len(lines) == 0 {
		return
	}
	st := store.Store{Dir: agent}
	deliveries, err := st.MemoryDeliveries(snapshot.Scope)
	if err != nil {
		hookLog("subagent-stop: " + err.Error())
		return
	}
	seen := map[string]bool{}
	for _, line := range lines {
		key, result, word, did := line[2], line[3], line[4], strings.TrimSpace(line[5])
		if line[1] != "" {
			did = strings.TrimSpace(strings.TrimSuffix(did, "`")) // the whole line stood in one code span
		}
		if len(seen) >= subagentAssessMax {
			break
		}
		if seen[key] {
			continue // the first line about a lesson is the one kept
		}
		if did == "" {
			if result != "unused" {
				continue // helpful and harmful say what the child did; without it there is nothing to keep
			}
			did = "The subagent reported that no decision of its task used this lesson."
		}
		for _, d := range deliveries {
			if d.Agent != in.AgentID || d.Session != in.SessionID || !deliveryHasKey(d, key) {
				continue
			}
			seen[key] = true
			a, err := saveSubagentAssessment(st, snapshot.Scope, subagentAssessment(d, key, result, word, did, in.AgentID))
			if err != nil {
				hookLog("subagent-stop: " + err.Error())
				continue
			}
			if err := labelLessonApplies(st, snapshot.Scope, a); err != nil {
				hookLog("subagent-stop: lesson-applies truth: " + err.Error())
			}
		}
	}
}

// subagentAssessment is the assessment a line makes of the quote key of the delivery d. The word of a correction (empty when the line
// has none) is kept only when that quote is a correction: a lesson that is not one takes no such word from a subagent (the store
// refuses it with every result a subagent can give), and the result of the line is still worth keeping. With no word the store says
// unknown for a correction.
func subagentAssessment(d store.MemoryDelivery, key, result, word, did, agentID string) store.MemoryAssessment {
	a := store.MemoryAssessment{SourceID: d.ID, Key: key, Result: result, Decision: cut(did, store.FeedbackTextLimit), Evidence: "The subagent's own final report.", Agent: agentID}
	for _, q := range d.Quotes {
		if q.Key == key && q.Correction != nil {
			a.CorrectionResult = word
		}
	}
	return a
}

// saveSubagentAssessment saves a, and returns what it saved. When the store refuses an assessment that carries a correction result,
// it is saved again without it: the result and the account are what the subagent knows best, and a word the store does not take must
// not cost them (what was refused stays refused, and the error is the second one).
func saveSubagentAssessment(st store.Store, scope string, a store.MemoryAssessment) (store.MemoryAssessment, error) {
	err := st.SaveMemoryAssessment(scope, a)
	if err != nil && a.CorrectionResult != "" {
		// the store refused the entry with the word (or failed for a reason of its own): the result and what the subagent did are kept, the word is dropped
		hookLog("subagent assessment: saved without correction_result " + a.CorrectionResult + ": " + err.Error())
		a.CorrectionResult = ""
		err = st.SaveMemoryAssessment(scope, a)
	}
	return a, err
}

func deliveryHasKey(d store.MemoryDelivery, key string) bool {
	for _, q := range d.Quotes {
		if q.Key == key {
			return true
		}
	}
	return false
}
