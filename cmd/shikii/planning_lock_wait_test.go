package main

import (
	"os"
	"testing"
	"time"
)

// A hook that holds the session lock for a short read, change and write must not make a planning save give up: the hook waits for the
// lock up to hookLockWait, and so does the save (it failed at once with "the request record is being updated; retry").
func TestPlanningSessionLockWaitsForAHookHoldingIt(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	release, err := lockPlanningSession(dir, "session")
	if err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(300 * time.Millisecond); release() }()
	unlock, err := lockPlanningSession(dir, "session")
	if err != nil {
		t.Fatalf("the planning save gave up on a lock held for 300ms (a hook waits up to %v): %v", hookLockWait, err)
	}
	unlock()
}
