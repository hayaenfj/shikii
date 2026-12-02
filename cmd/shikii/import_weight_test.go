package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// import reads the weight column by the same rule as every other way a truth comes in (store.LabelFor, fileRowWeight): only a number in
// (0, 1] is a weight. NaN slipped past `w <= 0 || w > 1` (both comparisons are false for NaN), so it reached json.Marshal and the
// person got "json: unsupported value: NaN" with no row number and no word about the weight.
func TestImportRefusesAWeightOutsideZeroToOneNamingTheRow(t *testing.T) {
	dir := t.TempDir()
	specPath := writeSpec(t, dir, "false")
	for _, w := range []string{"NaN", "nan", "-NaN", "0", "-0.5", "1.5", "Inf", "-Inf", "abc"} {
		csvPath := filepath.Join(dir, "past.csv")
		out := filepath.Join(dir, "truths.json")
		os.Remove(out)
		src := "message,truth,weight\nfix a,change_request,1\nfix b,change_request," + w + "\n"
		if err := os.WriteFile(csvPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		err := cmdImport([]string{csvPath, "--spec", specPath, "--out", out})
		if err == nil || !strings.Contains(err.Error(), "row 2: weight must be in (0, 1]") || !strings.Contains(err.Error(), w) {
			t.Errorf("weight %q: the refusal must name row 2 and the rule, got %v", w, err)
		}
		if _, statErr := os.Stat(out); statErr == nil {
			t.Errorf("weight %q: a refused import must not leave an output file", w)
		}
	}
}
