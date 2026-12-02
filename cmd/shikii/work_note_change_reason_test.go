package main

import (
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// A work record adds a mark of its own (" [work <8 characters> <12 characters>]", 29 bytes) to a note's change_reason, and the wiki's limit of 1000
// bytes was checked on the sum, after the note was already a required one: a change_reason of 972 to 1000 bytes was refused as "1001 bytes" to
// "1029 bytes" (a length nobody sent), and the required note stayed pending (wiki_pending) until it was sent again. A change_reason that cannot
// fit is now refused before anything is saved, with the limit that applies to a work record.
func TestWorkNoteChangeReasonLimitIsCheckedBeforeAnythingIsSaved(t *testing.T) {
	record := func(b notebook.Book, n int, after ...string) (map[string]any, error) {
		v, err := workCall(t, b, "prepare", map[string]any{"query": "synthetic evidence", "request": "check the change reason limit"})
		if err != nil {
			t.Fatal(err)
		}
		return workCall(t, b, "record", map[string]any{"receipt": v["receipt"],
			"observations": []any{map[string]any{"kind": "test", "title": "Checked the limit", "content": "The change reason limit was checked."}},
			"notes":        []any{map[string]any{"title": "A test note", "lesson": "Lessons are things.", "applies_to": "when testing", "kind": "fact", "scene": "testing", "sources": []string{"new1"}, "change_reason": strings.Repeat("r", n) + strings.Join(after, "")}}})
	}

	// the longest change_reason that fits next to the mark is saved
	b, _ := loopBook(t)
	if r, err := record(b, 971); err != nil || r["complete"] != true {
		t.Fatalf("a change_reason of 971 bytes fits: %v %v", r, err)
	}

	// one byte more cannot: refused at the entrance, naming the limit of a work record, and nothing is left pending
	b, _ = loopBook(t)
	r, err := record(b, 972)
	if err == nil || !strings.Contains(err.Error(), "971") {
		t.Fatalf("a change_reason of 972 bytes must be refused naming 971, got %v %v", r, err)
	}
	if r, err := record(b, 100); err != nil || r["complete"] != true {
		t.Fatalf("after the refusal a shorter change_reason is saved, with no obligation left behind: %v %v", r, err)
	} else if reasoning, _ := r["reasoning"].(map[string]any); reasoning != nil && reasoning["wiki_pending"] == true {
		t.Errorf("the refused note left a pending obligation: %v", reasoning)
	}

	// the same limit is measured on the same text: the spaces after a reason of 971 bytes are not part of it (they were measured at the
	// entrance but kept between the reason and the mark when it was saved, and the wiki then refused "1021 bytes")
	b, _ = loopBook(t)
	if r, err := record(b, 971, strings.Repeat(" ", 20)+"\n"); err != nil || r["complete"] != true {
		t.Fatalf("a change_reason of 971 bytes followed by spaces fits as well: %v %v", r, err)
	} else if reasoning, _ := r["reasoning"].(map[string]any); reasoning != nil && reasoning["wiki_pending"] == true {
		t.Errorf("a note left a pending obligation: %v", reasoning)
	}
}
