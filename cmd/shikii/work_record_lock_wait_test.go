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
