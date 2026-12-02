package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// A number flag that sizes a window, a sample or a permutation count must be refused when it cannot size anything. Before, `drift --window -1`
// and `bias --rows -1` panicked (slice bounds out of range), `drift --window 0` judged an empty window ("precision at act 0.000 < 0.75"),
// `bias --rows 0` / `--permutations 0` measured nothing and printed "flip rate 0.000" as if no bias had been found, and
// `drift --tolerance NaN` made `brier > calibrated + tolerance` false for ever, so a worsened line was reported ok.
func TestRangeFlagsOfDriftAndBiasAreRefusedWhenTheyCannotMeasureAnything(t *testing.T) {
	dir := t.TempDir()
	storeDir := filepath.Join(dir, ".shikii")
	srv := fakeSystemOne(t, "m1", map[string]float64{"change_request": 0.95, "question": 0.03, "other": 0.02})
	specPath := writeSpec(t, dir, "false")
	for i := 0; i < 3; i++ {
		out := capture(t, func() error {
			return cmdDecide([]string{specPath, "--local", srv.URL, "--store", storeDir, "-i", fmt.Sprintf("message=fix %d", i)})
		})
		tr := traceRe.FindStringSubmatch(out)[1]
		capture(t, func() error { return cmdLabel([]string{"--store", storeDir, "--source", "ui", tr, "change_request"}) })
	}
	capture(t, func() error { return cmdCalibrate([]string{specPath, "--store", storeDir, "--model", "m1", "--write"}) })

	cases := []struct {
		name string
		run  func() error
		want string
	}{
		{"drift --window -1", func() error {
			return cmdDrift([]string{specPath, "--store", storeDir, "--model", "m1", "--window", "-1"})
		}, "--window"},
		{"drift --window 0", func() error {
			return cmdDrift([]string{specPath, "--store", storeDir, "--model", "m1", "--window", "0"})
		}, "--window"},
		{"drift --tolerance NaN", func() error {
			return cmdDrift([]string{specPath, "--store", storeDir, "--model", "m1", "--tolerance", "NaN"})
		}, "--tolerance"},
		{"drift --tolerance -1", func() error {
			return cmdDrift([]string{specPath, "--store", storeDir, "--model", "m1", "--tolerance", "-1"})
		}, "--tolerance"},
		{"bias --rows -1", func() error {
			return cmdBias([]string{specPath, "--store", storeDir, "--local", srv.URL, "--rows", "-1"})
		}, "--rows"},
		{"bias --rows 0", func() error {
			return cmdBias([]string{specPath, "--store", storeDir, "--local", srv.URL, "--rows", "0"})
		}, "--rows"},
		{"bias --permutations 0", func() error {
			return cmdBias([]string{specPath, "--store", storeDir, "--local", srv.URL, "--permutations", "0"})
		}, "--permutations"},
		{"bias --permutations -2", func() error {
			return cmdBias([]string{specPath, "--store", storeDir, "--local", srv.URL, "--permutations", "-2"})
		}, "--permutations"},
	}
	for _, c := range cases {
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: panicked: %v", c.name, r)
				}
			}()
			capture(t, func() error { err = c.run(); return nil })
		}()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: must be refused naming %s, got %v", c.name, c.want, err)
		}
	}

	// The plain forms still work (a negative control: the new refusals do not catch the ordinary values)
	capture(t, func() error {
		if err := cmdDrift([]string{specPath, "--store", storeDir, "--model", "m1", "--window", "1", "--tolerance", "0"}); err != nil {
			t.Errorf("drift with --window 1 --tolerance 0 is a valid ask: %v", err)
		}
		if err := cmdBias([]string{specPath, "--store", storeDir, "--local", srv.URL, "--rows", "1", "--permutations", "1"}); err != nil {
			t.Errorf("bias with --rows 1 --permutations 1 is a valid ask: %v", err)
		}
		return nil
	})
}
