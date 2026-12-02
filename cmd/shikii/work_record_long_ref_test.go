package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// The reply of a record repeats the ref of every item, and the refusal of an unknown ref quotes it. A ref is the agent's free text (up to the input's
// 1 MiB), so a 100000-byte ref came back twice (the reply was 200 KB), past what a tool reply carries.
func TestRecordRepliesClipLongRefs(t *testing.T) {
	long := strings.Repeat("x", 100000)
	for name, fields := range map[string]map[string]any{
		"reviews":     {"reviews": []any{map[string]any{"ref": long, "answer": "yes", "reason": "r"}}},
		"memory":      {"memory": []any{map[string]any{"ref": long, "result": "helped", "decision": "d", "evidence": "e"}}},
		"maintenance": {"maintenance": []any{map[string]any{"ref": long, "reason": "r"}}},
		"reviewed":    {"reviewed": []any{long}},
	} {
		b, _ := loopBook(t)
		p, err := workCall(t, b, "prepare", map[string]any{"query": "q", "request": "r"})
		if err != nil {
			t.Fatal(err)
		}
		fields["receipt"] = p["receipt"]
		rec, err := workCall(t, b, "record", fields)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		raw, _ := json.Marshal(rec)
		if len(raw) > 4096 {
			t.Errorf("%s: a 100000-byte ref made a reply of %d bytes; the ref is clipped where it is echoed", name, len(raw))
		}
	}
}
