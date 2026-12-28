package main

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/store"
)

// calibrate drops an outcome's truths that a person's checks showed to be wrong; check and drift must judge the line on the same truths.
func TestCheckAndDriftLeaveOutUntrustedOutcomes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "intent.yaml")
	if err := os.WriteFile(path, []byte(noulCalibrationSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	sp := mustLoad(t, path)
	root := filepath.Join(dir, ".shikii")
	st := store.Store{Dir: root}
	at := time.Now().Add(-time.Hour)
	n := 0
	add := func(p float64, truths ...[2]string) {
		n++
		for i, x := range truths {
			if err := st.AppendLabel(store.Label{TraceID: fmt.Sprintf("%016x", n), SpecID: sp.ID, SpecHash: sp.Hash(), Type: "noul", Model: "m",
				InputsHash: fmt.Sprintf("h%d", n), Raw: map[string]float64{"yes": p, "no": 1 - p}, Truth: x[0], Source: x[1], Weight: 1, At: at.Add(time.Duration(i) * time.Minute)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 0; i < 20; i++ {
		add(0.9, [2]string{"yes", "ui"})
		add(0.1, [2]string{"no", "ui"})
		add(0.95, [2]string{"no", "outcome"}) // the outcome's rule is wrong
	}
	for i := 0; i < 10; i++ {
		add(0.95, [2]string{"no", "outcome"}, [2]string{"yes", "audit"}) // the person checked it: wrong every time
	}
	out := capture(t, func() error {
		return cmdCalibrate([]string{path, "--store", root, "--model", "m", "--write"})
	})
	if !strings.Contains(out, "wrote calibration") {
		t.Fatalf("precondition: calibrate writes the line:\n%s", out)
	}
	for _, v := range checkSpec(mustLoad(t, path), st) {
		t.Errorf("check fails the line calibrate has just written: %s", v)
	}
	if err := cmdDrift([]string{path, "--store", root, "--model", "m", "--window", "100"}); err != nil {
		t.Errorf("drift warns on the line calibrate has just written: %v", err)
	}
}

// keepTruths keeps the 12 truths of bankRows in the store with their text, answered by a person under the current wording.
func keepTruths(t *testing.T, specPath, root string) {
	t.Helper()
	sp := mustLoad(t, specPath)
	st := store.Store{Dir: root}
	for i, x := range []string{"a", "b", "c", "d", "e", "f"} {
		for j, kv := range [][2]string{{"fix ", "change_request"}, {"why ", "question"}} {
			in := map[string]string{"message": kv[0] + x}
			if err := st.AppendLabel(store.Label{TraceID: fmt.Sprintf("%016x", i*2+j+1), SpecID: sp.ID, SpecHash: sp.Hash(), Type: "choice", Model: "m", Inputs: in, InputsHash: store.HashInputs(in),
				Raw: map[string]float64{"change_request": 0.9, "question": 0.1, "other": 0}, Truth: kv[1], Source: "ui", Weight: 1, At: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func nameLabeledFile(t *testing.T, specPath, file string) {
	t.Helper()
	b, _ := os.ReadFile(specPath)
	if err := os.WriteFile(specPath, []byte(strings.Replace(string(b), "eval:\n  min_n: 2\n", "eval:\n  min_n: 2\n  labeled: "+file+"\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tune and calibrate go on without a missing eval.labeled; the adoption of the winner must too (terminal and page).
func TestAdoptWithoutTheSpecsLabeledFile(t *testing.T) {
	for _, way := range []string{"terminal", "page"} {
		t.Run(way, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			root := filepath.Join(dir, ".shikii")
			srv := wordingSensitiveModel(t)
			path := specWithVariants(t, dir)
			nameLabeledFile(t, path, "testdata/not-here.json")
			keepTruths(t, path, root)
			if way == "terminal" {
				if err := cmdTune([]string{path, "--local", srv.URL, "--store", root, "--model", "m", "--write"}); err != nil {
					t.Fatalf("tune --write: %v", err)
				}
			} else {
				s := httptest.NewServer(newServer(serveOpts{specsDir: filepath.Dir(path), storeDir: root, ef: endpointFlags{model: "m", local: srv.URL}}))
				defer s.Close()
				code, res := postJSON(t, s.URL+"/v1/tune/sync", map[string]any{"spec": "intent"})
				if code != 200 || res["adoptable"] != true {
					t.Fatalf("precondition: strict wins: %d %v", code, res)
				}
				if code, out := postJSON(t, s.URL+"/v1/tune/adopt", map[string]any{"spec": "intent", "run": res["run"], "meaning_same": true}); code != 200 {
					t.Fatalf("adopt: %d %v", code, out["error"])
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "decisions", "intent-v2.yaml")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// --labeled none says "do not use the file": the calibration of the adopted wording must not read it either.
func TestLabeledNoneHoldsForTheAdoption(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	root := filepath.Join(dir, ".shikii")
	srv := wordingSensitiveModel(t)
	path := specWithVariants(t, dir)
	if err := os.WriteFile("rows.json", []byte(`[{"inputs":{"message":"fix from the file"},"truth":"change_request"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	nameLabeledFile(t, path, "rows.json")
	keepTruths(t, path, root)
	out := capture(t, func() error {
		return cmdTune([]string{path, "--local", srv.URL, "--store", root, "--model", "m", "--labeled", "none", "--write"})
	})
	if !strings.Contains(out, "(file=0 ") {
		t.Fatalf("the adopted wording was calibrated on the file --labeled none left out:\n%s", out)
	}
}

// a table of past cases often has columns the question does not use (an id, a date). The same row is one truth, and it is asked once.
func TestARowWithAnUnusedColumnIsOneTruth(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	root := filepath.Join(dir, ".shikii")
	srv := wordingSensitiveModel(t)
	path := specWithVariants(t, dir)
	csv := "id,message,truth\n"
	for i, x := range []string{"a", "b", "c", "d", "e", "f"} {
		csv += fmt.Sprintf("%d,fix %s,change_request\n%d,why %s,question\n", i, x, i+100, x)
	}
	if err := os.WriteFile("past.csv", []byte(csv), 0o644); err != nil {
		t.Fatal(err)
	}
	capture(t, func() error { return cmdImport([]string{"past.csv", "--spec", path}) })
	capture(t, func() error {
		return cmdCalibrate([]string{path, "--labeled", "past.json", "--local", srv.URL, "--model", "m", "--store", root})
	})
	out := capture(t, func() error {
		return cmdTune([]string{path, "--labeled", "past.json", "--local", srv.URL, "--model", "m", "--store", root})
	})
	if !strings.Contains(out, "tune intent: 12 truths") {
		t.Errorf("12 rows are 12 truths:\n%s", out)
	}
	srv.Close() // docs/guide.md: a second run on the same file does not call the model
	var second bytes.Buffer
	err := runCalibrate(path, calibrateOpts{output: &second, ef: endpointFlags{model: "m", local: srv.URL}, storeDir: root, labeled: "past.json"})
	if err != nil || !strings.Contains(second.String(), "reused 12 stored labels") {
		t.Errorf("the second calibrate asks the model again: %v\n%s", err, second.String())
	}
}

// asking the AI again about an older decision copies that decision's answer; it is not a new answer, so a newer one on the same text stays the truth.
func TestRedoDoesNotMakeAnOldAnswerTheNewest(t *testing.T) {
	url, _, storeDir := newServeFixture(t, "false", map[string]float64{"change_request": 0.6, "question": 0.4, "other": 0})
	var traces []string
	for _, truth := range []string{"question", "change_request"} { // the same text twice; the person's newer answer is change_request
		_, d := postJSON(t, url+"/v1/decide", map[string]any{"spec": "intent", "inputs": map[string]string{"message": "go on"}})
		traces = append(traces, d["trace_id"].(string))
		if code, out := postJSON(t, url+"/v1/label", map[string]any{"spec": "intent", "trace_id": d["trace_id"], "truth": truth}); code != 200 {
			t.Fatalf("label: %d %v", code, out)
		}
	}
	now := func() string {
		_, all, err := (store.Store{Dir: storeDir}).Counts("intent")
		if err != nil {
			t.Fatal(err)
		}
		latest := store.LatestPerInput(all)
		if len(latest) != 1 {
			t.Fatalf("one text: %+v", latest)
		}
		return latest[0].Truth
	}
	if got := now(); got != "change_request" {
		t.Fatalf("precondition: %s", got)
	}
	if code, out := postJSON(t, url+"/v1/redo", map[string]any{"spec": "intent", "trace_id": traces[0]}); code != 200 {
		t.Fatalf("redo: %d %v", code, out)
	}
	if got := now(); got != "change_request" {
		t.Fatalf("asking the AI again turned the truth of the text back to the older answer: %s", got)
	}
}

func TestLabeledNoneHoldsForTheAdoptionOnThePage(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	root := filepath.Join(dir, ".shikii")
	srv := wordingSensitiveModel(t)
	path := specWithVariants(t, dir)
	os.WriteFile("rows.json", []byte(`[{"inputs":{"message":"fix from the file"},"truth":"change_request"}]`), 0o644)
	nameLabeledFile(t, path, "rows.json")
	keepTruths(t, path, root)
	capture(t, func() error {
		return cmdTune([]string{path, "--local", srv.URL, "--store", root, "--model", "m", "--labeled", "none"})
	})
	s := httptest.NewServer(newServer(serveOpts{specsDir: filepath.Dir(path), storeDir: root, ef: endpointFlags{model: "m", local: srv.URL}}))
	defer s.Close()
	res, err := latestTuneResult(filepath.Join(dir, "wiki"), "intent")
	if err != nil {
		res, err = latestTuneResult(filepath.Join(root, "wiki"), "intent")
	}
	if err != nil {
		t.Fatal(err)
	}
	code, out := postJSON(t, s.URL+"/v1/tune/adopt", map[string]any{"spec": "intent", "run": res.Run, "meaning_same": true})
	v2 := mustLoad(t, filepath.Join(dir, "decisions", "intent-v2.yaml"))
	t.Logf("adopt %d %v", code, out["error"])
	if v2.Calibration[0].FittedOn != "" {
		t.Errorf("adopted on the page after tune --labeled none: calibrated on %q, n=%d (12 truths were scored)", v2.Calibration[0].FittedOn, v2.Calibration[0].N)
	}
}
