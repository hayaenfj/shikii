package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// With no conversation waiting to be scored or sorted there is nothing the person's corrections of the AI's scores (human_corrections,
// kept for "the next scorer") or the delivery statistics (memory_effect) could be used for in this request, so work prepare leaves them
// out of reflection_context and says where they are. With any conversation pending (to score, or only to sort into the wiki) they stay,
// as TestWorkPrepareCorrectionWithoutPendingScores requires. The first request of a session is where nothing is pending (measured on the
// recorded work: at most about 1 request in 5), and the two fields are about 3.3 KB of the 10 KB a prepared reply may hold.

// idleFixture makes a project that has one human correction of an AI score, whose conversation is then sorted: nothing is pending.
func idleFixture(t *testing.T) (b notebook.Book, st store.Store, source string) {
	t.Helper()
	st, scope, h := reviewFixture(t)
	id, trace := reviewSeed(t, st, scope, 1)
	reviewCall(t, h, map[string]any{"operation": "submit", "source_id": id, "trace_id": trace, "truth": "yes", "reason": "AUDIT_HUMAN_CORRECTION_SYNTHETIC"})
	capture(t, func() error { return cmdLabel([]string{"--store", st.Dir, "--source", "audit", trace, "no"}) })
	b = notebook.Book{Root: st.Dir, Scope: scope}
	return b, st, id
}

func TestWorkPrepareWithNothingPendingLeavesOutCorrectionsAndStatistics(t *testing.T) {
	b, st, id := idleFixture(t)
	if _, err := b.Ingest(notebook.Draft{Sources: []string{id}}); err != nil {
		t.Fatal(err)
	}
	got, err := workCall(t, b, "prepare", map[string]any{"query": "README language"})
	if err != nil {
		t.Fatal(err)
	}
	if pending, _ := got["pending"].([]any); len(pending) != 0 {
		t.Fatalf("precondition: nothing is pending: %v", pending)
	}
	context, _ := got["reflection_context"].(map[string]any)
	for _, field := range []string{"human_corrections", "memory_effect"} {
		if _, ok := context[field]; ok {
			t.Fatalf("nothing is pending: reflection_context has no use for %s here:\n%v", field, context)
		}
	}
	if data, _ := json.Marshal(context); strings.Contains(string(data), "AUDIT_HUMAN_CORRECTION_SYNTHETIC") {
		t.Fatalf("the correction's text is not carried in another field either:\n%s", data)
	}
	omitted, _ := context["omitted"].([]any)
	if len(omitted) != 2 || omitted[0] != "human_corrections" || omitted[1] != "memory_effect" {
		t.Fatalf("what is left out is named, so that the agent can see it is not missing by accident: %v", context)
	}
	if next, _ := context["next_action"].(string); !strings.Contains(next, "reflect query") {
		t.Fatalf("where to read them is named: %q", next)
	}
	direct, err := reviewQuery(st, b.Scope)
	if err != nil {
		t.Fatal(err)
	}
	if kept, _ := json.Marshal(direct["human_corrections"]); !strings.Contains(string(kept), "AUDIT_HUMAN_CORRECTION_SYNTHETIC") {
		t.Fatalf("the corrections are still there for reflect query: %s", kept)
	}
}

// One conversation waiting, to be sorted only or to be scored, keeps both fields.
func TestWorkPrepareKeepsCorrectionsAndStatisticsWhileAnythingIsPending(t *testing.T) {
	b, _, _ := idleFixture(t) // the conversation is not sorted yet: pending (wiki sorting only, its score is in)
	got, err := workCall(t, b, "prepare", map[string]any{"query": "README language"})
	if err != nil {
		t.Fatal(err)
	}
	if pending, _ := got["pending"].([]any); len(pending) != 1 {
		t.Fatalf("precondition: one conversation is pending: %v", pending)
	}
	context, _ := got["reflection_context"].(map[string]any)
	if _, ok := context["human_corrections"]; !ok {
		t.Fatalf("pending: human_corrections stay:\n%v", context)
	}
	if _, ok := context["memory_effect"]; !ok {
		t.Fatalf("pending: memory_effect stays:\n%v", context)
	}
	if _, ok := context["omitted"]; ok {
		t.Fatalf("nothing is left out while something is pending:\n%v", context)
	}
}

// The corrections that are left out are not measured against the preparation budget: with nothing pending, corrections too large to
// carry do not make the preparation refuse, as they do when a conversation is pending (the refusal names shikii reflect query).
func TestWorkPrepareWithNothingPendingIsNotRefusedForCorrectionsItLeavesOut(t *testing.T) {
	huge := []string{strings.Repeat("x", workSourceBudget)}
	if _, err := preparedReflectionContext(reflectView{Sources: []reflectSource{{}}, Corrections: huge}); err == nil {
		t.Fatal("premise: with a conversation pending, the same corrections exceed the preparation budget and the preparation is refused")
	}
	context, err := preparedReflectionContext(reflectView{Corrections: huge})
	if err != nil {
		t.Fatalf("nothing is pending: the corrections are left out, so they cannot exceed the budget: %v", err)
	}
	if _, ok := context["human_corrections"]; ok {
		t.Fatalf("nothing is pending: the corrections are not in the context:\n%v", context)
	}
}
