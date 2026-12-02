package main

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// check printed "ok  <id> hash=..." after the FAIL lines of the same spec, so a CI log said both. A spec with a violation gets no ok line.
func TestCheckSaysOKOnlyForASpecWithoutViolations(t *testing.T) {
	dir := t.TempDir()
	storeDir := filepath.Join(dir, ".shikii")
	specPath := writeSpec(t, dir, "false")
	sp := mustLoad(t, specPath)
	sp.Calibration = []spec.Calibration{{Model: "m", SpecHash: "deadbeefdeadbeef", Method: "identity", N: 5, FittedAt: "2026-12-01"}}
	if err := sp.Save(); err != nil {
		t.Fatal(err)
	}
	out, err := captureErr(func() error { return cmdCheck([]string{"--store", storeDir, specPath}) })
	if err == nil || !strings.Contains(out, "FAIL intent") {
		t.Fatalf("a stale spec_hash must fail: %v\n%s", err, out)
	}
	if strings.Contains(out, "ok   intent") {
		t.Errorf("a spec with a violation must not be said to be ok:\n%s", out)
	}
	// and a clean spec still gets its line
	clean := writeSpec(t, t.TempDir(), "false")
	out, err = captureErr(func() error { return cmdCheck([]string{"--store", storeDir, clean}) })
	if err != nil || !strings.Contains(out, "ok   intent") {
		t.Errorf("a spec without a violation is ok: %v\n%s", err, out)
	}
}

// A hand-written platt block with temperature .nan passed `Temperature <= 0` and was found only by chance, as another violation.
func TestCheckRefusesAPlattBlockWithANaNTemperature(t *testing.T) {
	dir := t.TempDir()
	st := mustLoad(t, writeNamedNoulSpec(t, dir, "noulspec"))
	st.Calibration = []spec.Calibration{{Model: "m", SpecHash: st.Hash(), Method: "platt", Temperature: math.NaN(), N: 5, FittedAt: "2026-12-01"}}
	found := false
	for _, v := range checkSpec(st, store.Store{Dir: filepath.Join(dir, ".shikii")}) {
		if strings.Contains(v, "temperature > 0") {
			found = true
		}
	}
	if !found {
		t.Errorf("a NaN temperature must be named as such")
	}
}

// The constants of a hand-written block must be finite, not only the temperature positive: a bias of .nan or a temperature of +Inf passed
// the check, and the block then made every answer NaN or 0.5 with the mark "calibrated".
func TestCheckRefusesACalibrationBlockWhoseConstantsAreNotFinite(t *testing.T) {
	for name, c := range map[string]spec.Calibration{
		"platt bias NaN":         {Method: "platt", Bias: math.NaN(), Temperature: 1},
		"platt temperature +Inf": {Method: "platt", Temperature: math.Inf(1)},
	} {
		dir := t.TempDir()
		st := mustLoad(t, writeNamedNoulSpec(t, dir, "noulspec"))
		c.Model, c.SpecHash, c.N, c.FittedAt = "m", st.Hash(), 5, "2026-12-01"
		st.Calibration = []spec.Calibration{c}
		found := false
		for _, v := range checkSpec(st, store.Store{Dir: filepath.Join(dir, ".shikii")}) {
			if strings.Contains(v, "finite") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: the constants must be refused as not finite", name)
		}
	}
}

// The vector block is held to the same constants as the platt block: a NaN in biases made every answer NaN, marked "calibrated".
func TestCheckRefusesAVectorBlockWhoseBiasesAreNotFinite(t *testing.T) {
	dir := t.TempDir()
	sp := mustLoad(t, writeSpec(t, dir, "false"))
	sp.Calibration = []spec.Calibration{{Model: "m", SpecHash: sp.Hash(), Method: "vector", Temperature: 1, Biases: map[string]float64{"question": math.NaN()}, N: 5, FittedAt: "2026-12-01"}}
	found := false
	for _, v := range checkSpec(sp, store.Store{Dir: filepath.Join(dir, ".shikii")}) {
		if strings.Contains(v, "finite") {
			found = true
		}
	}
	if !found {
		t.Errorf("a NaN bias of a vector block must be refused as not finite")
	}
}

// drift stops on a calibration whose constants cannot be applied, naming them (it checked the temperature only).
func TestDriftRefusesACalibrationWhoseBiasIsNotAFiniteNumber(t *testing.T) {
	dir := t.TempDir()
	storeDir := filepath.Join(dir, ".shikii")
	specPath := writeSpec(t, dir, "false")
	sp := mustLoad(t, specPath)
	sp.Calibration = []spec.Calibration{{Model: "m", SpecHash: sp.Hash(), Method: "vector", Temperature: 1, Biases: map[string]float64{"question": math.NaN()}, N: 5, FittedAt: "2026-12-01"}}
	if err := sp.Save(); err != nil {
		t.Fatal(err)
	}
	_, err := captureErr(func() error { return cmdDrift([]string{specPath, "--store", storeDir, "--model", "m"}) })
	if err == nil || !strings.Contains(err.Error(), "constants that cannot be applied") {
		t.Fatalf("drift must refuse a vector block with a NaN bias, got %v", err)
	}
}
