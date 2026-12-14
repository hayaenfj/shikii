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
	"sync/atomic"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// The hooks ask a decision model only where one was named: a key for the hosted one, or the choice "local" (the project's, else
// SHIKII_MODEL). With neither they ask nothing, not even a local model that happens to be running.
func TestTheHooksAskAModelOnlyWhereOneWasNamed(t *testing.T) {
	cases := []struct {
		name, key, env, project string
		want                    []string
	}{
		{"no key, no choice", "", "", "", nil},
		{"no key, hosted chosen", "", "hosted", "", nil},
		{"no key, SHIKII_MODEL=local", "", "local", "", []string{"local"}},
		{"no key, the project chose local", "", "", "local", []string{"local"}},
		{"a key, no choice", "k", "", "", []string{"hosted", "local"}},
		{"a key, hosted chosen", "k", "hosted", "", []string{"hosted"}},
		{"a key, local chosen", "k", "local", "", []string{"local"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("TYPESAFE_API_KEY", c.key)
			t.Setenv("DECISIONS_API_KEY", "")
			t.Setenv("SHIKII_MODEL", c.env)
			st := modelStore(t, c.project)
			if got := endpointKinds(st); !slices.Equal(got, c.want) {
				t.Fatalf("the hooks send to %v, want %v", got, c.want)
			}
			if got, want := asksModel(st), len(c.want) > 0; got != want {
				t.Fatalf("asksModel = %v, want %v", got, want)
			}
			if len(c.want) == 0 { // the one door every question of the hooks goes through answers nothing, before it reads the spec
				if d, _, err := hookDecide(st, "prompt-kind", map[string]string{"request": "x"}, "p"); d != nil || err != nil {
					t.Fatalf("with no model named a question gets no decision and no error: %v, %v", d, err)
				}
			}
			if got, want := upHooksNote(st) != "", c.env != "local" && c.project != "local"; got != want {
				t.Fatalf("after shikii up, the note that the hooks do not ask the local model: %v, want %v", got, want)
			}
			if got, want := pageWaitsForLocalModel(st), slices.Equal(c.want, []string{"local"}); got != want {
				t.Fatalf("the page waits for the local model = %v, want %v", got, want)
			}
		})
	}
}

// countingModel answers every request with an error and counts them.
func countingModel(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		http.Error(w, "not asked in this test", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

// Without a key and without a choice, a request and its Stop reach no model, keep no decision record, write no line about a model
// that could not be asked, and start no local model. With SHIKII_MODEL=local the same request reaches the model.
func TestWithoutANamedModelARequestAsksNothing(t *testing.T) {
	for _, choice := range []string{"", "local"} {
		t.Run("SHIKII_MODEL="+choice, func(t *testing.T) {
			model, asked := countingModel(t)
			repo := gitRepo(t)
			agent := hookEnv(t, model, repo)
			t.Setenv("TYPESAFE_API_KEY", "")
			t.Setenv("DECISIONS_API_KEY", "")
			t.Setenv("SHIKII_MODEL", choice)
			oldLook := lookPath
			lookPath = func(string) (string, error) { return "/usr/local/bin/llama-server", nil }
			t.Cleanup(func() { lookPath = oldLook })
			spawned = nil
			asked.Store(0) // what the preparation (hook install on a machine that chose local) asked is not counted
			if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			runHook(t, "user-prompt-submit", map[string]any{"session_id": "s1", "cwd": repo, "prompt": "Change a.txt so that it says two."})
			if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			runHook(t, "stop", map[string]any{"session_id": "s1", "cwd": repo, "last_assistant_message": "Done."})
			records := 0
			for _, id := range append(slices.Clone(hookSpecs), deliverySpecs...) {
				recs, err := (store.Store{Dir: agent}).Records(id, 0)
				if err != nil {
					t.Fatal(err)
				}
				records += len(recs)
			}
			if choice == "" {
				if asked.Load() != 0 || records != 0 {
					t.Fatalf("no model was named: %d requests reached the model, %d decision records were kept", asked.Load(), records)
				}
				for _, s := range spawned {
					if strings.HasPrefix(s, "up") {
						t.Fatalf("no model was named, and the local model was started: %v", spawned)
					}
				}
				return
			}
			if asked.Load() == 0 {
				t.Fatal("SHIKII_MODEL=local: the model was not asked")
			}
		})
	}
}

// ensureModel starts the local model only for a project (or a machine) that chose local.
func TestTheLocalModelIsStartedOnlyWhereLocalWasChosen(t *testing.T) {
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	oldLocal, oldSpawn, oldLook := hookLocalURL, hookSpawn, lookPath
	hookLocalURL, hookSpawn = "http://127.0.0.1:1", recordSpawn
	lookPath = func(string) (string, error) { return "/usr/local/bin/llama-server", nil }
	t.Cleanup(func() { hookLocalURL, hookSpawn, lookPath = oldLocal, oldSpawn, oldLook })

	t.Setenv("SHIKII_MODEL", "")
	spawned = nil
	ensureModel(t.TempDir(), modelStore(t, ""))
	if len(spawned) != 0 {
		t.Fatalf("nothing was chosen, and the local model was started: %v", spawned)
	}
	st := modelStore(t, "local")
	ensureModel(t.TempDir(), st)
	if !slices.Equal(spawned, []string{"up --store " + st}) {
		t.Fatalf("the project chose local: %v", spawned)
	}
	spawned = nil
	t.Setenv("SHIKII_MODEL", "local")
	st = modelStore(t, "")
	ensureModel(t.TempDir(), st)
	if !slices.Equal(spawned, []string{"up --store " + st}) {
		t.Fatalf("SHIKII_MODEL=local: %v", spawned)
	}
}

// Without a named model, reflect place still answers: the pages closest to the draft by search, in the order of the search, with
// no judgement on them, no decision record, and a note that says they were not judged.
func TestReflectPlaceAnswersBySearchWithoutANamedModel(t *testing.T) {
	model, asked := countingModel(t)
	repo := gitRepo(t)
	agent := hookEnv(t, model, repo)
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	asked.Store(0) // what the preparation asked is not counted
	scope := feedbackScope(repo)
	st := store.Store{Dir: agent}
	ids := seedLessons(t, st, scope, "変更履歴は英語と日本語を揃える", "コミットの説明を丁寧に残す", "ライセンスはApache-2.0またはMIT", "プロジェクトを明示的に有効化する")
	src := fmt.Sprintf("%016x", 200)
	if err := st.AppendFeedback(scope, store.Feedback{ID: src, Request: "変更履歴の日本語バージョンは要る?", Summary: "返答", Reply: "日本語バージョンは要りません"}); err != nil {
		t.Fatal(err)
	}
	draft := notebook.Draft{Sources: []string{src}, Title: "変更履歴の日本語バージョン", Lesson: "変更履歴は英語だけで保ち、日本語バージョンは作らない", Kind: "rule", Scene: "テストの時", AppliesTo: "変更履歴を更新する時"}
	out, err := runReflect(agent, scope, reflectRequest{Operation: "place", Wiki: []notebook.Draft{draft}})
	if err != nil {
		t.Fatalf("place answers without a model: %v", err)
	}
	res := out.(placeResult)
	if len(res.Placements) != 1 || len(res.Placements[0].Candidates) == 0 {
		t.Fatalf("the pages found by search come back: %+v", res)
	}
	pl := res.Placements[0]
	if pl.Candidates[0].PageID != ids["変更履歴は英語と日本語を揃える"] {
		t.Fatalf("the closest page by search comes first: %+v", pl.Candidates)
	}
	for _, c := range pl.Candidates {
		if c.SameTopic != nil || c.Conflict != nil {
			t.Fatalf("a candidate nobody judged carries no judgement: %+v", c)
		}
	}
	if !strings.Contains(pl.Note, "not judged") {
		t.Fatalf("the note says the candidates were not judged: %q", pl.Note)
	}
	if len(pl.Candidates) > placeSearchTop {
		t.Fatalf("at most %d candidates: %d", placeSearchTop, len(pl.Candidates))
	}
	recs, err := st.Records("wiki-place", 0)
	if err != nil {
		t.Fatal(err)
	}
	if asked.Load() != 0 || len(recs) != 0 {
		t.Fatalf("no model was named: %d requests, %d records", asked.Load(), len(recs))
	}
	// the draft is saved as a page of its own as before
	if _, err := runReflect(agent, scope, reflectRequest{Operation: "submit", Wiki: []notebook.Draft{draft}}); err != nil {
		t.Fatalf("submit after a place without a model: %v", err)
	}
}

// Without a named model the organizing of a request is saved and no needs-plan judgment is made: the submit does not fail, and it
// does not say that a model could not be reached.
func TestPlanningSubmitWithoutANamedModelSavesTheContext(t *testing.T) {
	repo, root, _ := planningFixture(t)
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "planning", "cwd": repo, "prompt": planningTestRequest})
	res, err := planningCall(t, "submit", planningPayload(root))
	if err != nil {
		t.Fatalf("the sorted plan is saved without a model: %v", err)
	}
	reason := fmt.Sprint(res["reason"])
	if res["recorded"] == true || !strings.Contains(reason, "No decision model is named") || strings.Contains(reason, "could not be reached") {
		t.Fatalf("says that no judgment is made because no model is named: %v", res)
	}
	recs, err := (store.Store{Dir: root}).Records("needs-plan", 0)
	if err != nil || len(recs) != 0 {
		t.Fatalf("no needs-plan record is kept: %d, %v", len(recs), err)
	}
}

// Without a named model the hooks start no calibration and no scoring of wordings, however many truths there are.
func TestWithoutANamedModelNoCalibrationIsStarted(t *testing.T) {
	model := fakeAgentModel(t, func(string) float64 { return 0.2 })
	repo := gitRepo(t)
	agent := hookEnv(t, model, repo)
	lowerMinN(t, agent, "prompt-kind", 2)
	calls := 0
	oldCal, oldGap := hookCalibrate, hookCalibrateGap
	hookCalibrate = func(agent, path, storeDir, model string) { calls++ }
	hookCalibrateGap = 0
	t.Cleanup(func() { hookCalibrate, hookCalibrateGap = oldCal, oldGap })
	turn := func(session string) {
		runHook(t, "user-prompt-submit", map[string]any{"session_id": session, "cwd": repo, "prompt": "explain what the parser in " + session + " does"})
		runHook(t, "stop", map[string]any{"session_id": session, "cwd": repo, "last_assistant_message": "Explained."})
	}
	for _, s := range []string{"s1", "s2", "s3"} { // with the local model named: truths pile up and the line is tried once
		turn(s)
	}
	if calls != 1 {
		t.Fatalf("precondition: with a model named the calibration starts once: %d", calls)
	}
	if err := os.Remove(filepath.Join(agent, "calibrating-prompt-kind")); err != nil { // nothing but the missing model holds the next one back
		t.Fatal(err)
	}
	t.Setenv("SHIKII_MODEL", "")
	if err := hookMaybeCalibrate(agent, "prompt-kind"); err != nil {
		t.Fatal(err)
	}
	if err := hookMaybeTune(agent, "prompt-kind"); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("no model is named, and a calibration was started: %d", calls)
	}
	t.Setenv("SHIKII_MODEL", "local")
	if err := hookMaybeCalibrate(agent, "prompt-kind"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("with the local model named again the calibration starts: %d", calls)
	}
}

// The page's status, doctor and hook install say that no model is named, and none of them asks the local model or starts it.
func TestStatusDoctorAndInstallSayThatNoModelIsNamed(t *testing.T) {
	model, asked := countingModel(t)
	repo := gitRepo(t)
	hookEnv(t, model, repo)
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	oldLook := lookPath
	lookPath = func(string) (string, error) { return "/usr/local/bin/llama-server", nil }
	t.Cleanup(func() { lookPath = oldLook })
	asked.Store(0) // what the preparation asked is not counted
	root := filepath.Join(repo, ".shikii")
	h := newServer(serveOpts{storeDir: root, specsDir: filepath.Join(root, "decisions"), projectScope: repo})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/status", nil))
	var body struct {
		Model map[string]any `json:"model"`
	}
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Model["name"] != "none" || body.Model["endpoint"] != "" {
		t.Fatalf("the status names no model: %v", body.Model)
	}
	spawned = nil
	out := capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	if !strings.Contains(out, "decision model: none named") || strings.Contains(out, "local model: starting") {
		t.Fatalf("install says that no model is named and starts none: %s", out)
	}
	for _, s := range spawned {
		if strings.HasPrefix(s, "up") {
			t.Fatalf("install started the local model: %v", spawned)
		}
	}
	if asked.Load() != 0 {
		t.Fatalf("the status and install asked the local model %d times", asked.Load())
	}
	out = capture(t, func() error { return cmdDoctor([]string{"--store", root, "--local", model.URL}) })
	if !strings.Contains(out, "ok   decision model: none named") {
		t.Fatalf("doctor says that no model is named: %s", out)
	}
	model.Close() // a local model that is not running is not something missing
	out = capture(t, func() error { return cmdDoctor([]string{"--store", root, "--local", "http://127.0.0.1:1"}) })
	if strings.Contains(out, "MISSING local model") || !strings.Contains(out, "not needed: no decision model is named") {
		t.Fatalf("doctor does not call the local model missing: %s", out)
	}
	// the tools of the local model are not something missing either, on a machine that has neither
	lookPath = func(string) (string, error) { return "", os.ErrNotExist }
	t.Setenv("PATH", t.TempDir())
	out = capture(t, func() error { return cmdDoctor([]string{"--store", root, "--local", "http://127.0.0.1:1"}) })
	if strings.Contains(out, "MISSING llama-server") || strings.Contains(out, "MISSING shikii-readout") {
		t.Fatalf("no model is named, and doctor calls the local model's tools missing: %s", out)
	}
	t.Setenv("SHIKII_MODEL", "local")
	out = capture(t, func() error { return cmdDoctor([]string{"--store", root, "--local", "http://127.0.0.1:1"}) })
	if !strings.Contains(out, "MISSING llama-server") {
		t.Fatalf("where the local model was chosen, a missing llama-server is still reported: %s", out)
	}
}
