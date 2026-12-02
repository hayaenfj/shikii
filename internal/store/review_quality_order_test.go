package store

import (
	"testing"
	"time"
)

// Of several scores of the same text, the one checked last counts. When two labels carry the same time (an import, a copy) the order
// came from a map, so the same files gave a different Checked / Correct from one run to the next. A tie is now broken by the trace id.
func TestReviewQualityGivesTheSameResultWhenTwoChecksHaveTheSameTime(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	reviews := map[string]Review{
		"t1": {TraceID: "t1", InputsHash: "same", Truth: "yes", At: at.Add(-time.Hour)},
		"t2": {TraceID: "t2", InputsHash: "same", Truth: "no", At: at.Add(-time.Hour)},
	}
	labels := map[string]Label{
		"t1": {TraceID: "t1", Truth: "yes", Source: "ui", At: at},
		"t2": {TraceID: "t2", Truth: "yes", Source: "ui", At: at},
	}
	first := ReviewQuality(reviews, labels)
	for i := 0; i < 300; i++ {
		if got := ReviewQuality(reviews, labels); got != first {
			t.Fatalf("run %d: %+v, but the first run gave %+v", i, got, first)
		}
	}
	// the later check still wins over the earlier one (the rule the tie-break must not change)
	labels["t2"] = Label{TraceID: "t2", Truth: "yes", Source: "ui", At: at.Add(time.Minute)}
	if got := ReviewQuality(reviews, labels); got.Checked != 1 || got.Correct != 0 {
		t.Fatalf("the check made last counts (t2 said no, the person said yes): %+v", got)
	}
}
