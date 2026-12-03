package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A key that is an alias is the key its anchor sits on: `*calibration : keep` here is the key "needs-plan" (the value the anchor is on),
// not the generated calibration block. The person's key is wording, so the copy is theirs and is kept.
func TestPersonKeyWrittenAsAnAliasNamedCalibrationKeepsTheCopy(t *testing.T) {
	legacy, current := refreshFixtureTexts(t)
	if !strings.Contains(string(legacy), "\nid: needs-plan\n") {
		t.Fatal("the fixture no longer has the line this test puts the anchor on")
	}
	copied := strings.Replace(string(legacy), "\nid: needs-plan\n", "\nid: &calibration needs-plan\n", 1) + "\n*calibration : keep\n"
	path := filepath.Join(t.TempDir(), "needs-plan.yaml")
	if err := os.WriteFile(path, []byte(copied), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := refreshNeedsPlanCopy(path, current)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if changed || !strings.Contains(string(after), "*calibration : keep") {
		t.Fatalf("a copy with the person's key must be kept: changed=%v\n%s", changed, after)
	}
}
