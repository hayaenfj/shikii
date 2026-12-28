package main

import "testing"

// The conversations listed as heads (from the third on) carry their scoring targets too (skills/shikii/references/review.md).
func TestReflectHeadsCarryTheirTargets(t *testing.T) {
	st, scope, _ := reviewFixture(t)
	for n := 1; n <= 4; n++ {
		reviewSeed(t, st, scope, n)
	}
	v, err := reflectQueryWith(st.Dir, scope, reflectHeadsMax)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range v.Sources {
		if len(s.Targets) != 1 {
			t.Errorf("conversation %d (%s, head=%v): targets=%d, want 1", i+1, s.Source.ID, s.Head, len(s.Targets))
		}
	}
}

// left names a conversation whose wiki part is settled but whose scores are not, the third one too.
func TestReflectLeftNamesTheThirdConversationsScores(t *testing.T) {
	st, scope, h := reviewFixture(t)
	var ids []string
	for n := 1; n <= 3; n++ {
		id, _ := reviewSeed(t, st, scope, n)
		ids = append(ids, id)
	}
	out := reflectCall(t, h, map[string]any{"operation": "submit", "wiki": []map[string]any{{"sources": ids}}})
	left, _ := out["left"].([]any)
	if len(left) != 3 {
		t.Errorf("3 conversations wait for scores, left names %d: %v", len(left), left)
	}
	q := reflectCall(t, h, map[string]any{"operation": "query"})
	if n := len(q["sources"].([]any)); n != 3 {
		t.Errorf("3 conversations wait for scores, the query lists %d, more_pending=%v", n, q["more_pending"])
	}
}
