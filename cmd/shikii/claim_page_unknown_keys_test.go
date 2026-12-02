package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The machine owns the keys it knows (claim, status, applies_to, evidence, retest). A key it does not know (an author's field, a version, a
// date) belongs to the person and "is written back as read". It was read into typed values and re-encoded: version 1.10 became 1.1, code 007
// became 7, the date 2026-10-18 became 2026-10-18T00:00:00Z, and a person's quoting changed, whenever the page's status was changed on the
// page, by tune or by wiki verify. The unknown keys are now kept as the nodes that were read, so the text of each value survives.
func TestWriteClaimPageKeepsTheValuesOfUnknownFrontMatterKeysAsWritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.md")
	src := "---\nclaim: a claim\nstatus: tentative\nversion: 1.10\ncode: 007\nreviewed: 2026-10-18\ntags: [a, b]\nnested:\n  note: \"keep: this\"\nauthor: 'someone'\n---\n# body\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	pg, body, err := readClaimPage(path)
	if err != nil {
		t.Fatal(err)
	}
	pg.Status = "confirmed"
	if err := writeClaimPage(path, pg, body); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, want := range []string{"status: confirmed", "claim: a claim", "version: 1.10\n", "code: 007\n", "reviewed: 2026-10-18\n", "tags: [a, b]", "note: \"keep: this\"", "author: 'someone'", "# body\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page lost %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "T00:00:00Z") || strings.Contains(text, "version: 1.1\n") || strings.Contains(text, "code: 7\n") {
		t.Errorf("a value of an unknown key was rewritten:\n%s", text)
	}
	// written again from what was read, the page is the same (nothing drifts on every status change)
	pg2, body2, err := readClaimPage(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeClaimPage(path, pg2, body2); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(path)
	if string(again) != text {
		t.Errorf("a second write changed the page:\n--- first\n%s\n--- second\n%s", text, again)
	}
}
