package main

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"

	"github.com/hayaenfj/shikii/internal/probability"

	"github.com/hayaenfj/shikii/internal/calib"
	"github.com/hayaenfj/shikii/internal/spec"
)

func printConfusion(confusion map[string]map[string]float64, reports ...io.Writer) {
	stdout := reportWriter(reports...)
	fmt.Fprintln(stdout, "confusion (truth → predicted):")
	truths := make([]string, 0, len(confusion))
	for t := range confusion {
		truths = append(truths, t)
	}
	sort.Strings(truths)
	for _, t := range truths {
		fmt.Fprintf(stdout, "  %s: %s\n", t, fmtDist(confusion[t]))
	}
}

// printThresholdReport prints precision / recall at the act / ask thresholds and returns precision at act.
func printThresholdReport(t spec.Thresholds, probs []float64, truths []bool, weights []float64, reports ...io.Writer) float64 {
	stdout := reportWriter(reports...)
	report := func(name string, th float64) float64 {
		var tp, fp, fn float64
		for i, p := range probs {
			w := weights[i]
			switch {
			case p >= th && truths[i]:
				tp += w
			case p >= th && !truths[i]:
				fp += w
			case p < th && truths[i]:
				fn += w
			}
		}
		prec, rec := 0.0, 0.0
		if tp+fp > 0 {
			prec = tp / (tp + fp)
		}
		if tp+fn > 0 {
			rec = tp / (tp + fn)
		}
		fmt.Fprintf(stdout, "at %s>=%.2f: precision=%.3f recall=%.3f (tp=%s fp=%s fn=%s)\n", name, th, prec, rec, weightedCountText(tp), weightedCountText(fp), weightedCountText(fn))
		return prec
	}
	precAct := report("act", t.Act)
	report("ask", t.Ask)
	return precAct
}

func printReliability(name string, probs []float64, truths []bool, weights []float64, bins int, reports ...io.Writer) {
	stdout := reportWriter(reports...)
	fmt.Fprintf(stdout, "reliability (%s):\n", name)
	rel := calib.Reliability(probs, truths, weights, bins)
	digits := rangeDigits(len(rel))
	for _, b := range rel {
		if b.N > 0 {
			fmt.Fprintf(stdout, "  [%.*f,%.*f) n=%4s conf=%.3f acc=%.3f\n", digits, b.Lo, digits, b.Hi, weightedCountText(b.N), b.Confidence, b.Accuracy)
		}
	}
}

// rangeDigits is the fewest decimals (1 to 6) with which the edges i/bins are all different when printed: 1 for 10 bins, 2 for 20 (with 1,
// "[0.05,0.10)" and "[0.10,0.15)" both read "[0.1,0.1)").
func rangeDigits(bins int) int {
	for d := 1; d < 6; d++ {
		distinct := true
		for i := 1; i <= bins && distinct; i++ {
			distinct = fmt.Sprintf("%.*f", d, float64(i-1)/float64(bins)) != fmt.Sprintf("%.*f", d, float64(i)/float64(bins))
		}
		if distinct {
			return d
		}
	}
	return 6
}

// weightedCountText is a weighted count as it is: whole when it is whole (every label counts 1), with the decimals when it is not (an outcome
// label counts 0.5; "%.0f" turned 0.25 into 0 and a table said tp=0 for a precision of 0.667).
func weightedCountText(n float64) string {
	if math.Abs(n-math.Round(n)) < 1e-9 {
		return fmt.Sprintf("%.0f", n)
	}
	return strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64) // 2 decimals at most: a sum of weights carries float noise (0.1+0.2)
}

func argmax(m map[string]float64) (string, float64) { return probability.Argmax(m) }
