package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/store"
)

// sameAnswerRows are n truths that all say "yes": no line can be drawn from them, and no AUC can be measured.
func sameAnswerRows(n int) []map[string]any {
	rows := []map[string]any{}
	for i := 0; i < n; i++ {
		rows = append(rows, map[string]any{"inputs": map[string]string{"a": fmt.Sprint(i)}, "truth": "yes", "raw": 0.8})
	}
	return rows
}

// writeHookNoulSpecAs is writeHookNoulSpec under another of the hook's ids.
func writeHookNoulSpecAs(t *testing.T, dir, id string) string {
	t.Helper()
	src, err := os.ReadFile(writeNoulSpec(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, id+".yaml")
	if err := os.WriteFile(path, bytes.Replace(src, []byte("id: same\n"), []byte("id: "+id+"\n"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// changes-in-scope is stopped when a refused calibration finds oneAnswerStopN truths with one answer only; fewer truths are not a
// stop, and a question outside the list (needs-plan) is never stopped for one answer.
func TestCalibrateStopsChangesInScopeWhenEveryTruthHasTheSameAnswer(t *testing.T) {
	dir := t.TempDir()
	path := writeHookNoulSpecAs(t, dir, "changes-in-scope")
	storeDir := filepath.Join(dir, "store")
	if _, err := calibrateRows(t, path, storeDir, sameAnswerRows(oneAnswerStopN-1)); err == nil {
		t.Fatal("no line from one answer")
	}
	if stop, ok := readStopped(storeDir, mustLoad(t, path)); ok {
		t.Fatalf("one truth short of the count is not a stop: %+v", stop)
	}
	report, err := calibrateRows(t, path, storeDir, sameAnswerRows(oneAnswerStopN))
	if err == nil {
		t.Fatalf("no line from one answer:\n%s", report)
	}
	stop, ok := readStopped(storeDir, mustLoad(t, path))
	if !ok || !stop.OneAnswer || stop.Pos != oneAnswerStopN || stop.Neg != 0 {
		t.Fatalf("the stop is kept with the count of the one answer: %+v ok=%v\n%s", stop, ok, report)
	}
	if note := stop.stopNote(); !strings.Contains(note, fmt.Sprintf("all %d truths have the same answer", oneAnswerStopN)) || strings.Contains(note, "AUC") {
		t.Fatalf("the status line gives the reason of this stop: %q", note)
	}

	other := t.TempDir()
	plan := writeHookNoulSpecAs(t, other, "needs-plan")
	if _, err := calibrateRows(t, plan, filepath.Join(other, "store"), sameAnswerRows(oneAnswerStopN)); err == nil {
		t.Fatal("no line from one answer")
	}
	if stop, ok := readStopped(filepath.Join(other, "store"), mustLoad(t, plan)); ok {
		t.Fatalf("a question outside the list is not stopped for one answer: %+v", stop)
	}
}

// A stop kept for one answer goes when the other answer has arrived, even if no line can be drawn yet; a stop kept for the AUC
// stays through such a refusal.
func TestAStopForOneAnswerGoesWhenTheOtherAnswerArrives(t *testing.T) {
	dir := t.TempDir()
	path := writeHookNoulSpecAs(t, dir, "changes-in-scope")
	storeDir := filepath.Join(dir, "store")
	if _, err := calibrateRows(t, path, storeDir, sameAnswerRows(oneAnswerStopN)); err == nil {
		t.Fatal("no line from one answer")
	}
	if _, ok := readStopped(storeDir, mustLoad(t, path)); !ok {
		t.Fatal("precondition: stopped for one answer")
	}
	// both answers, too few to say the probabilities cannot tell them apart (the interval still reaches 0.7): refused, not a stop
	if _, err := calibrateRows(t, path, storeDir, noSignalRows()[:50]); err == nil {
		t.Fatal("no line for these truths")
	}
	if stop, ok := readStopped(storeDir, mustLoad(t, path)); ok {
		t.Fatalf("the other answer arrived: the stop for one answer is gone: %+v", stop)
	}

	if _, err := calibrateRows(t, path, storeDir, noSignalRows()); err == nil {
		t.Fatal("no line for these truths")
	}
	if stop, ok := readStopped(storeDir, mustLoad(t, path)); !ok || stop.OneAnswer {
		t.Fatalf("precondition: stopped for the AUC: %+v ok=%v", stop, ok)
	}
	if _, err := calibrateRows(t, path, storeDir, noSignalRows()[:50]); err == nil {
		t.Fatal("no line for these truths")
	}
	if _, ok := readStopped(storeDir, mustLoad(t, path)); !ok {
		t.Fatal("a stop kept for the AUC stays through a refusal with fewer truths")
	}
}

// The person is told why: the Stop notice and the page name the one answer, not a failure to tell answers apart.
func TestAStopForOneAnswerIsSaidWithItsReason(t *testing.T) {
	repo := gitRepo(t)
	hookEnv(t, nil)
	initAt(t, repo)
	root := filepath.Join(repo, ".shikii")
	sp := mustLoad(t, filepath.Join(root, "decisions", "changes-in-scope.yaml"))
	st := store.Store{Dir: root}
	if err := st.AppendLabels([]store.Label{{TraceID: "y1", SpecID: sp.ID, SpecHash: sp.Hash(), Type: "noul", Model: "m1", InputsHash: "y1", Truth: "yes", Weight: 1, Source: "ui", At: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	stop, _ := json.Marshal(stoppedLine{Model: "m1", SpecHash: sp.Hash(), OneAnswer: true, Pos: 300})
	if err := writeStop(root, "changes-in-scope", stop); err != nil {
		t.Fatal(err)
	}
	if line := internalLineSummary(root); !strings.Contains(line, "all 300 truths have the same answer") || strings.Contains(line, "could not tell the answers apart") {
		t.Fatalf("the Stop notice gives the reason of this stop: %q", line)
	}
	rec := httptest.NewRecorder()
	newServer(serveOpts{storeDir: root, specsDir: filepath.Join(root, "decisions"), projectScope: repo}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/status", nil))
	var body struct {
		Specs []struct {
			ID   string           `json:"id"`
			Keys []map[string]any `json:"keys"`
		} `json:"specs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, s := range body.Specs {
		if s.ID == "changes-in-scope" {
			if len(s.Keys) != 1 || s.Keys[0]["state"] != "stopped_one_answer" {
				t.Fatalf("the page says stopped for one answer: %+v", s.Keys)
			}
			return
		}
	}
	t.Fatal("changes-in-scope is on the page")
}
