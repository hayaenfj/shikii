package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The lines a forget run keeps are appended to a file of the run's folder. When that file ends in a line that was cut (an interrupted run),
// the next lines start on a line of their own: written straight after the cut text they would join it into one line nothing can read.
func TestForgottenAppendLinesStartsANewLineAfterACutTail(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	f, err := s.NewForgotten(time.Now(), "run")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.Dir, "labels.jsonl")
	if err := os.WriteFile(path, []byte("{\"a\":1}\n{\"b\":"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.AppendLines("labels.jsonl", [][]byte{[]byte(`{"c":3}`)}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "\n{\"c\":3}\n") {
		t.Fatalf("the kept line was joined to the cut line before it: %q", got)
	}
}
