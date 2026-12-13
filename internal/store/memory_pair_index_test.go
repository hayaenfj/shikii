package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// A tool call counts the assessments per (lesson, door). Reading every assessment file for that grows with the project's history
// (measured on this project in December 2026: 4,927 files, 125-160 ms at every tool call that a lesson names). The counted fields are
// kept beside the files in one index, checked against each file's size and modification time: only a new or changed file is read.
func TestPairEffectsReadOnlyNewOrChangedAssessments(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	scope := "/project"
	save := func(id, key, phrase, result, agent string) string {
		t.Helper()
		p := s.memoryAssessmentPath(scope, id, key)
		raw, err := json.Marshal(MemoryAssessment{SourceID: id, Key: key, Phrase: phrase, Result: result, Agent: agent, At: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	settle := func(paths ...string) { // an index never trusts a file written or changed in the last moments: let them grow old
		t.Helper()
		old := time.Now().Add(-time.Hour)
		for _, p := range paths {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
		waitForTheIndexToTrust(t)
	}
	reads := func(fn func()) int64 {
		before := assessmentReads.Load()
		fn()
		return assessmentReads.Load() - before
	}
	a := save("d1", "lesson:aaaaaaaaaaaaaaaa:1111111111111111", "git commit", "unused", "")
	b := save("d2", "lesson:aaaaaaaaaaaaaaaa:1111111111111111", "git commit", "unused", "")
	c := save("d3", "lesson:bbbbbbbbbbbbbbbb:2222222222222222", "go test", "helpful", "sub")
	settle(a, b, c)
	commit := PairKey("lesson:aaaaaaaaaaaaaaaa:1111111111111111", "git commit")
	test := PairKey("lesson:bbbbbbbbbbbbbbbb:2222222222222222", "go test")
	wantAll := map[string]PairEffect{commit: {Unused: 2}, test: {Helpful: 1}}
	var all, audience map[string]PairEffect
	if n := reads(func() { all, audience = s.PairEffectsFor(scope, true) }); n != 3 || !reflect.DeepEqual(all, wantAll) || !reflect.DeepEqual(audience, map[string]PairEffect{test: {Helpful: 1}}) {
		t.Fatalf("the first count reads every file: %d reads, all %v, subagents %v", n, all, audience)
	}
	if n := reads(func() { all, audience = s.PairEffectsFor(scope, false) }); n != 0 || !reflect.DeepEqual(all, wantAll) || !reflect.DeepEqual(audience, map[string]PairEffect{commit: {Unused: 2}}) {
		t.Fatalf("unchanged files are not read again: %d reads, all %v, own agent %v", n, all, audience)
	}
	// a changed assessment (the same file, another result) and a new one are read; the others are not
	save("d2", "lesson:aaaaaaaaaaaaaaaa:1111111111111111", "git commit", "helpful", "")
	d := save("d4", "lesson:bbbbbbbbbbbbbbbb:2222222222222222", "go test", "unused", "")
	settle(b, d)
	wantAll = map[string]PairEffect{commit: {Helpful: 1, Unused: 1}, test: {Helpful: 1, Unused: 1}}
	if n := reads(func() { all, _ = s.PairEffectsFor(scope, false) }); n != 2 || !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("only the changed and the new file are read: %d reads, all %v", n, all)
	}
	// a removed assessment (shikii forget) no longer counts
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	wantAll[commit] = PairEffect{Helpful: 1}
	if n := reads(func() { all, _ = s.PairEffectsFor(scope, false) }); n != 0 || !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("a removed file leaves the count: %d reads, all %v", n, all)
	}
	// a broken index is not believed: the files decide
	index := filepath.Join(filepath.Dir(b), pairIndexName)
	if err := os.WriteFile(index, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := reads(func() { all, _ = s.PairEffectsFor(scope, false) }); n != 3 || !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("with a broken index every file is read: %d reads, all %v", n, all)
	}
	// an index of another format, or a larger one than shikii writes, is not believed either, even when everything it says about
	// the files matches them
	info, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	inode, ctime, _ := fileChange(info)
	lying := map[string]pairIndexEntry{filepath.Base(b): {Size: info.Size(), Mod: info.ModTime().UnixNano(), Inode: inode, Changed: ctime,
		Key: "lesson:aaaaaaaaaaaaaaaa:1111111111111111", Phrase: "git commit", Result: "unused"}}
	believed := map[string]PairEffect{commit: {Unused: 1}, test: wantAll[test]}
	for _, c := range []struct {
		name   string
		format int
		pad    int
		want   map[string]PairEffect
	}{
		{"control: the same entry in a good index is believed", pairIndexFormat, 0, believed},
		{"another format", pairIndexFormat + 1, 0, wantAll},
		{"too large", pairIndexFormat, pairIndexMax, wantAll},
	} {
		lie, _ := json.Marshal(map[string]any{"format": c.format, "files": lying})
		lie = append(lie, bytes.Repeat([]byte(" "), c.pad)...)
		if err := os.WriteFile(index, lie, 0o600); err != nil {
			t.Fatal(err)
		}
		if all, _ = s.PairEffectsFor(scope, false); !reflect.DeepEqual(all, c.want) {
			t.Fatalf("%s: all %v, want %v", c.name, all, c.want)
		}
	}
	// a file written a moment ago is read every time until it is old enough to trust its times
	save("d5", "lesson:bbbbbbbbbbbbbbbb:2222222222222222", "go test", "helpful", "")
	wantAll[test] = PairEffect{Helpful: 2, Unused: 1}
	for i := 0; i < 2; i++ {
		if n := reads(func() { all, _ = s.PairEffectsFor(scope, false) }); n != 1 || !reflect.DeepEqual(all, wantAll) {
			t.Fatalf("a file just written is read again: %d reads, all %v", n, all)
		}
	}
}

// waitForTheIndexToTrust shortens the time a file must be left alone before the index keeps it (two seconds outside the tests)
// and waits that long: the status change time of a file cannot be set, so a test can only let it grow old. The shortened time is
// still far above the step in which Linux stamps it.
func waitForTheIndexToTrust(t *testing.T) {
	t.Helper()
	if pairIndexSettle > 200*time.Millisecond {
		was := pairIndexSettle
		pairIndexSettle = 200 * time.Millisecond
		t.Cleanup(func() { pairIndexSettle = was })
	}
	time.Sleep(pairIndexSettle + 50*time.Millisecond)
}
