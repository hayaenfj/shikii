package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// A row of a labeled file whose truth is not an option of the spec (a typo: "chnage_request") was counted by calibrate as a wrong answer
// ("top-1 accuracy 0.917", a confusion row named after the typo, no word of warning) and by check as a label that fits nothing, while
// import refuses it and tune / bias count it as skipped. calibrate and check now refuse it, naming the row.
func TestCalibrateAndCheckRefuseALabeledRowWhoseTruthIsNotAnOption(t *testing.T) {
	dir := t.TempDir()
	sp, err := spec.Load(writeSpec(t, dir, "false"))
	if err != nil {
		t.Fatal(err)
	}
	st := store.Store{Dir: filepath.Join(dir, "store")}
	rows := func(truth string) string {
		path := filepath.Join(dir, "rows.json")
		row := `[{"inputs":{"message":"fix the typo"},"truth":` + truth + `,"raw":{"change_request":0.8,"question":0.1,"other":0.1}}]`
		if err := os.WriteFile(path, []byte(row), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, bad := range []string{`"chnage_request"`, `""`, `"!zzz"`} {
		if labels, _, err := labelsFromFile(sp, rows(bad), endpointFlags{}, st); err == nil || !strings.Contains(err.Error(), "row 0: truth") || !strings.Contains(err.Error(), "not an option") {
			t.Errorf("calibrate: truth %s must be refused naming the row, got %v %+v", bad, err, labels)
		}
		sp.Eval.Labeled = rows(bad)
		if labels, err := collectLabels(sp, st, "m", sp.Eval.Labeled); err == nil || !strings.Contains(err.Error(), "row 0: truth") || !strings.Contains(err.Error(), "not an option") {
			t.Errorf("check: truth %s must be refused naming the row, got %v %+v", bad, err, labels)
		}
	}
	for _, good := range []string{`"change_request"`, `"question"`, `"!other"`} { // a partial truth ("it was not this") is an answer
		if labels, _, err := labelsFromFile(sp, rows(good), endpointFlags{}, st); err != nil || len(labels) != 1 {
			t.Errorf("calibrate: truth %s is an answer: %v %+v", good, err, labels)
		}
		sp.Eval.Labeled = rows(good)
		if labels, err := collectLabels(sp, st, "m", sp.Eval.Labeled); err != nil || len(labels) != 1 {
			t.Errorf("check: truth %s is an answer: %v %+v", good, err, labels)
		}
	}
}

// A truth with spaces around it ("  question ") was known as an answer (truthKnown trims) but returned with its spaces, so the row was
// counted as a wrong answer: the same silent miscount this check exists to stop. The row reads as the answer it names.
func TestFileRowTruthReadsAnAnswerWithSpacesAroundItWithoutThem(t *testing.T) {
	sp, err := spec.Load(writeSpec(t, t.TempDir(), "false"))
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{`" question "`, `"question\n"`} {
		got, err := fileRowTruth(sp, 0, json.RawMessage(in))
		if err != nil || got != "question" {
			t.Errorf("truth %s: want %q, got %q %v", in, "question", got, err)
		}
	}
}
