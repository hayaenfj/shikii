package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

const noulCalibrationSpec = "id: intent\nversion: 1\ntype: noul\nquestion: Is it a request?\nstate:\n  template: \"{{ message }}\"\n  required: [message]\npolicy:\n  send_to: [local]\n  pii: false\nthresholds:\n  act: 0.75\n  ask: 0.55\neval:\n  min_n: 2\n"

// With fewer truths than folds the cross-validation cannot run, and its stand-in values (precision 0, Brier 1) were printed as if they were
// measured: "platt 5-fold CV: precision@act=0.000 brier=1.0000", and the choice line compared "CV 1.0000" with the raw Brier.
func TestCalibrateSaysWhenTheCrossValidationCouldNotBeMeasured(t *testing.T) {
	path := filepath.Join(t.TempDir(), "intent.yaml")
	if err := os.WriteFile(path, []byte(noulCalibrationSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	sp, err := spec.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	label := func(p float64, truth string) store.Label {
		return store.Label{Raw: map[string]float64{"yes": p, "no": 1 - p}, Truth: truth, Weight: 1}
	}
	var out bytes.Buffer
	if _, _, err := calibrateNoul(sp, []store.Label{label(0.9, "yes"), label(0.8, "yes"), label(0.3, "no"), label(0.1, "no")}, 10, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "platt 5-fold CV:") {
		t.Skipf("the fit stops before the cross-validation with these truths:\n%s", got)
	}
	if strings.Contains(got, "brier=1.0000") || strings.Contains(got, "CV 1.0000") || strings.Contains(got, "CV 0.000") {
		t.Errorf("the stand-in values of a cross-validation that did not run are shown as measured:\n%s", got)
	}
	if !strings.Contains(got, "not measured") {
		t.Errorf("the report says the cross-validation was not measured:\n%s", got)
	}
}
