package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A line longer than the reader's buffer (a line edited by hand, or two files joined) is skipped like a broken line: the lines after
// it are still read, as answerRestores says ("a long line is skipped, not the rest").
func TestLongLineIsSkippedNotTheRest(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	scope := "/p"
	path := s.answerRestoresPath(scope)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	long := `{"pad":"` + strings.Repeat("x", 2*MaxLineBytes+10) + `"}` + "\n"
	if err := os.WriteFile(path, []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendAnswerRestore(scope, AnswerRestore{Stop: true, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if got := s.answerRestores(scope); len(got) != 1 {
		t.Fatalf("the undo after a long line is lost: %d undos read", len(got))
	}
	lpath := s.labelsPath("q")
	os.MkdirAll(filepath.Dir(lpath), 0o700)
	os.WriteFile(lpath, []byte(long), 0o600)
	if err := s.AppendLabel(Label{TraceID: "t", SpecID: "q", SpecHash: "h", Model: "m", Truth: "yes", Weight: 1, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	if ls, err := s.Labels("q", "h", "m"); err != nil || len(ls) != 1 {
		t.Fatalf("one long line stops every label of the question: %d %v", len(ls), err)
	}
	// gc must not remove what a long line may hold: it refuses, and the file stays as it was
	rpath := s.recordsPath("q")
	os.MkdirAll(filepath.Dir(rpath), 0o700)
	old := `{"trace_id":"aaaaaaaaaaaaaaaa","spec_id":"q","at":"2000-01-01T00:00:00Z"}` + "\n"
	os.WriteFile(rpath, []byte(old+long), 0o600)
	if _, err := s.GC("q", time.Now(), true); err == nil {
		t.Fatal("gc rewrote a file with a line it cannot read")
	}
	if data, _ := os.ReadFile(rpath); string(data) != old+long {
		t.Fatal("gc changed a file with a line it cannot read")
	}
}
