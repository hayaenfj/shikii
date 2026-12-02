package calib

import (
	"math"
	"testing"
	"time"
)

// A probability far outside 0..1 (a hand-edited or broken saved label can hold one) still ends up in the first or the last bin, and the
// call returns. The loops that settle a value on the edge of its bin ran before the clamp, so a value near the integer limit (1e300, +Inf)
// kept them running for hours.
func TestReliabilityReturnsForAProbabilityFarOutsideZeroToOne(t *testing.T) {
	for _, tc := range []struct {
		p    float64
		last bool
	}{{1e300, true}, {math.Inf(1), true}, {1.5, true}, {-1e300, false}, {math.Inf(-1), false}, {-0.5, false}, {math.NaN(), false}} {
		done := make(chan []Bin, 1)
		go func() { done <- Reliability([]float64{tc.p}, []bool{true}, nil, 10) }()
		select {
		case rel := <-done:
			at := 0
			if tc.last {
				at = 9
			}
			if rel[at].N != 1 {
				t.Errorf("p=%v belongs to the bin %d, got %+v", tc.p, at, rel)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("p=%v: Reliability did not return in 3 seconds", tc.p)
		}
	}
}
