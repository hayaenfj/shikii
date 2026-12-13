package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The audit of 0.47.2 on the index of PairEffectsFor (.pair-index). The count with the index must equal the count from reading every
// file, whatever happened to a file between two counts, and the index must not change what the other readers of the folder do.

func indexedAssessment(t *testing.T, s Store, scope, id, key, phrase, result string) string {
	t.Helper()
	p := s.memoryAssessmentPath(scope, id, key)
	raw, _ := json.Marshal(MemoryAssessment{SourceID: id, Key: key, Phrase: phrase, Result: result, At: time.Now().UTC()})
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	return p
}

// countEveryAssessment is the count from reading every file (what 0.47.1 did), written apart from PairEffectsFor.
func countEveryAssessment(s Store, scope string) map[string]PairEffect {
	all := map[string]PairEffect{}
	s.eachAssessment(scope, func(a MemoryAssessment) {
		if a.Phrase == "" || !strings.HasPrefix(a.Key, "lesson:") {
			return
		}
		pe := all[PairKey(a.Key, a.Phrase)]
		if pe.add(a.Result) {
			all[PairKey(a.Key, a.Phrase)] = pe
		}
	})
	return all
}

const indexedLessonKey = "lesson:aaaaaaaaaaaaaaaa:1111111111111111"

// property 4: a file that could not be opened once (permission) and can be opened later
func TestTheIndexDoesNotKeepAFileItCouldNotRead(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	p := indexedAssessment(t, s, "/project", "d1", indexedLessonKey, "git commit", "unused")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	s.PairEffectsFor("/project", false)
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := s.PairEffectsFor("/project", false)
	if want := countEveryAssessment(s, "/project"); !reflect.DeepEqual(got, want) {
		t.Fatalf("with the index %v, reading every file %v", got, want)
	}
}

// property 4: a file counted once and no longer readable
func TestTheIndexSeesAFileThatCanNoLongerBeRead(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	p := indexedAssessment(t, s, "/project", "d1", indexedLessonKey, "git commit", "unused")
	s.PairEffectsFor("/project", false)
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	got, _ := s.PairEffectsFor("/project", false)
	if want := countEveryAssessment(s, "/project"); !reflect.DeepEqual(got, want) {
		t.Fatalf("with the index %v, reading every file %v", got, want)
	}
}

// property 4: same size, same time, other content (restored time)
func TestTheIndexSeesNewContentWithTheOldSizeAndTime(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	p := indexedAssessment(t, s, "/project", "d1", indexedLessonKey, "git commit", "unused")
	info, _ := os.Stat(p)
	s.PairEffectsFor("/project", false)
	raw, _ := os.ReadFile(p)
	raw2 := []byte(strings.Replace(string(raw), `"unused"`, `"unknow"`, 1))
	if len(raw2) != len(raw) {
		t.Fatal("setup")
	}
	os.WriteFile(p, raw2, 0o600)
	os.Chtimes(p, info.ModTime(), info.ModTime())
	got, _ := s.PairEffectsFor("/project", false)
	if want := countEveryAssessment(s, "/project"); !reflect.DeepEqual(got, want) {
		t.Fatalf("with the index %v, reading every file %v", got, want)
	}
}

// property 6: the report's reader lists the folder once (fast path) when it holds only assessment names
func TestTheIndexLeavesTheReportReaderItsFolderList(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	indexedAssessment(t, s, "/project", "d1", indexedLessonKey, "git commit", "unused")
	s.PairEffectsFor("/project", false)
	r := s.newAssessmentReader("/project")
	r.list()
	if r.root == nil {
		names, _ := os.ReadDir(filepath.Dir(s.memoryAssessmentPath("/project", "d1", indexedLessonKey)))
		var ns []string
		for _, n := range names {
			ns = append(ns, n.Name())
		}
		t.Fatalf("after the hook's count the report's reader no longer lists the folder (falls back to one open per quote); folder holds %v", ns)
	}
	r.root.Close()
}

// property 5: an index that is a named pipe, a link, a folder: no waiting, same count, person's file untouched
func TestAnIndexThatIsNotAnOrdinaryFileIsNotReadOrWrittenThrough(t *testing.T) {
	for _, kind := range []string{"fifo", "link", "dir", "huge"} {
		t.Run(kind, func(t *testing.T) {
			s := Store{Dir: t.TempDir()}
			p := indexedAssessment(t, s, "/project", "d1", indexedLessonKey, "git commit", "unused")
			idx := filepath.Join(filepath.Dir(p), pairIndexName)
			outside := filepath.Join(t.TempDir(), "person.txt")
			os.WriteFile(outside, []byte("mine"), 0o600)
			switch kind {
			case "fifo":
				if err := syscall.Mkfifo(idx, 0o600); err != nil {
					t.Fatal(err)
				}
			case "link":
				os.Symlink(outside, idx)
			case "dir":
				os.Mkdir(idx, 0o700)
			case "huge":
				f, _ := os.Create(idx)
				f.Truncate(pairIndexMax + 10)
				f.Close()
			}
			done := make(chan map[string]PairEffect, 1)
			go func() { a, _ := s.PairEffectsFor("/project", false); done <- a }()
			select {
			case got := <-done:
				if want := countEveryAssessment(s, "/project"); !reflect.DeepEqual(got, want) || len(got) != 1 {
					t.Fatalf("with the index %v, reading every file %v", got, want)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("waited on the index")
			}
			if b, _ := os.ReadFile(outside); string(b) != "mine" {
				t.Fatalf("the person's file was changed: %q", b)
			}
			names, _ := os.ReadDir(filepath.Dir(p))
			for _, n := range names {
				if strings.HasPrefix(n.Name(), pairIndexName+".") {
					t.Fatalf("a temporary file stays: %s", n.Name())
				}
			}
			if _, err := s.MemoryAssessments("/project"); err != nil {
				t.Fatalf("MemoryAssessments: %v", err)
			}
		})
	}
}

// property 5: a folder that cannot be written
func TestTheCountIsTheSameInAFolderThatCannotBeWritten(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	p := indexedAssessment(t, s, "/project", "d1", indexedLessonKey, "git commit", "unused")
	os.Chmod(filepath.Dir(p), 0o500)
	defer os.Chmod(filepath.Dir(p), 0o700)
	got, _ := s.PairEffectsFor("/project", false)
	if want := countEveryAssessment(s, "/project"); !reflect.DeepEqual(got, want) || len(got) != 1 {
		t.Fatalf("with the index %v, reading every file %v", got, want)
	}
}
