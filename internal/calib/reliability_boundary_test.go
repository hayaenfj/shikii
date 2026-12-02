package calib

import "testing"

// A probability that sits exactly on a bin edge belongs to the bin whose range [Lo, Hi) starts there. The bin was chosen by int(p*bins), and
// the product of floats lands a hair under the edge for some values (0.29*100 = 28.999999999999996), so 29/100 went into the bin that says
// it ends at 0.29.
func TestReliabilityPutsAnExactBoundaryInTheBinThatStartsThere(t *testing.T) {
	for _, bins := range []int{5, 10, 20, 100} {
		for k := 0; k < bins; k++ {
			p := float64(k) / float64(bins)
			for _, bin := range Reliability([]float64{p}, []bool{true}, nil, bins) {
				if bin.N == 0 {
					continue
				}
				if !(bin.Lo <= p && p < bin.Hi) {
					t.Errorf("bins=%d: p=%v (k=%d) was counted in [%v,%v)", bins, p, k, bin.Lo, bin.Hi)
				}
			}
		}
	}
	// a negative control: 1 and a value above 1 stay in the last bin, 0 and a value below 0 in the first
	for _, p := range []float64{1, 1.5} {
		if rel := Reliability([]float64{p}, []bool{true}, nil, 10); rel[9].N != 1 {
			t.Errorf("p=%v belongs to the last bin, got %+v", p, rel)
		}
	}
	for _, p := range []float64{0, -0.5} {
		if rel := Reliability([]float64{p}, []bool{true}, nil, 10); rel[0].N != 1 {
			t.Errorf("p=%v belongs to the first bin, got %+v", p, rel)
		}
	}
}
