package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// measureBias skips a row that lacks a required input. When every row does, nothing is asked, every count is 0, no threshold is crossed and
// `shikii bias` printed "ok" and exited 0: "no order sensitivity found" with nothing measured (the same as the --rows 0 and --permutations 0
// that are refused). It must say that no row could be asked.
func TestBiasRefusesWhenNoRowCouldBeAsked(t *testing.T) {
	dir := t.TempDir()
	srv := fakeSystemOne(t, "m1", map[string]float64{"change_request": 0.95, "question": 0.03, "other": 0.02})
	specPath := writeSpec(t, dir, "false") // the required input is "message"
	rows := func(name, json string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(json), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	run := func(labeled string) (string, error) {
		var buf bytes.Buffer
		old := stdout
		stdout = &buf
		defer func() { stdout = old }()
		err := cmdBias([]string{specPath, "--store", filepath.Join(dir, ".shikii"), "--local", srv.URL, "--labeled", labeled})
		return buf.String(), err
	}

	lacking := rows("lacking.json", `[{"inputs":{"other":"x"},"truth":"question"},{"inputs":{"other":"y"},"truth":"other"}]`)
	out, err := run(lacking)
	if err == nil || !strings.Contains(err.Error(), "no row") {
		t.Errorf("every row lacks the required input: want an error saying no row could be asked, got err=%v\n%s", err, out)
	}
	if strings.Contains(out, "\nok\n") {
		t.Errorf("nothing was measured but bias said ok:\n%s", out)
	}

	// a negative control: with the required input present, the same command measures and says ok
	good := rows("good.json", `[{"inputs":{"message":"fix it"},"truth":"change_request"}]`)
	out, err = run(good)
	if err != nil || !strings.Contains(out, "\nok\n") {
		t.Errorf("rows with the required input are measured: err=%v\n%s", err, out)
	}
}
