package main

import (
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// personWork counts "the person's effort": decisions waiting for a person's answer under the current rules, and who decided the truth (a person or the outcome).
// The per-rung counts (rungs' "left to a person") are the unsure ones, and unsure decisions whose truth comes from the outcome do not wait for a person. This is the number a person actually answers
// (unsure ones, samples, and the samples and held items of the AI's provisional scores).
type personWork struct {
	Records, Waits             int // all
	RecentRecords, RecentWaits int // last 7 days
	ByPerson, ByResult         int // number of decisions (traces) with a truth. Machine truths (context / judge) and truths an agent sent through MCP are not counted
}

const personWorkWindow = 7 * 24 * time.Hour

func countPersonWork(specID string, discardUnsure bool, recs []store.Record, labs []store.Label, reviews map[string]store.Review, now time.Time) personWork {
	var w personWork
	superseded := supersededRecords(recs) // a decision asked again: the new decision is counted in its place, with the answer copied to it
	person, result := map[string]bool{}, map[string]bool{}
	for _, l := range labs {
		if superseded[l.TraceID] {
			continue
		}
		switch {
		case l.Source == "outcome":
			result[l.TraceID] = true
		case l.Source == "mcp": // sent by an agent through MCP: a truth, but not the person's answer
		case l.Source == "replay": // calibrate asked the model again with an earlier truth's text: not new work by the person
		case store.HumanSource(l.Source):
			person[l.TraceID] = true
		}
	}
	w.ByPerson, w.ByResult = len(person), len(result)
	for _, r := range recs {
		if superseded[r.TraceID] {
			continue
		}
		waits := false
		switch r.Band {
		case "ask":
			waits = !outcomeSpecs[specID]
		case "discard":
			waits = discardUnsure && !outcomeSpecs[specID]
		case "act":
			waits = r.IsCalibrated && store.AuditSample(r.TraceID)
		}
		// Where the agent answered too (its needs-plan organizing, its provisional score), only a disagreement with the decision model or an
		// undecided answer goes to a person (0.11), not after an outcome truth came in first. The spot check of a calibrated needs-plan act stays
		if pair, ok := pairOf(specID, r, reviews); ok {
			spot := waits && r.Band == "act" && !store.ReviewSpec(specID)
			waits = spot || (!pair.agree() && !result[r.TraceID])
		}
		if agentReviewOnly(specID) {
			waits = false
		}
		recent := now.Sub(r.At) <= personWorkWindow
		w.Records++
		if recent {
			w.RecentRecords++
		}
		if waits {
			w.Waits++
			if recent {
				w.RecentWaits++
			}
		}
	}
	return w
}

func perThousand(n, of int) float64 {
	if of == 0 {
		return 0
	}
	return float64(n) * 1000 / float64(of)
}

func (w personWork) print(out io.Writer, indent string) {
	fmt.Fprintf(out, "%sperson's work: %d of %d decisions wait for a person under the current rules (%.0f per 1000; last 7 days %.0f per 1000 of %d); truths decided by a person %d, by results %d\n",
		indent, w.Waits, w.Records, perThousand(w.Waits, w.Records), perThousand(w.RecentWaits, w.RecentRecords), w.RecentRecords, w.ByPerson, w.ByResult)
}

func (w *personWork) add(o personWork) {
	w.Records += o.Records
	w.Waits += o.Waits
	w.RecentRecords += o.RecentRecords
	w.RecentWaits += o.RecentWaits
	w.ByPerson += o.ByPerson
	w.ByResult += o.ByResult
}

// printMemoryEffect counts from real use "whether delivered lessons changed behavior" (0.7.3. A synthetic experiment showed no difference, so count in real use):
// the number of quotes delivered (including delivery to subagents), the helpful / unused / harmful / unknown the reviews gave, and how many have no observation yet.
// Of the unknown, those whose work went the way the lesson says are counted beside it. Delivery of corrections (followed / repeated) is printed separately. The last 7 days are counted by delivery time.
func printMemoryEffect(out io.Writer, st store.Store, scope string, now time.Time) {
	m, err := memoryEffectOf(st, scope, now)
	if err != nil || m.Delivered == 0 {
		fmt.Fprintln(out, "memory: no lessons delivered yet (lessons reach the agent before similar requests, and subagents when they start)")
		return
	}
	followed := "" // of the unknown, the work went the way the lesson says: the lesson applied, its effect is not shown
	if m.Followed > 0 {
		followed = fmt.Sprintf(" (the work followed the lesson in %d)", m.Followed)
	}
	fmt.Fprintf(out, "memory: %d quotes delivered; helpful %d, unused %d, harmful %d, unknown %d%s, not yet assessed %d (%d waiting for the next request)\n", m.Delivered, m.Helpful, m.Unused, m.Harmful, m.Unknown, followed, m.Pending, m.AwaitingFeedback)
	fmt.Fprintf(out, "  last 7 days: delivered %d, helpful %d\n", m.RecentDelivered, m.RecentHelpful)
	if m.Subagent > 0 { // only the subagent can assess these, in its final report; they are not owed by the reflection
		fmt.Fprintf(out, "  of them delivered to subagents and not assessed by them %d\n", m.Subagent)
	}
	if m.Answers > 0 { // the person's own past answers on similar requests (0.11), counted inside the quotes above
		fmt.Fprintf(out, "  of them your past answers %d (helpful %d)\n", m.Answers, m.AnswersHelpful)
	}
	if m.AtTool > 0 { // lessons delivered right before an edit or a command (0.11), counted inside the quotes above
		fmt.Fprintf(out, "  of them right before an edit or a command %d (helpful %d)\n", m.AtTool, m.AtToolHelpful)
	}
	if m.Corrections.Delivered > 0 {
		fmt.Fprintln(out, correctionsLine(m.Corrections, m.Window))
	}
}

// correctionsLine is the line of delivered corrections. The counts are over the recent deliveries only (window; left out when it is
// not known). An unknown is a correction whose behaviour the agent did not record, not a failure it saw: when there is one, what the
// agent said of the lesson itself (helpful, unused) is counted beside it.
func correctionsLine(c store.CorrectionStats, window int) string {
	last := ""
	if window > 0 {
		last = fmt.Sprintf(" (last %d deliveries)", window)
	}
	unknown := fmt.Sprintf("%d", c.Unknown)
	if c.Unknown > 0 {
		unknown = fmt.Sprintf("%d (agent reports: helpful %d, unused %d)", c.Unknown, c.UnknownHelpful, c.UnknownUnused)
	}
	return fmt.Sprintf("  corrections delivered %d%s: followed %d, repeated %d, not applicable %d, unknown %s, pending %d", c.Delivered, last, c.Followed, c.Repeated, c.NotApplicable, unknown, c.Pending)
}

// printWithdrawn says how many articles a work took back and nobody has restored or deleted yet. A person decides each one on the
// Knowledge page, so the number is shown where the person's work is counted; nothing is printed when none waits.
func printWithdrawn(out io.Writer, storeDir, scope string) {
	if n, err := (notebook.Book{Root: storeDir, Scope: scope}).WithdrawnCount(); err == nil && n > 0 {
		fmt.Fprintf(out, "withdrawn articles: %d, kept but not delivered; restore or delete each on the Knowledge page\n", n)
	}
}

// storeScope takes the parent of the store (.shikii/) as the project and uses it (real path) as the boundary for conversations and memory.
func storeScope(storeDir string) string {
	abs, err := filepath.Abs(storeDir)
	if err != nil {
		return ""
	}
	return feedbackScope(filepath.Dir(abs))
}

// memoryEffectSummary is the "effect of delivered lessons" counts (the same for CLI status and the page's /v1/status).
type memoryEffectSummary struct {
	Delivered, Helpful, Unused, Harmful, Unknown, Pending, AwaitingFeedback int
	Subagent                                                                int // delivered to subagents and not assessed by them
	Followed                                                                int // of Unknown, the work went the way the lesson says
	RecentDelivered, RecentHelpful                                          int
	Answers, AnswersHelpful                                                 int
	AtTool, AtToolHelpful                                                   int // delivered right before an edit or a command (0.11)
	Corrections                                                             store.CorrectionStats
	Window                                                                  int // how many recent deliveries the counts are over (0: not known)
}

func memoryEffectOf(st store.Store, scope string, now time.Time) (memoryEffectSummary, error) {
	var m memoryEffectSummary
	r, err := st.MemoryReport(scope)
	if err != nil {
		return m, err
	}
	s := r.Stats
	m.Delivered, m.Helpful, m.Unused, m.Harmful, m.Unknown, m.Followed, m.Pending, m.AwaitingFeedback = s.Delivered, s.Helpful, s.Unused, s.Harmful, s.Unknown, s.Followed, s.Pending, s.AwaitingFeedback
	m.Subagent = s.Subagent
	m.Corrections, m.Window = r.Corrections, r.Window
	m.Answers, m.AnswersHelpful = s.Answers, s.AnswersHelpful
	m.AtTool, m.AtToolHelpful = s.AtTool, s.AtToolHelpful
	for _, o := range r.All {
		if now.Sub(o.At) > personWorkWindow {
			continue
		}
		m.RecentDelivered++
		if o.Assessment != nil && o.Assessment.Result == "helpful" {
			m.RecentHelpful++
		}
	}
	return m, nil
}

func (m memoryEffectSummary) json() map[string]any {
	out := map[string]any{"delivered": m.Delivered, "helpful": m.Helpful, "unused": m.Unused, "harmful": m.Harmful, "unknown": m.Unknown, "followed": m.Followed, "pending": m.Pending, "subagent": m.Subagent, "awaiting_feedback": m.AwaitingFeedback,
		"recent_delivered": m.RecentDelivered, "recent_helpful": m.RecentHelpful, "answers": m.Answers, "answers_helpful": m.AnswersHelpful, "at_tool": m.AtTool, "at_tool_helpful": m.AtToolHelpful,
		"corrections": map[string]any{"delivered": m.Corrections.Delivered, "followed": m.Corrections.Followed, "repeated": m.Corrections.Repeated, "not_applicable": m.Corrections.NotApplicable, "unknown": m.Corrections.Unknown, "unknown_helpful": m.Corrections.UnknownHelpful, "unknown_unused": m.Corrections.UnknownUnused, "pending": m.Corrections.Pending}}
	if m.Window > 0 { // how many recent deliveries the counts are over, as the corrections line of shikii status says it
		out["window"] = m.Window
	}
	return out
}

func (w personWork) json() map[string]any {
	return map[string]any{"records": w.Records, "waits": w.Waits, "recent_records": w.RecentRecords, "recent_waits": w.RecentWaits, "by_person": w.ByPerson, "by_result": w.ByResult, "per_thousand": perThousand(w.Waits, w.Records), "recent_per_thousand": perThousand(w.RecentWaits, w.RecentRecords)}
}

// statusSummary is the summary shown at the top of the page (0.7.4): the person's effort, the effect of delivered lessons, blocking checks.
func statusSummary(st store.Store, root, scope string, person personWork, now time.Time) map[string]any {
	out := map[string]any{"person": person.json()}
	if m, err := memoryEffectOf(st, scope, now); err == nil {
		out["memory"] = m.json()
	} else {
		out["memory"] = memoryEffectSummary{}.json()
	}
	out["guards"] = guardSummaryJSON(root)
	withdrawn, _ := (notebook.Book{Root: root, Scope: scope}).WithdrawnCount()
	out["wiki"] = map[string]any{"withdrawn": withdrawn} // articles a work took back, waiting for the person's restore or delete
	return out
}

// storeSpecPaths is the store's decisions/*.yaml (base layout). Read when status is given no spec paths.
func storeSpecPaths(storeDir string) []string {
	paths, _ := store.GlobIn(specsDirOf(storeDir), "*.yaml")
	return paths
}
