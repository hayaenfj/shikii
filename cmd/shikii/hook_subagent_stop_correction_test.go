package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// A subagent says in its final report whether the work went the way a delivered correction says: a second word after the result
// (`shikii: <key> helpful followed - <what you did>`). These tests pin how that word is read, where it is kept and that it never
// costs the assessment itself.

const subagentCorrectionAgent = "agent-1"

type subagentCorrectionKit struct {
	st        store.Store
	scope     string
	ctx       string // what the subagent was given at its start
	plain     string // the key of a rule that is not a correction
	corrected string // the key of a rule that quotes a person's correction
}

// subagentCorrectionFixture delivers two rules for every request to one subagent: one that quotes a correction of the person, and
// one that does not.
func subagentCorrectionFixture(t *testing.T) subagentCorrectionKit {
	t.Helper()
	st, scope, _, draft, _ := memoryEffectFixture(t)
	reply := ""
	feedback, err := st.RecentFeedback(scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range feedback {
		if f.ID == draft.Sources[0] {
			reply = f.Reply
		}
	}
	if reply == "" {
		t.Fatal("precondition: the source conversation has the person's reply, which a correction quotes")
	}
	always := draft
	always.ID, always.Kind, always.Scene, always.AppliesTo = "", "rule", "\u3044\u3064\u3082", "every request"
	plain, corrected := always, always
	plain.Title, plain.Lesson = "Visible text in Japanese", "Write every visible text, reports too, in Japanese."
	corrected.Title, corrected.Lesson = "No English text left", "Check that no English text is left in what the person reads."
	corrected.Correction = &store.Correction{SourceID: draft.Sources[0], Quote: reply, Action: "Check that no English text is left."}
	keys := map[string]string{}
	for name, d := range map[string]notebook.Draft{"plain": plain, "corrected": corrected} {
		page, err := (notebook.Book{Root: st.Dir, Scope: scope}).Ingest(d)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		keys[name] = "lesson:" + page.Page.ID + ":" + page.Page.Revision
	}
	memoryEffectPrompt(t, scope, "s")
	ctx := subagentContext(t, startSubagent(t, "s", scope, subagentCorrectionAgent, "general-purpose", draft.Title+" "+draft.AppliesTo))
	for name, key := range keys {
		if !strings.Contains(ctx, key) {
			t.Fatalf("precondition: the subagent received the %s rule: %s", name, ctx)
		}
	}
	return subagentCorrectionKit{st: st, scope: scope, ctx: ctx, plain: keys["plain"], corrected: keys["corrected"]}
}

// assessmentOf is the subagent's assessment of the delivery of one lesson to it, nil when there is none.
func (k subagentCorrectionKit) assessmentOf(t *testing.T, key string) *store.MemoryAssessment {
	t.Helper()
	report, err := k.st.MemoryReport(k.scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range report.All {
		if item.Agent == subagentCorrectionAgent && item.Quote.Key == key {
			return item.Assessment
		}
	}
	t.Fatalf("precondition: the subagent was delivered %s", key)
	return nil
}

// stop ends the subagent with a report; {C} and {P} stand for the keys of the correction and of the other rule.
func (k subagentCorrectionKit) stop(t *testing.T, report string) {
	t.Helper()
	subagentStop(t, "s", k.scope, subagentCorrectionAgent, strings.NewReplacer("{C}", k.corrected, "{P}", k.plain).Replace(report))
}

// saved is what a report leaves for one lesson: the result, the correction result and the decision. An empty decision means "any
// account that is not empty" (a result with no account of its own gets one from the hook); result "" means nothing is saved.
type saved struct{ result, correction, decision string }

func (k subagentCorrectionKit) check(t *testing.T, label, key string, want saved) {
	t.Helper()
	got := k.assessmentOf(t, key)
	if want.result == "" {
		if got != nil {
			t.Fatalf("%s: nothing is saved, got %+v", label, got)
		}
		return
	}
	if got == nil {
		t.Fatalf("%s: the assessment is saved (result %s, correction result %q), but there is none", label, want.result, want.correction)
	}
	if got.Result != want.result || got.CorrectionResult != want.correction || got.Agent != subagentCorrectionAgent ||
		(want.decision == "" && strings.TrimSpace(got.Decision) == "") || (want.decision != "" && got.Decision != want.decision) {
		t.Fatalf("%s: want result %s, correction result %q, decision %q; got %+v", label, want.result, want.correction, want.decision, got)
	}
}

// For a correction that was delivered to the subagent, the word after the result is saved as the correction result, whichever result
// it goes with and however the line is written. Without a word the store says unknown, as before.
func TestSubagentCorrectionResultIsSavedForADeliveredCorrection(t *testing.T) {
	for _, c := range []struct {
		name, report string
		want         saved
	}{
		{"helpful followed", "shikii: {C} helpful followed - Ran the check before the commit.", saved{"helpful", "followed", "Ran the check before the commit."}},
		{"unused not_applicable with no account", "shikii: {C} unused not_applicable", saved{"unused", "not_applicable", ""}},
		{"harmful repeated", "shikii: {C} harmful repeated - Left English text in the guide.", saved{"harmful", "repeated", "Left English text in the guide."}},
		{"unused followed with an account", "shikii: {C} unused followed - The task did not touch a visible text.", saved{"unused", "followed", "The task did not touch a visible text."}},
		{"helpful not_applicable", "shikii: {C} helpful not_applicable - Used the rule for a text the correction did not name.", saved{"helpful", "not_applicable", "Used the rule for a text the correction did not name."}},
		{"no word, helpful", "shikii: {C} helpful - Ran the check before the commit.", saved{"helpful", "unknown", "Ran the check before the commit."}},
		{"no word, unused", "shikii: {C} unused", saved{"unused", "unknown", ""}},
		{"a line wrapped in a code span", "`shikii: {C} helpful followed - Ran the check.`", saved{"helpful", "followed", "Ran the check."}},
		{"a wrapped line with no account", "`shikii: {C} unused repeated`", saved{"unused", "repeated", ""}},
		{"a line that ends with CRLF", "Done.\r\nshikii: {C} harmful not_applicable - Ran the check.\r\n", saved{"harmful", "not_applicable", "Ran the check."}},
		{"a bullet", "- shikii: {C} helpful followed - Ran the check.", saved{"helpful", "followed", "Ran the check."}},
		{"code spans in the account", "shikii: {C} helpful followed - Ran `go vet ./...` before the commit.", saved{"helpful", "followed", "Ran `go vet ./...` before the commit."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := subagentCorrectionFixture(t)
			k.stop(t, c.report)
			k.check(t, c.name, k.corrected, c.want)
			k.check(t, "the other rule was not named", k.plain, saved{})
		})
	}
}

// A lesson that is not a correction takes no such word (the store refuses it for any result a subagent can give): the word is not
// passed, and the result is saved as it always was.
func TestSubagentCorrectionWordIsIgnoredOnAnotherLesson(t *testing.T) {
	for _, c := range []struct {
		name, report string
		plain        saved
		corrected    saved
	}{
		{"helpful followed", "shikii: {P} helpful followed - Wrote it in Japanese.", saved{"helpful", "", "Wrote it in Japanese."}, saved{}},
		{"unused not_applicable", "shikii: {P} unused not_applicable", saved{"unused", "", ""}, saved{}},
		{"harmful repeated", "shikii: {P} harmful repeated - Wrote English.", saved{"harmful", "", "Wrote English."}, saved{}},
		{"no word", "shikii: {P} helpful - Wrote it in Japanese.", saved{"helpful", "", "Wrote it in Japanese."}, saved{}},
		{"one report with both", "shikii: {C} helpful followed - Ran the check.\nshikii: {P} helpful followed - Wrote it in Japanese.",
			saved{"helpful", "", "Wrote it in Japanese."}, saved{"helpful", "followed", "Ran the check."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := subagentCorrectionFixture(t)
			k.stop(t, c.report)
			k.check(t, "the rule that is not a correction", k.plain, c.plain)
			k.check(t, "the correction", k.corrected, c.corrected)
		})
	}
}

// The word is one of the three the work record takes; the line with another word is not read at all, as any other line that does not
// have the form.
func TestSubagentCorrectionWordIsOneOfThree(t *testing.T) {
	k := subagentCorrectionFixture(t)
	for _, line := range []string{
		"shikii: {C} helpful maybe - Ran the check.",
		"shikii: {C} helpful unknown - Ran the check.",
		"shikii: {C} helpful Followed - Ran the check.",
		"shikii: {C} helpful followed repeated - Ran the check.",
		"shikii: {C} unused followed. ",
	} {
		k.stop(t, line)
		k.check(t, line, k.corrected, saved{})
	}
}

// The subagent can tell a correction from what it is given: the quote of a correction has a correction field with the person's words
// and the action, and a rule that is not one has none. The notice names that field, and the three words with their meaning.
func TestSubagentCorrectionNoticeMatchesTheDelivery(t *testing.T) {
	k := subagentCorrectionFixture(t)
	var quotes []store.MemoryQuote
	for _, line := range strings.Split(k.ctx, "\n") {
		if strings.HasPrefix(line, "[") && json.Unmarshal([]byte(line), &quotes) == nil {
			break
		}
	}
	found := 0
	for _, q := range quotes {
		switch q.Key {
		case k.corrected:
			found++
			if q.Correction == nil || q.Correction.Quote == "" || q.Correction.Action == "" {
				t.Fatalf("a correction reaches the subagent with the person's words and the action: %+v", q)
			}
		case k.plain:
			found++
			if q.Correction != nil {
				t.Fatalf("a rule that is not a correction has no correction field: %+v", q)
			}
		}
	}
	if found != 2 {
		t.Fatalf("precondition: both rules are in the quotes the subagent was given: %s", k.ctx)
	}
	if !strings.Contains(k.ctx, `"correction":{`) {
		t.Fatalf("the field the notice names is the one the delivery spells: %s", k.ctx)
	}
	for _, part := range []string{
		"`correction`", "`followed`", "`repeated`", "`not_applicable`",
		"shikii: <its key> helpful followed - <what you did because of it>",
		"shikii: <its key> helpful - <what you did because of it>", "shikii: <its key> unused",
	} {
		if !strings.Contains(k.ctx, part) {
			t.Fatalf("the notice says %s: %s", part, k.ctx)
		}
	}
}

// delivery is the delivery the subagent got at its start (both rules in it).
func (k subagentCorrectionKit) delivery(t *testing.T) store.MemoryDelivery {
	t.Helper()
	deliveries, err := k.st.MemoryDeliveries(k.scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range deliveries {
		if d.Agent == subagentCorrectionAgent {
			return d
		}
	}
	t.Fatalf("precondition: a delivery to the subagent: %+v", deliveries)
	return store.MemoryDelivery{}
}

// The word goes to the store only with the quote of a correction. On any other lesson it is dropped before the store, so the store's
// refusal is not what keeps it out.
func TestSubagentCorrectionWordIsPassedOnlyForACorrection(t *testing.T) {
	k := subagentCorrectionFixture(t)
	d := k.delivery(t)
	for _, c := range []struct{ name, key, word, want string }{
		{"a correction takes followed", k.corrected, "followed", "followed"},
		{"a correction takes repeated", k.corrected, "repeated", "repeated"},
		{"a correction takes not_applicable", k.corrected, "not_applicable", "not_applicable"},
		{"a correction with no word leaves it to the store", k.corrected, "", ""},
		{"another rule does not take followed", k.plain, "followed", ""},
		{"another rule does not take repeated", k.plain, "repeated", ""},
		{"another rule does not take not_applicable", k.plain, "not_applicable", ""},
	} {
		a := subagentAssessment(d, c.key, "helpful", c.word, "Did it.", subagentCorrectionAgent)
		if a.CorrectionResult != c.want || a.SourceID != d.ID || a.Key != c.key || a.Result != "helpful" || a.Decision != "Did it." || a.Agent != subagentCorrectionAgent || a.Evidence == "" {
			t.Fatalf("%s: want correction result %q, got %+v", c.name, c.want, a)
		}
	}
}

// When the store refuses the pair of a result and the word, the assessment is not lost: it is saved again without the word. The
// pairs here are the ones the store refuses for a lesson that is not a correction (a result a subagent can give goes only with no
// word there).
func TestSubagentCorrectionAssessmentIsKeptWithoutTheWordWhenRefused(t *testing.T) {
	for _, c := range []struct{ result, word string }{{"helpful", "followed"}, {"unused", "repeated"}, {"harmful", "not_applicable"}} {
		t.Run(c.result+" "+c.word, func(t *testing.T) {
			k := subagentCorrectionFixture(t)
			a := store.MemoryAssessment{SourceID: k.delivery(t).ID, Key: k.plain, Result: c.result, CorrectionResult: c.word, Decision: "Wrote it in Japanese.", Evidence: "The subagent's own final report.", Agent: subagentCorrectionAgent}
			if err := k.st.SaveMemoryAssessment(k.scope, a); err == nil || !strings.Contains(err.Error(), "correction_result") {
				t.Fatalf("precondition: the store refuses this pair for a lesson that is not a correction: %v", err)
			}
			k.check(t, "a refused pair saves nothing", k.plain, saved{})
			got, err := saveSubagentAssessment(k.st, k.scope, a)
			if err != nil || got.CorrectionResult != "" {
				t.Fatalf("saved again without the word: %+v %v", got, err)
			}
			k.check(t, "the assessment is kept", k.plain, saved{c.result, "", "Wrote it in Japanese."})
			// the dropped word leaves a line in hook.log, so a store that starts refusing a pair is not silent
			home, _ := agentHome()
			logged, _ := os.ReadFile(filepath.Join(home, "hook.log"))
			if !strings.Contains(string(logged), "saved without correction_result "+c.word) {
				t.Errorf("hook.log does not say that the word %q was dropped: %q", c.word, logged)
			}
		})
	}
	t.Run("a refusal that is not about the word stays an error", func(t *testing.T) {
		k := subagentCorrectionFixture(t)
		a := store.MemoryAssessment{SourceID: k.delivery(t).ID, Key: k.corrected, Result: "helpful", CorrectionResult: "followed", Decision: "Ran the check.", Evidence: "The subagent's own final report.", Agent: "agent-2"}
		if _, err := saveSubagentAssessment(k.st, k.scope, a); err == nil || !strings.Contains(err.Error(), "delivered to itself") {
			t.Fatalf("another subagent's assessment is refused whatever the word: %v", err)
		}
		k.check(t, "nothing is saved", k.corrected, saved{})
	})
}
