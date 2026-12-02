package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// pruneSessions took the lock of a record to remove it safely (it creates one when there is none), removed the record, and left the lock: each
// session ever seen kept up to three empty files (<id>.json.lock, .work.lock, .planning.lock) for good; only `shikii forget` removed them.
// The locks of a session that is gone are removed with it; the locks of a session that is not gone stay.
func TestPruneSessionsRemovesTheLocksOfASessionThatIsGone(t *testing.T) {
	agent := t.TempDir()
	dir := filepath.Join(agent, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * hookSessionTTL)
	touch := func(name string, when time.Time, content string) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	locks := []string{".json.lock", ".json.work.lock", ".json.planning.lock"}
	// gone: an expired record with its three locks
	touch("work-gone.json", old, "{}")
	// gone: only an old cache is left of the session (an orphan), with a lock
	touch("work-orphan.files", old, "x")
	// not gone: a recent record with its locks
	touch("work-live.json", time.Now(), "{}")
	// not gone: the record is expired (it is removed), but a cache of the session is recent, so the session may still be at work
	touch("work-busy.json", old, "{}")
	touch("work-busy.files", time.Now(), "x")
	for _, id := range []string{"work-gone", "work-orphan", "work-live", "work-busy"} {
		for _, l := range locks {
			touch(id+l, old, "")
		}
	}
	pruneSessions(agent)

	exists := func(name string) bool {
		_, err := os.Lstat(filepath.Join(dir, name))
		return err == nil
	}
	for _, id := range []string{"work-gone", "work-orphan"} {
		for _, l := range locks {
			if exists(id + l) {
				t.Errorf("%s was left behind by the session that is gone", id+l)
			}
		}
	}
	if exists("work-gone.json") || exists("work-orphan.files") {
		t.Errorf("the expired record and the orphan cache are removed")
	}
	if !exists("work-live.json") {
		t.Errorf("the record of work-live is not expired and must stay")
	}
	for _, id := range []string{"work-live", "work-busy"} {
		for _, l := range locks {
			if !exists(id + l) {
				t.Errorf("%s belongs to a session that is not gone and must stay", id+l)
			}
		}
	}
}
