package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The time limit of a hook's git questions (hookGitTimeout) kills git, but not what git started. A child that outlives it (an fsmonitor hook,
// a clean filter) keeps git's output pipes open, and Cmd.Run / Wait wait for the pipes to close when there is no WaitDelay: the hook went on
// for as long as the child lived, up to the agent's own time limit, and the answer of that turn was lost.
func TestTreeStateReturnsWithinTheGitLimitWhenAChildOfGitHangs(t *testing.T) {
	repo := gitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo, "init")
	script := filepath.Join(t.TempDir(), "fsmonitor.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 8\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.fsmonitor")
	t.Setenv("GIT_CONFIG_VALUE_0", script)
	old := hookGitTimeout
	hookGitTimeout = 500 * time.Millisecond
	t.Cleanup(func() { hookGitTimeout = old })
	start := time.Now()
	treeStateWithScope(repo)
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("treeStateWithScope took %v with hookGitTimeout %v: the child of the killed git kept its pipes open", took, hookGitTimeout)
	}
}
