package main

import (
	"math"
	"testing"
)

// The sign test must stay a probability for any number of disagreeing rows. binom() multiplied before it divided, so past about 1020
// rows it overflowed float64: +Inf (safe) or NaN, and a NaN p-value is "not >= alpha", so tune adopted a candidate with no evidence.
func TestSignTestPStaysAProbability(t *testing.T) {
	for _, c := range []struct{ wins, losses int }{{512, 512}, {520, 504}, {1030, 1030}, {700, 400}, {511, 511}, {1500, 1500}, {0, 3000}, {3000, 0}} {
		p := signTestP(c.wins, c.losses)
		if math.IsNaN(p) || p < 0 || p > 1 {
			t.Errorf("signTestP(%d, %d) = %v, want a number in [0, 1]", c.wins, c.losses, p)
		}
	}
	if p := signTestP(512, 512); p < 0.5 || p > 0.6 {
		t.Errorf("signTestP(512, 512) = %v, want about 0.53", p)
	}
	if p := signTestP(520, 504); p < 0.2 || p > 0.4 {
		t.Errorf("signTestP(520, 504) = %v, want about 0.3", p)
	}
	if p := signTestP(700, 400); p >= 1e-10 {
		t.Errorf("signTestP(700, 400) = %v, want below 1e-10", p)
	}
	if p := signTestP(0, 3000); p != 1 {
		t.Errorf("signTestP(0, 3000) = %v, want 1 (every outcome is at least 0 wins)", p)
	}
}

// the small cases are the exact binomial tail: (C(10,8)+C(10,9)+C(10,10)) / 2^10 = 56/1024
func TestSignTestPSmallCasesAreExact(t *testing.T) {
	for _, c := range []struct {
		wins, losses int
		want         float64
	}{{8, 2, 56.0 / 1024}, {10, 10, 0.5880985260009766}, {0, 0, 1}, {1, 0, 0.5}, {5, 0, 1.0 / 32}} {
		if got := signTestP(c.wins, c.losses); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("signTestP(%d, %d) = %v, want %v", c.wins, c.losses, got, c.want)
		}
	}
}
