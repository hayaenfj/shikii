package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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

	// "no" alone is one answer too, and the status line counts it
	only := t.TempDir()
	noPath := writeHookNoulSpecAs(t, only, "changes-in-scope")
	rows := sameAnswerRows(oneAnswerStopN)
	for _, r := range rows {
		r["truth"] = "no"
	}
	if _, err := calibrateRows(t, noPath, filepath.Join(only, "store"), rows); err == nil {
		t.Fatal("no line from one answer")
	}
	if stop, ok := readStopped(filepath.Join(only, "store"), mustLoad(t, noPath)); !ok || !strings.Contains(stop.stopNote(), fmt.Sprintf("all %d truths have the same answer", oneAnswerStopN)) {
		t.Fatalf("truths that all say no are counted in the status line: %+v ok=%v", stop, ok)
	}

	// every other question the hooks ask is left alone: the list is the only way in
	for _, id := range slices.Concat(hookSpecs, deliverySpecs) {
		if id == "changes-in-scope" {
			continue
		}
		other := t.TempDir()
		q := writeHookNoulSpecAs(t, other, id)
		if _, err := calibrateRows(t, q, filepath.Join(other, "store"), sameAnswerRows(oneAnswerStopN)); err == nil {
			t.Fatal("no line from one answer")
		}
		if stop, ok := readStopped(filepath.Join(other, "store"), mustLoad(t, q)); ok {
			t.Fatalf("%s is not stopped for one answer: %+v", id, stop)
		}
	}
}

// The count that stops the question is the truths a person or a result gave: truths a machine agreed on do not fill it, and the
// status line says the same count.
func TestTheCountForAStopOfOneAnswerLeavesMachineTruthsOut(t *testing.T) {
	dir := t.TempDir()
	path := writeHookNoulSpecAs(t, dir, "changes-in-scope")
	storeDir := filepath.Join(dir, "store")
	sp := mustLoad(t, path)
	st := store.Store{Dir: storeDir}
	machine := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			l := store.Label{TraceID: fmt.Sprintf("m%015d", i), SpecID: sp.ID, SpecHash: sp.Hash(), Type: "noul", Model: "m", InputsHash: fmt.Sprintf("machine-%d", i), Raw: map[string]float64{"yes": 0.8, "no": 0.2}, Truth: "yes", Weight: 1, Source: "agreed", At: time.Now()}
			if store.HumanSource(l.Source) {
				t.Fatal("precondition: an agreed truth is a machine's")
			}
			if err := st.AppendLabel(l); err != nil {
				t.Fatal(err)
			}
		}
	}
	machine(20)
	if _, err := calibrateRows(t, path, storeDir, sameAnswerRows(oneAnswerStopN-1), "m"); err == nil {
		t.Fatal("no line from one answer")
	}
	if stop, ok := readStopped(storeDir, sp); ok {
		t.Fatalf("%d truths of a person or a result and 20 of a machine are not a stop: %+v", oneAnswerStopN-1, stop)
	}
	if _, err := calibrateRows(t, path, storeDir, sameAnswerRows(oneAnswerStopN), "m"); err == nil {
		t.Fatal("no line from one answer")
	}
	stop, ok := readStopped(storeDir, sp)
	if !ok || !stop.OneAnswer || !strings.Contains(stop.stopNote(), fmt.Sprintf("all %d truths have the same answer", oneAnswerStopN)) {
		t.Fatalf("the status line says the count of a person's and results' truths: %+v ok=%v %q", stop, ok, stop.stopNote())
	}
}

// When the other answer arrives and the probabilities rank it the wrong way round, the stop for one answer goes and the usual stop
// (the answers cannot be told apart) takes its place: the question stays at 1 request in 20, for that other reason.
func TestAfterAStopForOneAnswerTheUsualStopStillApplies(t *testing.T) {
	dir := t.TempDir()
	path := writeHookNoulSpecAs(t, dir, "changes-in-scope")
	storeDir := filepath.Join(dir, "store")
	if _, err := calibrateRows(t, path, storeDir, sameAnswerRows(oneAnswerStopN)); err == nil {
		t.Fatal("no line from one answer")
	}
	rows := append(sameAnswerRows(oneAnswerStopN), map[string]any{"inputs": map[string]string{"a": "the other answer"}, "truth": "no", "raw": 0.9})
	if _, err := calibrateRows(t, path, storeDir, rows); err == nil {
		t.Fatal("no line for these truths")
	}
	stop, ok := readStopped(storeDir, mustLoad(t, path))
	if !ok || stop.OneAnswer || stop.Neg != 1 || !strings.Contains(stop.stopNote(), "do not tell the answers apart") {
		t.Fatalf("the usual stop, with its own reason: %+v ok=%v", stop, ok)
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
	home, _ := os.UserHomeDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{"language":"japanese"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if hookLang() != "ja" {
		t.Fatal("precondition: the notices are in Japanese too")
	}
	line := internalLineSummary(root)
	if !strings.Contains(line, "all 300 truths have the same answer") || strings.Contains(line, "could not tell the answers apart") {
		t.Fatalf("the Stop notice gives the reason of this stop: %q", line)
	}
	if !strings.Contains(line, "正解300件の答えが全部同じ") || strings.Contains(line, "見分けられなかった") {
		t.Fatalf("the Japanese notice gives the reason of this stop: %q", line)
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

// A stop kept for one answer ends at the next Stop after a truth with the other answer arrived: it does not wait for the next
// calibration, which starts only when the truths have grown by hookRecalibrateEvery (at 1 request in 20, hundreds of requests).
// A stop kept for the AUC is left to calibrate.
func TestAStopForOneAnswerEndsAtTheNextStopAfterTheOtherAnswer(t *testing.T) {
	repo := gitRepo(t)
	hookEnv(t, nil)
	initAt(t, repo)
	root := filepath.Join(repo, ".shikii")
	sp := mustLoad(t, filepath.Join(root, "decisions", "changes-in-scope.yaml"))
	st := store.Store{Dir: root}
	oldCal := hookCalibrate
	hookCalibrate = func(agent, path, storeDir, model string) { t.Error("no calibration is started here") }
	t.Cleanup(func() { hookCalibrate = oldCal })
	truth := func(id, answer string) {
		t.Helper()
		if err := st.AppendLabel(store.Label{TraceID: id, SpecID: sp.ID, SpecHash: sp.Hash(), Type: "noul", Model: "m1", InputsHash: id, Raw: map[string]float64{"yes": 0.8, "no": 0.2}, Truth: answer, Weight: 1, Source: "ui", At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	keep := func(s stoppedLine) {
		t.Helper()
		s.Model, s.SpecHash = "m1", sp.Hash()
		b, _ := json.Marshal(s)
		if err := writeStop(root, sp.ID, b); err != nil {
			t.Fatal(err)
		}
	}
	truth("y1", "yes")
	truth("y2", "yes")
	keep(stoppedLine{OneAnswer: true, Pos: 300})
	if err := hookMaybeCalibrate(root, sp.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := readStopped(root, sp); !ok {
		t.Fatal("with one answer only the stop stays")
	}
	truth("n1", "no")
	keep(stoppedLine{AUC: 0.5, Low: 0.3, High: 0.6, Pos: 300, Neg: 1})
	if err := hookMaybeCalibrate(root, sp.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := readStopped(root, sp); !ok {
		t.Fatal("a stop kept for the AUC is not ended by the other answer")
	}
	keep(stoppedLine{OneAnswer: true, Pos: 300})
	if err := hookMaybeCalibrate(root, sp.ID); err != nil {
		t.Fatal(err)
	}
	if stop, ok := readStopped(root, sp); ok {
		t.Fatalf("the other answer arrived: the stop for one answer ends at once: %+v", stop)
	}
}

// The truths that end a stop for one answer are counted like calibrate counts them: the latest truth of an input, the truths of
// the model the stop was measured on, and no result whose answer a person's checks did not confirm. Counted another way, a Stop
// would end the stop and the next calibration would keep it again.
func TestAStopForOneAnswerEndsOnlyOnTruthsCalibrateCounts(t *testing.T) {
	repo := gitRepo(t)
	hookEnv(t, nil)
	initAt(t, repo)
	root := filepath.Join(repo, ".shikii")
	sp := mustLoad(t, filepath.Join(root, "decisions", "changes-in-scope.yaml"))
	st := store.Store{Dir: root}
	oldCal := hookCalibrate
	hookCalibrate = func(agent, path, storeDir, model string) {}
	t.Cleanup(func() { hookCalibrate = oldCal })
	at := time.Now().Add(-time.Hour)
	truth := func(model, input, answer, source string) {
		t.Helper()
		at = at.Add(time.Second)
		if err := st.AppendLabel(store.Label{TraceID: input, SpecID: sp.ID, SpecHash: sp.Hash(), Type: "noul", Model: model, InputsHash: input, Raw: map[string]float64{"yes": 0.8, "no": 0.2}, Truth: answer, Weight: 1, Source: source, At: at}); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := json.Marshal(stoppedLine{Model: "m1", SpecHash: sp.Hash(), OneAnswer: true, Pos: 300})
	if err := writeStop(root, sp.ID, b); err != nil {
		t.Fatal(err)
	}
	stays := func(why string) {
		t.Helper()
		if err := hookMaybeCalibrate(root, sp.ID); err != nil {
			t.Fatal(err)
		}
		if _, ok := readStopped(root, sp); !ok {
			t.Fatalf("%s: the stop stays", why)
		}
	}
	truth("m1", "a", "yes", "ui")
	truth("m1", "b", "no", "ui")
	truth("m1", "b", "yes", "ui")
	stays("a no that a person corrected to yes on the same input is one answer")
	truth("m2", "c", "no", "ui")
	stays("a truth of another model than the one the stop was measured on")
	for _, in := range []string{"o1", "o2", "o3", "o4"} {
		truth("m1", in, "no", "outcome")
	}
	for _, in := range []string{"o1", "o2", "o3"} { // the person checked three of the results' "no" and none agreed
		truth("m1", in, "yes", "ui")
	}
	_, all, err := st.Counts(sp.ID)
	if err != nil || !store.OutcomeAgreement(all).Untrusted("no", sp.Thresholds.Act) {
		t.Fatalf("precondition: the results' no is not trusted: %v", err)
	}
	stays("a result's no that the person's checks did not confirm")
	truth("m1", "d", "no", "ui")
	if err := hookMaybeCalibrate(root, sp.ID); err != nil {
		t.Fatal(err)
	}
	if stop, ok := readStopped(root, sp); ok {
		t.Fatalf("a usable truth with the other answer ends the stop: %+v", stop)
	}
}
