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
