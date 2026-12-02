package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A symlink in the repository holds only its target's path. The guard must not read through it: the content of a file outside the
// repository is not something the turn added, and a link to a FIFO must not make the check wait for a writer (readGuardFile refuses both).
func TestGuardInputDoesNotReadThroughASymlink(t *testing.T) {
	patientGit(t)
	repo := gitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# project\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo, "init")
	_, before, listed, _, _ := treeStateWithScope(repo)
	if !listed {
		t.Fatal("premise: the listing at the request is taken")
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("this line has FORBIDDENWORD in it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "link.txt")); err != nil {
		t.Fatal(err)
	}
	_, after, _, _, _ := treeStateWithScope(repo)
	changed := changedFiles(before, after)
	if len(changed) == 0 {
		t.Fatal("premise: the new symlink is a changed file")
	}
	in := guardTurnInput(repo, listingHeader("r")+before, changed, true, "", time.Time{})
	if got := strings.Join(in.Added["link.txt"], "|"); got != "" {
		t.Fatalf("the added lines of a symlink must not be its target's content, got %q (changed=%v)", got, changed)
	}
	// the same for the two other readers of the working tree (shikii guard try)
	if got := strings.Join(guardWorkingTreeInput(repo).Added["link.txt"], "|"); got != "" {
		t.Fatalf("guardWorkingTreeInput read through a symlink: %q", got)
	}
	out, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(out))
	if got := strings.Join(guardSinceInput(repo, head).Added["link.txt"], "|"); got != "" {
		t.Fatalf("guardSinceInput read through a symlink: %q", got)
	}
}

func TestGuardInputReturnsForASymlinkToAFIFO(t *testing.T) {
	patientGit(t)
	repo := gitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# project\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo, "init")
	_, before, _, _, _ := treeStateWithScope(repo)
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fifo, filepath.Join(repo, "evil")); err != nil {
		t.Fatal(err)
	}
	_, after, _, _, _ := treeStateWithScope(repo)
	done := make(chan struct{})
	go func() {
		guardTurnInput(repo, listingHeader("r")+before, changedFiles(before, after), true, "", time.Time{})
		guardWorkingTreeInput(repo)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close() // release the blocked open so the goroutine ends
		}
		t.Fatal("the guard input did not return in 5 seconds: it opened a FIFO through a symlink and waits for a writer")
	}
}
