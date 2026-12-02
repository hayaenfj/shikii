package main

import (
	"strings"
	"testing"
)

// A completed event that is sent again with the same content must get the saved reply (recording.md: "Once complete:true is cached, a retry
// must have identical recording content"). recordWork filled in the result's quality and evidence from the reading, in the caller's own
// result (a shared pointer), and the assignment then hashed the changed request: the saved hash was no longer the hash of what the agent sends
// again, and the retry was refused with "a completed event retry must retain its recording content", after complete:true.
func TestAssignmentCompletedEventRetryWithAReadingAndNoResultGrade(t *testing.T) {
	b, source := loopBook(t)
	page := loopPage(t, b, source, map[string]any{"title": "State boundary owner", "body": strings.Repeat("Keep the fixed original owner.\n\n", 80)})
	a := map[string]any{"id": "synthetic-retry-task", "group": "synthetic-group", "role": "worker", "stage": "implement", "purpose": "Check a retried event"}
	p, err := workCall(t, b, "prepare", map[string]any{"assignment": a, "query": "lesson:" + page.ID, "reasoning": map[string]any{"depth": "brief"}})
	if err != nil {
		t.Fatal(err)
	}
	req := map[string]any{
		"assignment": a, "receipt": p["receipt"],
		"event":        map[string]any{"id": "e1", "state": "completed", "summary": "The synthetic work is done."},
		"observations": []any{map[string]any{"kind": "test", "title": "Actual source outcome", "content": "The actual source owner was checked."}},
		"result":       map[string]any{"changed": "x"},                                                                  // no sufficient, no evidence: they come from the reading
		"reading":      map[string]any{"check": "Keep the fixed owner.", "sufficient": true, "evidence": []any{"new2"}}, // new1 is the event's own summary
	}
	first, err := workCall(t, b, "record", req)
	if err != nil || first["complete"] != true {
		t.Fatalf("the first record: %v %v", first, err)
	}
	again, err := workCall(t, b, "record", req)
	if err != nil {
		t.Fatalf("the same completed event sent again must get the saved reply, got: %v", err)
	}
	if again["complete"] != true {
		t.Errorf("the saved reply of a complete record is complete: %v", again)
	}
}
