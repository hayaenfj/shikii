package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

// The proposer's context takes the confirmed pattern pages by their status, not by a line of text: a confirmed page whose status is
// quoted is taken, and a tentative page whose body quotes the line is not.
func TestProposerContextTakesConfirmedPagesByTheirStatus(t *testing.T) {
	wiki := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wiki, "patterns"), 0o755); err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{
		"a.md": "---\nclaim: QUOTED-CONFIRMED\nstatus: \"confirmed\"\n---\nbody\n",
		"b.md": "---\nclaim: TENTATIVE-PAGE\nstatus: tentative\n---\nset it to `status: confirmed` once retested\n",
	}
	for name, text := range pages {
		if err := os.WriteFile(filepath.Join(wiki, "patterns", name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := wikiContext(wiki, &spec.Spec{ID: "x", Type: "noul"}, "m")
	if !strings.Contains(got, "QUOTED-CONFIRMED") || strings.Contains(got, "TENTATIVE-PAGE") {
		t.Fatalf("confirmed pages only, by their status:\n%s", got)
	}
}
