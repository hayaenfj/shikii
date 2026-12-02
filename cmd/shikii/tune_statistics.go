package main

import (
	"math"
)

// signTestP is the one-sided sign test: among the n = wins+losses rows that disagree, the chance that wins or more fall on the candidate's side (1/2 each if equally good).
// The terms are summed in the log domain: C(n, x) alone overflows float64 from n = 1030 on, and 2^n from n = 1024, and a NaN p-value
// is "not >= alpha", which tune takes for evidence enough to adopt.
func signTestP(wins, losses int) float64 {
	n := wins + losses
	if n == 0 || wins <= 0 {
		return 1
	}
	logFactorial := func(k int) float64 {
		v, _ := math.Lgamma(float64(k) + 1)
		return v
	}
	logHalf := float64(n) * math.Ln2
	p := 0.0
	for x := wins; x <= n; x++ {
		p += math.Exp(logFactorial(n) - logFactorial(x) - logFactorial(n-x) - logHalf)
	}
	return math.Min(p, 1)
}
