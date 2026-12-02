package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

// tune adopts a wording as <id>-v2.yaml (version 2) beside <id>.yaml (version 1). The page and the hook use the version that is largest for an id;
// `shikii status` with no path read every file and let the last one in name order win, which is always the original ("a-v2.yaml" sorts
// before "a.yaml"), so a calibration made for the adopted wording was shown as "stale hash".
func TestStatusReadsTheLargestVersionOfASpecLikeThePageDoes(t *testing.T) {
	storeDir := t.TempDir()
	decisions := filepath.Join(storeDir, "decisions")
	if err := os.MkdirAll(filepath.Join(storeDir, "labels"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(decisions, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(id string, version int, file string, calibrate bool) {
		src := fmt.Sprintf(`id: %s
version: %d
type: choice
question: Question number %d?
options:
  - id: yes_option
    description: one
  - id: no_option
    description: two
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
`, id, version, version)
		path := filepath.Join(decisions, file)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if !calibrate {
			return
		}
		sp, err := spec.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		sp.PutCalibration(spec.Calibration{Model: "m", SpecHash: sp.Hash(), Method: "identity", N: 4, FittedAt: "2026-12-01"})
		if err := sp.Save(); err != nil {
			t.Fatal(err)
		}
		var lines strings.Builder
		for i := 0; i < 4; i++ {
			fmt.Fprintf(&lines, `{"trace_id":"t%s%d","spec_id":"%s","spec_hash":"%s","type":"choice","model":"m","inputs_hash":"i%d","raw":{"yes_option":0.9,"no_option":0.1},"truth":"yes_option","weight":1,"source":"manual","at":"2026-11-30T00:00:00Z"}`+"\n", id, i, id, sp.Hash(), i)
		}
		if err := os.WriteFile(filepath.Join(storeDir, "labels", id+".jsonl"), []byte(lines.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// a: the larger version is in the file that sorts first; b: it is in the file that sorts last
	write("a", 1, "a.yaml", false)
	write("a", 2, "a-v2.yaml", true)
	write("b", 2, "b.yaml", true)
	write("b", 1, "b-v1.yaml", false)

	out, err := captureErr(func() error { return cmdStatus([]string{"--store", storeDir}) })
	if err != nil {
		t.Fatalf("shikii status: %v\n%s", err, out)
	}
	if strings.Contains(out, "stale hash") {
		t.Errorf("status read a smaller version of a spec (the calibration of the adopted wording is shown as stale):\n%s", out)
	}
	if got := strings.Count(out, "calibrated: identity"); got != 2 {
		t.Errorf("both ids have a line for their largest version, want 2 \"calibrated: identity\", got %d:\n%s", got, out)
	}
}
