package spec

import (
	"os"
	"strings"
	"testing"
)

// mergeKeySpec builds a spec that takes its calibration in with a YAML merge key (`<<: *b`), as Load reads it.
func mergeKeySpec(t *testing.T) string {
	t.Helper()
	probe := mustLoadSpec(t, writeSpecFile(t, staleCopySpec))
	return staleCopySpec +
		"x-base: &b\n  calibration:\n    - model: model-a\n      spec_hash: " + probe.Hash() + "\n      method: platt\n      temperature: 1\n      n: 2\n      fitted_at: \"2026-11-09\"\n" +
		"<<: *b\n"
}

// A calibration line the file takes in with `<<: *b` is a line of the file (Load reads it). A save that adds the line of another model must keep
// it: it is not "removed by another process", which is what a line missing from the top level of the file would look like.
func TestSaveKeepsTheCalibrationTheFileTakesInWithAMergeKey(t *testing.T) {
	path := writeSpecFile(t, mergeKeySpec(t))
	s := mustLoadSpec(t, path)
	if s.CalibrationFor("model-a") == nil {
		t.Fatalf("the merged line must be read by Load: %+v", s.Calibration)
	}
	s.PutCalibration(line("model-b", s.Hash(), 1))
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		src, _ := os.ReadFile(path)
		t.Fatalf("the saved spec must be readable: %v\n%s", err, src)
	}
	if got.CalibrationFor("model-a") == nil || got.CalibrationFor("model-b") == nil {
		src, _ := os.ReadFile(path)
		t.Fatalf("after calibrating model-b: a=%v b=%v\n%s", got.CalibrationFor("model-a") != nil, got.CalibrationFor("model-b") != nil, src)
	}
}

// The candidates that come in the same way stay when a save adds another one (this passed before the calibration fix; it keeps the two reads alike).
func TestSaveKeepsTheCandidatesTheFileTakesInWithAMergeKey(t *testing.T) {
	src := staleCopySpec + "x-base: &b\n  variants:\n    - name: v1\n      question: Does it ask?\n<<: *b\n"
	path := writeSpecFile(t, src)
	s := mustLoadSpec(t, path)
	if len(s.Variants) != 1 {
		t.Fatalf("the merged candidate must be read by Load: %+v", s.Variants)
	}
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got := mustLoadSpec(t, path)
	if len(got.Variants) != 2 || !strings.Contains(got.Variants[0].Name+got.Variants[1].Name, "v1v2") {
		t.Fatalf("both candidates stay: %+v", got.Variants)
	}
}
