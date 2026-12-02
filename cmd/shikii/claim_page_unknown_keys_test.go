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

// An unknown key that is an alias (summary: *c) to an anchor on a key the machine owns (claim: &c ...) lost its anchor when the page was
// written (the known keys are written from their values), so the page could not be read again: "unknown anchor 'c' referenced". Each alias
// of an unknown key is written as the value it points to.
func TestWriteClaimPageKeepsAnAliasOfAnUnknownKeyReadable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.md")
	src := "---\nclaim: &c a claim\nstatus: tentative\nsummary: *c\nnotes: [*c, plain]\n---\n# body\n"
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
	again, _, err := readClaimPage(path)
	if err != nil {
		t.Fatalf("the page written after a status change must be readable: %v", err)
	}
	got, _ := os.ReadFile(path)
	if again.Status != "confirmed" || !strings.Contains(string(got), "summary: a claim") || !strings.Contains(string(got), "notes: [a claim, plain]") {
		t.Errorf("the alias must be written as the value it points to:\n%s", got)
	}
	// a negative control: aliases that expand to a very large value are refused. The bomb has 10^5 nodes when written out: more than the
	// limit, and small enough to finish, so a missing limit fails this test instead of never ending
	bomb := "---\nclaim: a\nl0: &l0 [x, x, x, x, x, x, x, x, x, x]\n"
	for i := 1; i <= 4; i++ {
		prev := "*l" + string(rune('0'+i-1))
		bomb += "l" + string(rune('0'+i)) + ": &l" + string(rune('0'+i)) + " [" + strings.TrimSuffix(strings.Repeat(prev+", ", 10), ", ") + "]\n"
	}
	bomb += "---\n# body\n"
	bombPath := filepath.Join(dir, "bomb.md")
	if err := os.WriteFile(bombPath, []byte(bomb), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readClaimPage(bombPath); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Errorf("an alias that expands without limit must be refused naming the aliases, got %v", err)
	}
}

// The limit on what the aliases expand to is the page's, not each key's: many keys that each point to a large (but allowed) value
// together took gigabytes. And an alias in the place of a key (`*c : bar`) is written out as the key it points to as well, or the
// page cannot be read after a status change.
func TestClaimPageAliasesAreBoundedForThePageAndAlsoAsKeys(t *testing.T) {
	dir := t.TempDir()
	big := "big: &big [" + strings.TrimSuffix(strings.Repeat("x, ", 6000), ", ") + "]\n"
	path := filepath.Join(dir, "many.md")
	if err := os.WriteFile(path, []byte("---\nclaim: a\n"+big+"u1: *big\nu2: *big\n---\n# body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readClaimPage(path); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Errorf("three copies of a 6000-node value pass the limit of the page: want a refusal naming the aliases, got %v", err)
	}
	keyed := filepath.Join(dir, "keyed.md")
	if err := os.WriteFile(keyed, []byte("---\nclaim: &c sum\nstatus: tentative\n*c : bar\n---\n# body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pg, body, err := readClaimPage(keyed)
	if err != nil {
		t.Fatal(err)
	}
	pg.Status = "confirmed"
	if err := writeClaimPage(keyed, pg, body); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readClaimPage(keyed); err != nil {
		t.Errorf("the page written after a status change must be readable: %v", err)
	}
}
