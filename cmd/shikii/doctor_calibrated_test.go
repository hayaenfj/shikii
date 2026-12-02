package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

// doctor asked CalibrationFor("") whether a question has a line. A line always names the model that was calibrated, so "" matched none and
// the word "calibrated" was never printed, whatever the store held. It now asks whether there is a line for the question's current wording.
func TestDoctorSaysCalibratedForAQuestionWithALineOfItsCurrentWording(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	live := writeSpecAs(t, dir, "live", "live.yaml")
	stale := writeSpecAs(t, dir, "stale", "stale.yaml")
	for _, c := range []struct {
		path string
		hash func(sp *spec.Spec) string
	}{
		{live, func(sp *spec.Spec) string { return sp.Hash() }},
		{stale, func(sp *spec.Spec) string { return "0000000000000000" }}, // the hash of a wording that has been edited since
	} {
		sp, err := spec.Load(c.path)
		if err != nil {
			t.Fatal(err)
		}
		sp.PutCalibration(spec.Calibration{Model: "m", SpecHash: c.hash(sp), Method: "identity", N: 4, FittedAt: "2026-12-01"})
		if err := sp.Save(); err != nil {
			t.Fatal(err)
		}
	}
	out, err := captureErr(func() error {
		return cmdDoctor([]string{"--specs", dir, "--store", filepath.Join(dir, ".shikii"), "--local", "", "--hosted", ""})
	})
	if err != nil {
		t.Fatalf("shikii doctor: %v\n%s", err, out)
	}
	line := func(id string) string {
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, id+" ") && strings.Contains(l, "records") {
				return l
			}
		}
		return ""
	}
	if l := line("live"); !strings.Contains(l, "calibrated") {
		t.Errorf("a question with a line for its current wording is calibrated: %q\n%s", l, out)
	}
	if l := line("stale"); l == "" || strings.Contains(l, "calibrated") {
		t.Errorf("a line made for an older wording is not a calibration of this one: %q\n%s", l, out)
	}
}

func writeSpecAs(t *testing.T, dir, id, file string) string {
	t.Helper()
	path := filepath.Join(dir, file)
	src := "id: " + id + `
version: 1
type: choice
question: What is asked?
options:
  - id: change_request
    description: wants a change
  - id: question
    description: wants an answer
state:
  template: "{{ message }}"
  required: [message]
policy:
  send_to: [local]
  pii: false
thresholds:
  act: 0.75
  ask: 0.60
eval:
  min_n: 2
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
