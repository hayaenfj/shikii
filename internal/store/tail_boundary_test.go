package store

import (
	"crypto/sha256"
	"encoding/hex"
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

// The same boundary for the deliveries of lessons (MemoryDeliveries): a whole first line of the window is read, not skipped as if it were cut.
func TestMemoryDeliveriesTakeAWholeFirstLine(t *testing.T) {
	s, d, _ := memoryStoreFixture(t)
	d.At = time.Now().UTC()
	path := s.memoryPath(d.Scope)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(d)
	target := string(b) + "\n"
	filler := strings.Repeat("x", feedbackReadMax-len(target)-1) + "\n"
	if err := os.WriteFile(path, []byte("{\"pad\":1}\n"+target+filler), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.MemoryDeliveries(d.Scope)
	if err != nil || len(got) != 1 || got[0].ID != d.ID {
		t.Fatalf("the whole line at the start of the window is dropped: %v %v", got, err)
	}
}

// The hash of the history a reader saw (CurrentHash) must be the hash the reader computed while it read (readRecentFeedback), also when the
// window starts exactly at the head of a line: if one of them thought the first line was cut and the other did not, a change check would
// say the history changed (or did not) wrongly.
func TestFeedbackHashAgreesWithTheReadAtALineBoundary(t *testing.T) {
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
	capture := sha256.New()
	if _, err := s.readRecentFeedback(scope, capture); err != nil {
		t.Fatal(err)
	}
	current, err := (FeedbackRead{store: s, scope: scope}).CurrentHash(make([]byte, 32<<10))
	if err != nil {
		t.Fatal(err)
	}
	if read := hex.EncodeToString(capture.Sum(nil)); read != current {
		t.Fatalf("the hash taken while reading (%s) is not the hash of the history now (%s) though nothing changed", read, current)
	}
}
