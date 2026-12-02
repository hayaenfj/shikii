package notebook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// observed_at is stored in UTC, and the reader refuses a year outside 1970..9999 of that stored time. The check looked at the year in
// the time zone the writer gave, and converted to UTC afterwards, so a time that was in range where it was written (1970-01-01T05:00 at
// +09:00) was saved as 1969, which the reader then refused as "the saved source record is invalid": every later reflect query and
// wiki query without words stopped on it. A time past year 9999 in UTC (9999-12-31T23:59:59 at -05:00) could not be encoded at all,
// the error was dropped, and an empty source file was written. Both are refused when the source is captured, and nothing is written.
func TestCaptureRefusesATimeThatIsOutOfRangeInUTC(t *testing.T) {
	for name, at := range map[string]time.Time{
		"before 1970 in UTC": time.Date(1970, 1, 1, 5, 0, 0, 0, time.FixedZone("", 9*3600)),
		"after 9999 in UTC":  time.Date(9999, 12, 31, 23, 59, 59, 0, time.FixedZone("", -5*3600)),
	} {
		t.Run(name, func(t *testing.T) {
			b := forgetBook(t)
			_, err := b.CaptureObserved(Observation{Kind: "agent", Title: "edge", Content: "a time at the edge", Reference: "r", Version: "v", ObservedAt: at})
			if err == nil || !strings.Contains(err.Error(), "observed_at") {
				t.Fatalf("a time out of range in UTC must be refused naming observed_at, got %v", err)
			}
			if err := (Observation{Kind: "agent", Title: "edge", Content: "x", Reference: "r", Version: "v", ObservedAt: at}).Validate(); err == nil {
				t.Errorf("Validate must refuse it too (it checks without writing)")
			}
			if files, _ := filepath.Glob(filepath.Join(b.Root, "*", "*", "sources", "*.json")); len(files) > 0 {
				t.Errorf("nothing may be written for a refused source: %v", files)
			}
			if pending, err := b.PendingObservations(); err != nil || len(pending) != 0 {
				t.Errorf("a refused source leaves the queue as it was: %v, %v", pending, err)
			}
		})
	}

	// a time that is in range in UTC is kept whatever year the writer's zone shows (it was refused for the zone's year before)
	b := forgetBook(t)
	for i, at := range []time.Time{
		time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(1970, 1, 1, 9, 0, 0, 0, time.FixedZone("", 9*3600)),     // 1970-01-01T00:00Z
		time.Date(1969, 12, 31, 23, 0, 0, 0, time.FixedZone("", -5*3600)), // 1970-01-01T04:00Z, but 1969 where it was written
		time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC),
	} {
		if _, err := b.CaptureObserved(Observation{Kind: "agent", Title: "edge", Content: "in range " + string(rune('a'+i)), Reference: "r", Version: "v", ObservedAt: at}); err != nil {
			t.Errorf("%v is in range in UTC: %v", at, err)
		}
	}
	// PendingObservations offers two at a time and fails on a source it cannot read
	if pending, err := b.PendingObservations(); err != nil || len(pending) != 2 {
		t.Errorf("the sources in range are saved and readable: %d, %v", len(pending), err)
	}
	if captured, err := os.ReadFile(filepath.Join(sourcesDirOf(t, b), ".captured.json")); err != nil || strings.Count(string(captured), ",") != 3 {
		t.Errorf("all four are queued: %s, %v", captured, err)
	}
}

func sourcesDirOf(t *testing.T, b Book) string {
	t.Helper()
	dir, err := b.directory(false, "sources")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
