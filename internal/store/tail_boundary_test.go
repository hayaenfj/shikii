package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// When the last 4MB of the history begin exactly at the head of a line, that line is whole and is read (as readCoverage does).
func TestRecentFeedbackTakesAWholeFirstLine(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	scope := "/p"
	path := s.feedbackPath(scope)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(Feedback{ID: "edge", Request: "r", Summary: "s", Reply: "y", At: time.Now().UTC()})
	target := string(b) + "\n"
	filler := strings.Repeat("x", feedbackReadMax-len(target)-1) + "\n"
	if err := os.WriteFile(path, []byte("{\"pad\":1}\n"+target+filler), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.RecentFeedback(scope)
	if err != nil || len(got) != 1 || got[0].ID != "edge" {
		t.Fatalf("the whole line at the start of the window is dropped: %v %v", got, err)
	}
}
