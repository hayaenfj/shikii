package main

import (
	"fmt"
	"strings"
	"testing"
)

// The result's fields have limits in bytes (changed 12000), and the whole result is saved as one observation, which holds 64 KiB. The saved text
// is JSON, where < > & were written as 6-byte escapes, so a changed of 12000 "<" (inside its limit) was 72000 bytes and the record was refused with
// "an observation must fit 64 KiB". The three fields at their limits, made of those characters, were refused the same way.
func TestWorkResultAtItsFieldLimitsIsSaved(t *testing.T) {
	for name, result := range map[string]map[string]any{
		"changed of <":                    {"changed": strings.Repeat("<", 12000)},
		"changed of < and a full checked": {"changed": strings.Repeat("<", 12000), "checked": strings.Repeat("x", 12000)},
	} {
		b, _ := loopBook(t)
		p, err := workCall(t, b, "prepare", map[string]any{"query": "q", "request": "r"})
		if err != nil {
			t.Fatal(err)
		}
		rec, err := workCall(t, b, "record", map[string]any{"receipt": p["receipt"], "result": result})
		if err != nil || rec["complete"] != true {
			t.Errorf("%s: a result inside its limits is saved, got complete=%v errors=%v err=%v", name, rec["complete"], fmt.Sprint(rec["errors"]), err)
		}
	}
}
