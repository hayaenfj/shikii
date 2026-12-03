package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

func lockTestBook(t *testing.T) notebook.Book {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	b := notebook.Book{Root: filepath.Join(dir, ".shikii"), Scope: dir}
	if err := os.MkdirAll(b.Root, 0o700); err != nil {
		t.Fatal(err)
	}
	return b
}

func lockTestPrepare(t *testing.T, b notebook.Book) string {
	v, err := runWork(b.Root, b.Scope, "prepare", workRequest{Query: "probe topic"})
	if err != nil {
		t.Fatal(err)
	}
	return loopObject(t, v)["receipt"].(string)
}

func TestRecordWaitsForAHookHoldingTheSessionLock(t *testing.T) {
	b := lockTestBook(t)
	r := lockTestPrepare(t, b)
	tok, err := workDecode(r)
	if err != nil {
		t.Fatal(err)
	}
	unlock, ok := lockSessionWithin(b.Root, tok.Session, 0)
	if !ok {
		t.Fatal("lock")
	}
	released := make(chan struct{})
	go func() { time.Sleep(300 * time.Millisecond); unlock(); close(released) }()
	v, err := runWork(b.Root, b.Scope, "record", workRequest{Receipt: r, Observations: []workObservation{{Kind: "test", Title: "t", Content: "c"}}, Result: &workCompletion{Changed: "did"}})
	<-released
	if err != nil || !loopObject(t, v)["complete"].(bool) {
		t.Errorf("record refused while the hook held the session lock for 300ms (the hook itself waits up to %v)", hookLockWait)
	}
}

// The commit of a work turn (commitWorkTurn: a receipt's reflection, a reading, an assignment) waits for a hook that holds the session lock
// for a short read, change and write, as a hook waits for it: it refused at once with "the session is being updated; retry the same work".
func TestWorkCommitWaitsForAHookHoldingTheSessionLock(t *testing.T) {
	repo, root, _ := planningFixture(t)
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "planning", "cwd": repo, "prompt": planningTestRequest})
	b := notebook.Book{Root: root, Scope: feedbackScope(repo)}
	v, err := workCall(t, b, "prepare", map[string]any{"session_id": "planning", "turn_id": loadSession(root, "planning").TurnID, "query": "CSV filters"})
	if err != nil {
		t.Fatal(err)
	}
	token, err := workDecode(v["receipt"].(string))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := openWorkSessions(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	name := filepath.Base(sessionPath(root, "planning"))
	unlock, ok := lockSessionWithin(root, "planning", 0)
	if !ok {
		t.Fatal("the session lock was not free")
	}
	go func() { time.Sleep(300 * time.Millisecond); unlock() }()
	ran := false
	err = commitWorkTurn(dir, name, b.Scope, token, func() error { ran = true; return nil })
	if err != nil || !ran {
		t.Fatalf("the commit gave up on a lock a hook held for 300ms (a hook waits up to %v): ran=%v err=%v", hookLockWait, ran, err)
	}
}
