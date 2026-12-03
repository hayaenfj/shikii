package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeClaimPageFixture(t *testing.T, name, front string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("---\nclaim: a\n"+front+"---\n# body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func flowItems(n int) string { return "[" + strings.TrimSuffix(strings.Repeat("x, ", n), ", ") + "]" }

// (Found by an independent audit of the last fix before 0.46.5; each part is checked by undoing the code it covers.)
// The limit is exact (aliases that bring in 10000 nodes are read, 10001 are refused), an alias key that passes it is refused like a
// value (not dropped), and the values of the keys the machine owns are not counted (they are not written out by spec.WithoutAliases).
func TestClaimPageAliasBudgetIsExactCoversKeysAndSkipsKnownKeys(t *testing.T) {
	// a sequence of 9999 items is 10000 nodes
	if _, _, err := readClaimPage(writeClaimPageFixture(t, "at.md", "a: &a "+flowItems(9999)+"\nb: *a\n")); err != nil {
		t.Errorf("aliases that bring in exactly the limit are read: %v", err)
	}
	if _, _, err := readClaimPage(writeClaimPageFixture(t, "over.md", "a: &a "+flowItems(10000)+"\nb: *a\n")); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Errorf("one node past the limit is refused, got %v", err)
	}
	// the values use up the budget exactly (9999 + 1); the alias key that follows passes it and must be refused, not dropped
	if _, _, err := readClaimPage(writeClaimPageFixture(t, "key.md", "a: &a "+flowItems(9998)+"\nb: *a\nc: &k kk\nd: *k\n*k : v\n")); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Errorf("an alias key past the limit is refused, got %v", err)
	}
	// the machine's own keys are read by the typed decoder: 1200 aliases to a 9-node evidence line are not counted
	ev := "e: &e {date: d, model: m, result: r, verdict: supports}\nevidence: [" + strings.TrimSuffix(strings.Repeat("*e, ", 1200), ", ") + "]\n"
	if _, _, err := readClaimPage(writeClaimPageFixture(t, "known.md", ev)); err != nil {
		t.Errorf("aliases under a key the machine owns are not counted: %v", err)
	}
}

// An alias key whose anchor has a name the machine does not own, standing for a key it owns (`x: &k status`, `*k : tentative` is
// `status: tentative`), is that key: kept among the unknown keys it is written twice and the page cannot be read again.
func TestClaimPageAnAliasKeyThatStandsForAKnownKeyIsThatKey(t *testing.T) {
	path := writeClaimPageFixture(t, "inverse.md", "x: &k status\n*k : tentative\n")
	pg, body, err := readClaimPage(path)
	if err != nil {
		t.Fatal(err)
	}
	pg.Status = "confirmed"
	if err := writeClaimPage(path, pg, body); err != nil {
		t.Fatal(err)
	}
	again, _, err := readClaimPage(path)
	got, _ := os.ReadFile(path)
	if err != nil || again.Status != "confirmed" {
		t.Errorf("the page is readable with the new status: %v\n%s", err, got)
	}
}
