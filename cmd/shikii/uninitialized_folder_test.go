package main

import (
	"bytes"
	"os"
	"os/exec"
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

// Files of .shikii shared with git add -f come along into a worktree. It is still no project: a report saved there goes with it.
func TestAWorktreeWithPartOfTheStoreIsNoProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	git := func(a ...string) {
		if o, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, a...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, o)
		}
	}
	os.MkdirAll(filepath.Join(repo, ".shikii", "decisions"), 0o755)
	os.WriteFile(filepath.Join(repo, ".shikii", "decisions", "x.yaml"), []byte("id: x\n"), 0o644)
	git("init", "-q")
	git("add", "-f", ".shikii/decisions/x.yaml")
	git("commit", "-qm", "x")
	git("worktree", "add", "-q", filepath.Join(base, "wt"))
	t.Chdir(filepath.Join(base, "wt"))
	oi, oo := stdin, stdout
	var out bytes.Buffer
	stdin, stdout = strings.NewReader("the report"), &out
	defer func() { stdin, stdout = oi, oo }()
	err := cmdHandoff([]string{"write", "report.md"})
	if _, e := os.Stat(filepath.Join(base, "wt", ".shikii", "handoff", "report.md")); e == nil {
		t.Errorf("the report was saved in the worktree's own .shikii (err=%v, printed %q)", err, out.String())
	}
	if err == nil || !strings.Contains(err.Error(), "shikii init") {
		t.Errorf("the refusal must say what to do, got: %v", err)
	}
}

// With all of .shikii shared, project.json comes along too. It names the original folder, which is still there: the copy is no project
// until shikii init prepares it. A moved project's old folder is gone, and it stays one.
func TestACopyOfAWholeStoreIsNoProject(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	original, copied := filepath.Join(base, "repo"), filepath.Join(base, "wt")
	for _, dir := range []string{original, copied} {
		root := filepath.Join(dir, ".shikii")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writeProjectActivation(root, projectActivation{Version: projectInitVersionNow, Scope: original}); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(original)
	if _, _, err := agentProjectStore(); err != nil {
		t.Errorf("the project itself: %v", err)
	}
	t.Chdir(copied)
	if root, _, err := agentProjectStore(); err == nil || !strings.Contains(err.Error(), "shikii init") {
		t.Errorf("the copy was taken for the project: %s, %v", root, err)
	}
	if err := os.RemoveAll(original); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agentProjectStore(); err != nil {
		t.Errorf("a moved project: %v", err)
	}
}

// Another project made at the old place of a moved one has a store of its own: the moved project is no copy of it.
func TestAMovedProjectWithAnotherAtItsOldPlace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old, moved := filepath.Join(base, "old"), filepath.Join(base, "moved")
	for _, dir := range []string{old, moved} {
		root := filepath.Join(dir, ".shikii")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writeProjectActivation(root, projectActivation{Version: projectInitVersionNow, Scope: old}); err != nil {
			t.Fatal(err)
		}
		if storeID(root, true) == "" {
			t.Fatal("setup: no store id")
		}
	}
	t.Chdir(moved)
	if _, _, err := agentProjectStore(); err != nil {
		t.Errorf("the moved project is refused: %v", err)
	}
}
