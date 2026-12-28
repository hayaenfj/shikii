package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder shikii was not initialized in (a worktree beside the project, above all) keeps no store: a command of the agent says so,
// as the MCP server does for the same folder, and creates nothing there.
func TestAgentCommandsCreateNoStoreInAnUninitializedFolder(t *testing.T) {
	const capture = `{"kind":"test","title":"t","content":"c","reference":"r","version":"1","observed_at":"2026-12-28T03:00:00Z"}`
	for _, c := range []struct {
		name  string
		run   func([]string) error
		args  []string
		input string
	}{
		{"handoff", cmdHandoff, []string{"write", "report.md"}, "the report"},
		{"wiki capture", cmdNotebook, []string{"capture"}, capture},
		{"wiki query", cmdNotebook, []string{"query", "invoice"}, ""},
		{"reflect", cmdReflect, []string{"query"}, ""},
		{"work", cmdWork, []string{"prepare"}, `{"query":"invoice","request":"route it"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			dir := t.TempDir()
			t.Chdir(dir)
			oldIn, oldOut := stdin, stdout
			var out bytes.Buffer
			stdin, stdout = strings.NewReader(c.input), &out
			defer func() { stdin, stdout = oldIn, oldOut }()
			err := c.run(c.args)
			if _, e := os.Stat(filepath.Join(dir, ".shikii")); e == nil {
				t.Errorf("created .shikii in a folder that is no project (err=%v, printed %q)", err, out.String())
			}
			if err == nil || !strings.Contains(err.Error(), "shikii init") {
				t.Errorf("the refusal must say what to do, got: %v", err)
			}
		})
	}
}
