package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// A labeled file whose row holds the same key twice ("truth" written once for each answer, a copy that was edited by adding a line instead
// of changing one) was read by calibrate and check with the later value, and the earlier one was dropped without a word, the same as the
// JSON the commands read on standard input did before it was refused. The file is the person's own, so both commands now refuse it and
// name the key and the row's place.
func TestCalibrateAndCheckRefuseALabeledFileWithTheSameKeyTwice(t *testing.T) {
	dir := t.TempDir()
	sp, err := spec.Load(writeSpec(t, dir, "false"))
	if err != nil {
		t.Fatal(err)
	}
	st := store.Store{Dir: filepath.Join(dir, "store")}
	path := filepath.Join(dir, "rows.json")
	twice := `[{"inputs":{"message":"fix the typo"},"truth":"question","truth":"change_request","raw":{"change_request":0.8,"question":0.1,"other":0.1}}]`
	once := `[{"inputs":{"message":"fix the typo"},"truth":"change_request","raw":{"change_request":0.8,"question":0.1,"other":0.1}}]`
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(twice)
	if labels, _, err := labelsFromFile(sp, path, endpointFlags{}, st); err == nil || !strings.Contains(err.Error(), `"truth" twice`) || !strings.Contains(err.Error(), path) {
		t.Errorf("calibrate must refuse the same key twice, naming the key and the file, got %v %+v", err, labels)
	}
	sp.Eval.Labeled = path
	if labels, err := collectLabels(sp, st, "m", path); err == nil || !strings.Contains(err.Error(), `"truth" twice`) || !strings.Contains(err.Error(), path) {
		t.Errorf("check must refuse the same key twice, naming the key and the file, got %v %+v", err, labels)
	}
	write(once) // the same row with each key once is still read
	if labels, _, err := labelsFromFile(sp, path, endpointFlags{}, st); err != nil || len(labels) != 1 {
		t.Errorf("calibrate: a row with each key once is read: %v %+v", err, labels)
	}
	if labels, err := collectLabels(sp, st, "m", path); err != nil || len(labels) != 1 {
		t.Errorf("check: a row with each key once is read: %v %+v", err, labels)
	}
}
