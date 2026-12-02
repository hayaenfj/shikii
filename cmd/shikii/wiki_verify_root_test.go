package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The retest.spec of a claim page is relative to the project root (updateClaims writes it that way and resolves it from the root). wiki verify
// loaded it from the process's folder, so from a subfolder every page failed with "no such file". And a page it could not retest ended the
// whole run: the pages after it (in name order) were never verified. Each page now fails on its own, the rest still run, and the error names every one that failed.
func TestWikiVerifyFindsTheRetestSpecFromASubfolderAndGoesOnPastAFailedPage(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".shikii", "decisions"), 0o755); err != nil {
		t.Fatal(err)
	}
	specPath := writeSpec(t, filepath.Join(root, ".shikii", "decisions"), "false") // intent.yaml
	if _, err := os.Stat(specPath); err != nil {
		t.Fatal(err)
	}
	pdir := filepath.Join(root, ".shikii", "wiki", "patterns")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	page := func(name, spec string) string {
		p := filepath.Join(pdir, name+".md")
		src := "---\nclaim: " + name + "\nstatus: tentative\nretest:\n  spec: " + spec + "\n  better: current\n  than: current\n---\n# " + name + "\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	page("a-missing-spec", ".shikii/decisions/not-there.yaml")
	if err := os.WriteFile(filepath.Join(pdir, "b-no-retest.md"), []byte("# an old page\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	page("c-real", ".shikii/decisions/intent.yaml") // no truths in the store: it gets as far as "no truths to retest on", which needs the spec to load

	sub := filepath.Join(root, "sub", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	var err error
	out := capture(t, func() error {
		err = cmdWiki([]string{"verify", "--local", "http://127.0.0.1:1", "--hosted", "", "--store", filepath.Join(root, ".shikii")})
		return nil
	})
	if err == nil {
		t.Fatalf("two pages could not be retested: want an error\n%s", out)
	}
	if !strings.Contains(out, "b-no-retest.md: no retest") {
		t.Errorf("the page after the failed one was not looked at:\n%s\nerr=%v", out, err)
	}
	if !strings.Contains(err.Error(), "a-missing-spec.md") || !strings.Contains(err.Error(), "c-real.md") {
		t.Errorf("the error must name every page that could not be retested: %v", err)
	}
	if strings.Contains(err.Error(), "c-real.md") && !strings.Contains(err.Error(), "no truths to retest on") {
		t.Errorf("c-real.md must get as far as loading its spec from the project root (then it has no truths): %v", err)
	}
}
