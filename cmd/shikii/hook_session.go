package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/hayaenfj/shikii/internal/rootfile"
)

func sessionPath(agent, id string) string {
	id = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, id)
	if id == "" {
		id = "no-session"
	}
	return filepath.Join(agent, "sessions", id+".json")
}

// sessionFilesPath is the kept working tree listing at request time (output of `git ls-files --stage`).
func sessionFilesPath(agent, id string) string {
	return strings.TrimSuffix(sessionPath(agent, id), ".json") + ".files"
}

// sessionLockBusy, when set (tests), is called each time lockSessionWithin finds the lock held and is about to wait: the moment another
// hook's read → change → write is in progress.
var sessionLockBusy func()

// lockSessionWithin takes the session lock, waiting at most wait (0: one try). ok is false when it was not taken (unlock is then a no-op).
func lockSessionWithin(agent, id string, wait time.Duration) (unlock func(), ok bool) {
	return lockPathWithin(sessionPath(agent, id)+".lock", wait, sessionLockBusy)
}

// updateSession serializes each hook update with planning and prepared recording.
func updateSession(agent, id string, fn func(s *hookSession)) error {
	unlock, ok := lockSessionWithin(agent, id, hookLockWait)
	if !ok {
		return errors.New("the session lock is unavailable; the update was not saved")
	}
	defer unlock()
	s, err := readSession(agent, id)
	if err != nil {
		return err
	}
	fn(s)
	syncDeferral(agent, id, s)
	return saveSession(agent, id, s)
}

// saveHookMutations applies the hook's changes to the session record under its lock. For a Stop it is also where the Stop's
// records (the routine check's and the guards' lines for records/guards.jsonl) are written: under the same lock, after checking
// that the next request did not replace the turn, so an overtaken Stop keeps nothing.
func saveHookMutations(agent, id, event string, snapshot *hookSession, out *hookOut, muts []func(*hookSession), records []guardRecord) error {
	apply := func(sess *hookSession) {
		for _, m := range muts {
			m(sess)
		}
	}
	if event != "stop" {
		return updateSession(agent, id, apply)
	}
	// keep writes the Stop's records. A file that cannot be written was refused before the Stop judged anything (keepStopRecords); a
	// write that fails only now leaves the changes of this Stop unapplied, and the caller ends the turn incomplete.
	keep := func(*hookSession) error { return appendGuardRecords(agent, records) }
	// the Stop of a stretch a slash command opened judges nothing of the request, so there is no completion to verify
	if out.Block || out.Halt != "" || snapshot.Request == "" || snapshot.GuardTurn != nil {
		// A Stop that stops the turn (or ends it incomplete) says so about its own turn. When the next request replaced that turn
		// while this Stop ran, nothing is saved and the caller says nothing: the block would be read as a judgment of the new request.
		overtaken := false
		var kept error
		err := updateSession(agent, id, func(sess *hookSession) {
			if overtaken = stopOvertaken(snapshot, sess); overtaken {
				return
			}
			if kept = keep(sess); kept == nil {
				apply(sess)
			}
		})
		if err == nil && overtaken {
			return errStopOvertaken
		}
		if err == nil {
			err = kept
		}
		return err
	}
	// Keep verification and the final session write inside the same commit boundary.
	return commitStopReasoning(agent, id, snapshot, func() error {
		sess, err := readSession(agent, id)
		if err != nil {
			return err
		}
		kept := keep(sess)
		if kept == nil {
			apply(sess)
		}
		syncDeferral(agent, id, sess)
		if err := saveSession(agent, id, sess); err != nil {
			return err
		}
		return kept
	})
}

// stopOvertaken reports whether the record now keeps another turn than the one this Stop ran for: the person's next request (only
// the request hook gives a record a new turn id), or, for the stretch a slash command opened, the request or notice that closed it or
// a newer stretch. A record that is gone is not this case.
func stopOvertaken(snapshot, current *hookSession) bool {
	if g := snapshot.GuardTurn; g != nil {
		if current.GuardTurn != nil {
			return current.GuardTurn.ID != g.ID
		}
		return current.TurnID != ""
	}
	return snapshot.TurnID != "" && current.TurnID != "" && current.TurnID != snapshot.TurnID
}

// readSession distinguishes a new session from an existing record that cannot be verified.
func readSession(agent, id string) (*hookSession, error) {
	s := &hookSession{}
	b, err := os.ReadFile(sessionPath(agent, id))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	restoreWorkReasoning(s)
	return s, nil
}

func loadSession(agent, id string) *hookSession {
	s, err := readSession(agent, id)
	if err != nil {
		hookLog(fmt.Sprintf("session %s: unreadable (%v)", id, err))
		return &hookSession{}
	}
	return s
}

// saveSession writes to tmp and renames (another process never reads a half-written file. Same style as editHooks).
func saveSession(agent, id string, s *hookSession) error {
	s.At = time.Now()
	b, err := encodeHookSession(s)
	if err != nil {
		return err
	}
	return writeSessionRecord(sessionPath(agent, id), b)
}

// writeSessionRecord writes a session record (a seam: tests make it fail).
var writeSessionRecord = writeAtomic

func writeAtomic(p string, b []byte) error { return writeAtomicMode(p, b, 0) }

// writeAtomicMode is writeAtomic with the permission bits of the new file set, on the temporary file before the rename (mode 0 leaves
// the temporary file's own 0600). It is set on the open file, so no link is followed.
func writeAtomicMode(p string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	// a new file of a random name (created exclusively, so a link there is never followed), removed when anything fails, so
	// no temporary file is left next to p. Its name does not grow with p's, so every name the file system takes is written.
	f, err := os.CreateTemp(filepath.Dir(p), ".write-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if err == nil && mode != 0 {
		err = f.Chmod(mode)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, p)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// cut cuts s to at most n bytes (without splitting a multibyte character).
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// sessionCaches are the files kept next to a session record and pruned with it (the longer suffix first): the tree listings
// and the tables of their uncommitted lines. The lines a guard stopped are kept per repository (guard_stopped.go).
var sessionCaches = []string{".guard.files", ".files", ".guard.lines", ".lines"}

// Expired receipts stay invalid, but accepted unresolved work must remain
// recoverable from a fresh preparation. Cleanup shares every writer's lock.
func pruneSessions(agent string) {
	pruneStoppedLines(agent)
	directory := filepath.Join(agent, "sessions")
	root, err := os.OpenRoot(directory)
	if err != nil {
		return
	}
	defer root.Close()
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".json") {
			pruneSessionRecord(root, name)
		} else {
			for _, suffix := range sessionCaches {
				if strings.HasSuffix(name, suffix) {
					pruneSessionRecord(root, strings.TrimSuffix(name, suffix)+".json")
					break
				}
			}
		}
	}
}

func pruneSessionRecord(root *os.Root, name string) {
	lock, err := rootfile.OpenNoFollow(root, name+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return
	}
	defer lock.Close()
	info, err := lock.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	gone := true // nothing of the session is alive after this: its record was removed (or was not there) and no cache of it is newer than the time to live
	f, err := rootfile.OpenNoFollow(root, name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err == nil {
		info, statErr := f.Stat()
		_ = f.Close()
		if statErr != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) <= hookSessionTTL {
			return
		}
		session, readErr := readPlanningSession(root, name)
		if readErr != nil {
			return
		} // Unverifiable work is never silently discarded.
		r := session.Reasoning
		if r != nil {
			for _, v := range r.Readings {
				if v == nil {
					return
				}
			}
			for _, v := range r.Trials {
				if v == nil {
					return
				}
			}
			for _, v := range r.Comparisons {
				if v == nil {
					return
				}
			}
			for _, v := range r.PendingResults {
				if v == nil {
					return
				}
			}
			for _, v := range r.PendingProcedures {
				if v == nil {
					return
				}
			}
		}
		if r != nil && (r.WikiPending || len(r.RequiredNotes) > 0 || len(r.PendingCaptures) > 0 || trialPendingCount(r) > 0 || pendingResultCount(r) > 0 || pendingProcedureCount(r) > 0 || r.Result != nil && (!r.Result.Ready || r.Finish == nil || r.Finish.Generation != r.Generation) || r.Procedure != nil && r.Procedure.CloseReport) {
			return
		}
		if session.Planning != nil && session.Planning.Work != nil && reasoningPublicationsPending(session.Planning.Work) {
			return
		}
		if root.Remove(name) != nil {
			return
		}
	} else if !os.IsNotExist(err) {
		return
	}
	// The tree listings (the request's, and the one a slash command's turn kept) and their tables of uncommitted lines are caches.
	// Remove only an old orphan, under the same lock.
	for _, suffix := range sessionCaches {
		cache := strings.TrimSuffix(name, ".json") + suffix
		f, err = rootfile.OpenNoFollow(root, cache, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			continue
		}
		info, err = f.Stat()
		_ = f.Close()
		if err == nil && info.Mode().IsRegular() {
			if time.Since(info.ModTime()) > hookSessionTTL {
				_ = root.Remove(cache)
			} else {
				gone = false
			}
		}
	}
	if gone {
		dropSessionLocks(root, name)
	}
}

// dropSessionLocks removes the three lock files of a session that is gone (<name>.lock, which the caller holds, and the work and planning
// locks, only when nobody holds them). They were left for good: each session ever seen kept up to three empty files.
func dropSessionLocks(root *os.Root, name string) {
	for _, suffix := range []string{".work.lock", ".planning.lock"} {
		f, err := rootfile.OpenNoFollow(root, name+suffix, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			continue
		}
		if info, err := f.Stat(); err == nil && info.Mode().IsRegular() && syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			_ = root.Remove(name + suffix)
		}
		_ = f.Close()
	}
	_ = root.Remove(name + ".lock")
}
