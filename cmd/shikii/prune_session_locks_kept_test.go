package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A lock file is never removed by the sweep of expired sessions: a hook that has opened it and not yet taken the flock would then hold a
// file that no path leads to, and the next hook would create a new one and take that lock as well. Two holders at once break the read,
// change, write of the session record. The files are empty, so leaving them costs nothing.
func TestPruneSessionsLeavesTheLockFileOfAnExpiredSessionForAWaiterToTake(t *testing.T) {
	agent := t.TempDir()
	dir := filepath.Join(agent, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * hookSessionTTL)
	record := filepath.Join(dir, "resumed.json")
	lock := record + ".lock"
	for _, p := range []string{record, lock} {
		if err := os.WriteFile(p, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	// a hook of the resumed session has opened the lock file and has not taken the flock yet
	waiter, err := os.OpenFile(lock, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer waiter.Close()
	pruneSessions(agent)
	if err := syscall.Flock(int(waiter.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("the waiter takes the lock of the file it opened: %v", err)
	}
	// a second hook of the same session must now find the lock held
	if unlock, ok := lockPathWithin(lock, 0, nil); ok {
		unlock()
		t.Fatalf("two holders of the session lock at once: the waiter holds a file the path no longer leads to, and a second hook holds a new one")
	}
}
