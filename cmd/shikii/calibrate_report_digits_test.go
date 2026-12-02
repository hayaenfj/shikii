package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

// calibrate --bins 20 printed the ranges with one decimal, so two bins were both "[0.1,0.1)" and the bin [0.05,0.10) read as empty; and a
// weighted count (an outcome label counts 0.5) was rounded to a whole number, so the threshold report said tp=0 fp=0 with a precision of 0.667.
func TestReliabilityTableShowsDistinctRangesAndWeightedCounts(t *testing.T) {
	var out bytes.Buffer
	printReliability("x", []float64{0.02, 0.07, 0.12, 0.17}, []bool{false, false, true, false}, []float64{1, 0.25, 1, 1}, 20, &out)
	got := out.String()
	for _, want := range []string{"[0.00,0.05)", "[0.05,0.10)", "[0.10,0.15)", "[0.15,0.20)", "n=0.25"} {
		if !strings.Contains(got, want) {
			t.Errorf("the table lacks %q:\n%s", want, got)
		}
	}
	// the ordinary form is unchanged: 10 bins, whole counts
	out.Reset()
	printReliability("x", []float64{0.02, 0.95}, []bool{false, true}, nil, 10, &out)
	for _, want := range []string{"[0.0,0.1) n=   1", "[0.9,1.0) n=   1"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the 10-bin table changed; lacks %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	printThresholdReport(spec.Thresholds{Act: 0.9, Ask: 0.5}, []float64{0.95, 0.92, 0.3}, []bool{true, true, true}, []float64{0.5, 0.25, 0.25}, &out)
	if !strings.Contains(out.String(), "tp=0.75") || !strings.Contains(out.String(), "fn=0.25") {
		t.Errorf("a weighted count is shown as it is:\n%s", out.String())
	}
}
