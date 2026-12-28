package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTreeIsReadWithAnUnbornNestedRepository(t *testing.T) {
	for _, kind := range []string{"nested repository without a commit", "a file that cannot be read"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			dir := t.TempDir()
			git := func(args ...string) {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v %s", args, err, out)
				}
			}
			git("init", "-q")
			os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600)
			if strings.HasPrefix(kind, "nested") {
				os.Mkdir(filepath.Join(dir, "sub"), 0o700)
				git("init", "-q", "sub")
				os.WriteFile(filepath.Join(dir, "sub", "z"), []byte("z\n"), 0o600)
			} else {
				os.WriteFile(filepath.Join(dir, "secret"), []byte("s\n"), 0o000)
			}
			_, before, ok1, _, _ := treeStateWithScope(dir)
			os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\nBADWORD\n"), 0o600)
			_, after, ok2, _, _ := treeStateWithScope(dir)
			if got := changedFiles(before, after); !ok1 || !ok2 || len(got) != 1 || got[0] != "a.txt" {
				t.Errorf("a.txt changed: listed %v %v, changed files %v", ok1, ok2, got)
			}
		})
	}
}

// treeOfOneChange changes a.txt beside what setup puts in the repository, and the listing must name that change.
func treeOfOneChange(t *testing.T, setup func(dir string, git func(...string))) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600)
	setup(dir, git)
	_, before, ok1, _, _ := treeStateWithScope(dir)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\nBADWORD\n"), 0o600)
	_, after, ok2, _, _ := treeStateWithScope(dir)
	if got := changedFiles(before, after); !ok1 || !ok2 || len(got) != 1 || got[0] != "a.txt" {
		t.Errorf("a.txt changed: listed %v %v, changed files %v", ok1, ok2, got)
	}
}

// A file Git tracks although an ignore rule names it is added in a second step: that step leaves out what cannot be read, too.
func TestTreeIsReadWithAnUnreadableTrackedIgnoredFile(t *testing.T) {
	treeOfOneChange(t, func(dir string, git func(...string)) {
		os.WriteFile(filepath.Join(dir, "local.env"), []byte("k\n"), 0o600)
		git("add", "-A")
		git("commit", "-q", "-m", "x")
		os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("local.env\n"), 0o600)
		os.Chmod(filepath.Join(dir, "local.env"), 0)
	})
}

// git-lfs that is not installed: its filter is required, and git stops at the first file it is for.
func TestTreeIsReadWithoutTheProgramOfARequiredFilter(t *testing.T) {
	treeOfOneChange(t, func(dir string, git func(...string)) {
		git("config", "filter.lfs.clean", "no-such-git-lfs clean")
		git("config", "filter.lfs.required", "true")
		os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.bin filter=lfs\n"), 0o600)
		os.WriteFile(filepath.Join(dir, "z.bin"), []byte("k\n"), 0o600)
	})
}

// The same filter on a file that is tracked and ignored: git add -A never meets it, the second step does.
func TestTreeIsReadWithARequiredFilterOnATrackedIgnoredFile(t *testing.T) {
	treeOfOneChange(t, func(dir string, git func(...string)) {
		os.WriteFile(filepath.Join(dir, "z.bin"), []byte("k\n"), 0o600)
		git("add", "-A")
		git("commit", "-q", "-m", "x")
		os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.bin\n"), 0o600)
		os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.bin filter=lfs\n"), 0o600)
		git("config", "filter.lfs.clean", "no-such-git-lfs clean")
		git("config", "filter.lfs.required", "true")
	})
}
