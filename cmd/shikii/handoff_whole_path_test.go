package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/handoff"
)

// From a subfolder, write names the record by its whole path (the short form names nothing there): read and write take that path back,
// and only a path below this project's own place.
func TestHandoffTakesBackTheWholePathItShows(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "handoff"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if _, err := runHandoff(root, notebookRequest{Operation: "handoff_write", Path: "audit/report.md", Content: "the report"}); err != nil {
		t.Fatal(err)
	}
	shown := shownHandoffPath(root, "audit/report.md")
	if !filepath.IsAbs(shown) {
		t.Fatalf("precondition: the whole path is shown: %s", shown)
	}
	got, err := runHandoff(root, notebookRequest{Operation: "handoff_read", Path: shown})
	if err != nil || got.(handoff.File).Content != "the report" {
		t.Errorf("the path that was shown is not read back: %v %v", got, err)
	}
	for _, p := range []string{filepath.Join(t.TempDir(), "x.md"), root + "/handoff/../labels/x", root + "/handoffs/x.md"} {
		if _, err := runHandoff(root, notebookRequest{Operation: "handoff_read", Path: p}); err == nil || !strings.Contains(err.Error(), "work-record path") {
			t.Errorf("%s is not in the place: %v", p, err)
		}
	}
}
