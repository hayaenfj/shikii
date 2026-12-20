package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
		{"a key, the project chose hosted", "k", "", "hosted", []string{"hosted"}},
		{"no key, the project chose hosted", "", "", "hosted", nil},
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
			if got, want := strings.Contains(upReady(st, "m", "k", "http://127.0.0.1:1"), "the hooks do not ask this model"), c.env != "local" && c.project != "local"; got != want {
				t.Fatalf("what shikii up prints when ready says that the hooks do not ask the model = %v, want %v", got, want)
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
				if b, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".shikii", "agent", "hook.log")); len(bytes.TrimSpace(b)) != 0 {
					t.Fatalf("no model was named, and hook.log got a line: %s", b)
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
	for _, want := range []string{"No decision model is named", "kind and scene", "replaces"} {
		if !strings.Contains(pl.Note, want) {
			t.Fatalf("the note lacks %q: %q", want, pl.Note)
		}
	}
	recs, err := st.Records("wiki-place", 0)
	if err != nil {
		t.Fatal(err)
	}
	if asked.Load() != 0 || len(recs) != 0 {
		t.Fatalf("no model was named: %d requests, %d records", asked.Load(), len(recs))
	}
	// more pages than the limit match: the closest 8 come back (the number is written here, so a change of the limit shows)
	var many []string
	for i := 0; i < 12; i++ {
		many = append(many, fmt.Sprintf("変更履歴の第%d項は日本語でも書く", i))
	}
	seedLessons(t, st, scope, many...)
	out, err = runReflect(agent, scope, reflectRequest{Operation: "place", Wiki: []notebook.Draft{draft}})
	if err != nil || len(out.(placeResult).Placements[0].Candidates) != 8 {
		t.Fatalf("with more than 12 matching pages the closest 8 come back: %v, %d", err, len(out.(placeResult).Placements[0].Candidates))
	}
	// nothing matches: no candidate, and the note says the search found none
	far := notebook.Draft{Sources: []string{src}, Title: "zzqx", Lesson: "zzqx qqzv", Kind: "rule", Scene: "テストの時", AppliesTo: "zzqx"}
	out, err = runReflect(agent, scope, reflectRequest{Operation: "place", Wiki: []notebook.Draft{far}})
	if err != nil {
		t.Fatal(err)
	}
	if pl := out.(placeResult).Placements[0]; len(pl.Candidates) != 0 || !strings.Contains(pl.Note, "found no existing page") || !strings.Contains(pl.Note, "No decision model is named") {
		t.Fatalf("no page matches: %+v", pl)
	}
	t.Setenv("SHIKII_MODEL", "hosted") // Jev chosen without a key: the note names what is missing
	out, err = runReflect(agent, scope, reflectRequest{Operation: "place", Wiki: []notebook.Draft{far}})
	if err != nil || !strings.Contains(out.(placeResult).Placements[0].Note, "Jev is chosen but no API key") {
		t.Fatalf("Jev chosen without a key: %v, %+v", err, out)
	}
	t.Setenv("SHIKII_MODEL", "")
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
	t.Setenv("SHIKII_MODEL", "local")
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
	if out := capture(t, func() error { return cmdStatus([]string{"--store", root}) }); !strings.Contains(out, "decision model: none named") {
		t.Fatalf("shikii status says that no model is named: %s", out)
	}
	t.Setenv("SHIKII_MODEL", "local")
	if out := capture(t, func() error { return cmdStatus([]string{"--store", root}) }); strings.Contains(out, "decision model: none named") {
		t.Fatalf("with the local model chosen, shikii status does not say so: %s", out)
	}
	t.Setenv("SHIKII_MODEL", "")
	asked.Store(0)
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
	hosted, hostedAsked := countingModel(t)
	out = capture(t, func() error {
		return cmdDoctor([]string{"--store", root, "--hosted", hosted.URL, "--local", model.URL})
	})
	if !strings.Contains(out, "ok   decision model: none named") {
		t.Fatalf("doctor says that no model is named: %s", out)
	}
	if hostedAsked.Load() != 0 || strings.Contains(out, "WARN hosted") || !strings.Contains(out, "(not used)") {
		t.Fatalf("no model is named: doctor does not ask the hosted service (asked %d) and does not warn about it: %s", hostedAsked.Load(), out)
	}
	model.Close() // a local model that is not running is not something missing
	out = capture(t, func() error {
		return cmdDoctor([]string{"--store", root, "--hosted", hosted.URL, "--local", "http://127.0.0.1:1"})
	})
	if strings.Contains(out, "MISSING local model") || !strings.Contains(out, "not needed: no decision model is named") {
		t.Fatalf("doctor does not call the local model missing: %s", out)
	}
	// the tools of the local model are not something missing either, on a machine that has neither
	lookPath = func(string) (string, error) { return "", os.ErrNotExist }
	t.Setenv("PATH", t.TempDir())
	out = capture(t, func() error {
		return cmdDoctor([]string{"--store", root, "--hosted", hosted.URL, "--local", "http://127.0.0.1:1"})
	})
	if strings.Contains(out, "MISSING llama-server") || strings.Contains(out, "MISSING shikii-readout") {
		t.Fatalf("no model is named, and doctor calls the local model's tools missing: %s", out)
	}
	t.Setenv("SHIKII_MODEL", "local")
	out = capture(t, func() error {
		return cmdDoctor([]string{"--store", root, "--hosted", hosted.URL, "--local", "http://127.0.0.1:1"})
	})
	if !strings.Contains(out, "MISSING llama-server") {
		t.Fatalf("where the local model was chosen, a missing llama-server is still reported: %s", out)
	}
}

// A local URL that no person gave for this run (the MCP registration, the page a hook starts) names no model: the process asks it
// only where the local model was chosen, or beside a key. A URL a person gave (shikii decide --local, a serve started by hand) is asked.
func TestALocalURLNobodyGaveNamesNoModel(t *testing.T) {
	cases := []struct {
		name, key, decisionsKey, env string
		implicit                     bool
		want                         []string
		unnamed                      string
	}{
		{"given by a person, no key", "", "", "", false, []string{"local"}, ""},
		{"not given, no key, no choice", "", "", "", true, nil, "SHIKII_MODEL=local"},
		{"not given, no key, hosted chosen", "", "", "hosted", true, nil, "Jev is chosen but no API key is set, so no decision model is asked: put TYPESAFE_API_KEY in the environment, or choose the local model in the project (shikii init --model local)"},
		{"not given, local chosen", "", "", "local", true, []string{"local"}, ""},
		{"not given, a key", "k", "", "", true, []string{"hosted", "local"}, ""},
		{"not given, the other key", "", "k", "", true, []string{"hosted", "local"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("TYPESAFE_API_KEY", c.key)
			t.Setenv("DECISIONS_API_KEY", c.decisionsKey)
			t.Setenv("SHIKII_MODEL", c.env)
			ef := endpointFlags{hosted: "http://127.0.0.1:1", local: "http://127.0.0.1:1", model: "m", store: modelStore(t, ""), implicitLocal: c.implicit}
			var kinds []string
			for _, ep := range ef.endpoints() {
				kinds = append(kinds, ep.Kind)
			}
			if !slices.Equal(kinds, c.want) {
				t.Fatalf("endpoints %v, want %v", kinds, c.want)
			}
			if got := ef.unnamed(); (c.unnamed == "") != (got == "") || !strings.Contains(got, c.unnamed) {
				t.Fatalf("unnamed() = %q, want it to say %q", got, c.unnamed)
			}
			if got, want := ef.noEndpointHint(), "pass --local URL or a key for --hosted"; (c.unnamed == "" && got != want) || (c.unnamed != "" && got != ef.unnamed()) {
				t.Fatalf("what to do without an endpoint = %q (unnamed %q)", got, ef.unnamed())
			}
			if got := variantsAdoptionNote(ef.store); strings.Contains(got, "until a decision model is named") != (c.key == "" && c.decisionsKey == "" && c.env != "local") { // the hooks' rule: a key, or local chosen
				t.Fatalf("what happens to variants handed in: %q", got)
			}
		})
	}
}

// The MCP server and the page a hook started answer a decision with the reason when no model is named: they do not ask the local
// model that happens to run, and keep no record. A serve a person started with --local asks it, and its built-in questions do too.
func TestADecisionThroughThePageSaysThatNoModelIsNamed(t *testing.T) {
	model, asked := countingModel(t)
	repo := gitRepo(t)
	hookEnv(t, model, repo)
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	root := filepath.Join(repo, ".shikii")
	decide := func(implicit bool) *httptest.ResponseRecorder {
		h := newServer(serveOpts{storeDir: root, specsDir: filepath.Join(root, "decisions"), projectScope: repo, ef: endpointFlags{local: model.URL, model: "m", store: root, implicitLocal: implicit}})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/decide", strings.NewReader(`{"spec":"prompt-kind","inputs":{"request":"explain the parser"}}`))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		return rec
	}
	asked.Store(0)
	rec := decide(true)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "no decision model is named") || asked.Load() != 0 {
		t.Fatalf("a decision where no model is named: %d %s (asked %d)", rec.Code, rec.Body.String(), asked.Load())
	}
	if recs, err := (store.Store{Dir: root}).Records("prompt-kind", 0); err != nil || len(recs) != 0 {
		t.Fatalf("no record is kept: %d, %v", len(recs), err)
	}
	if decide(false); asked.Load() == 0 {
		t.Fatal("a local URL a person gave is asked")
	}
	// a serve a person started with --local: the built-in questions of that process ask the local model, and its status names it
	if got := endpointKinds(root); len(got) != 0 {
		t.Fatalf("precondition: %v", got)
	}
	flagNamesLocal = true
	t.Cleanup(func() { flagNamesLocal = false })
	if got := endpointKinds(root); !slices.Equal(got, []string{"local"}) {
		t.Fatalf("a serve started by hand with --local asks it for the built-in questions too: %v", got)
	}
	t.Setenv("SHIKII_MODEL", "hosted")
	if got := endpointKinds(root); len(got) != 0 {
		t.Fatalf("the choice of Jev comes before the flag: %v", got)
	}
}

// keySetWithoutChoice lists the test functions of src that put an API key in the environment and leave SHIKII_MODEL as TestMain set it
// (local). With local chosen there is no hosted endpoint, so such a test would pass whatever the code sends to hosted.
func keySetWithoutChoice(src string) []string {
	var out []string
	key := regexp.MustCompile(`Setenv\("(TYPESAFE_API_KEY|DECISIONS_API_KEY)", "[^"]`)
	name := regexp.MustCompile(`^(Test\w+|\w+)\(`)
	for _, fn := range strings.Split(src, "\nfunc ")[1:] {
		named := strings.Count(fn, `"TYPESAFE_API_KEY"`) + strings.Count(fn, `"DECISIONS_API_KEY"`)
		cleared := strings.Count(fn, `Setenv("TYPESAFE_API_KEY", "")`) + strings.Count(fn, `Setenv("DECISIONS_API_KEY", "")`)
		viaName := named > cleared && strings.Contains(fn, "Setenv(") // the key's name in a variable or a table, set somewhere in the function
		if (key.MatchString(fn) || viaName) && !strings.Contains(fn, `Setenv("SHIKII_MODEL"`) {
			out = append(out, strings.TrimSuffix(name.FindString(fn), "("))
		}
	}
	return out
}

func TestATestThatSetsAKeyAlsoSetsTheChoice(t *testing.T) {
	bad := "package main\n\nfunc TestX(t *testing.T) {\n\tt.Setenv(\"TYPESAFE_API_KEY\", \"k\")\n}\n\nfunc TestY(t *testing.T) {\n\tt.Setenv(\"DECISIONS_API_KEY\", \"k\")\n\tt.Setenv(\"SHIKII_MODEL\", \"\")\n}\n\nfunc TestZ(t *testing.T) {\n\tt.Setenv(\"TYPESAFE_API_KEY\", \"\")\n}\n"
	bad += "\nfunc TestV(t *testing.T) {\n\tfor _, k := range []string{\"TYPESAFE_API_KEY\"} {\n\t\tt.Setenv(k, \"k\")\n\t}\n}\n"
	if got := keySetWithoutChoice(bad); !slices.Equal(got, []string{"TestX", "TestV"}) {
		t.Fatalf("the check must name the function that sets a key alone: %v", got)
	}
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) < 100 {
		t.Fatalf("the test files must be read: %d, %v", len(files), err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, fn := range keySetWithoutChoice(string(b)) {
			t.Errorf("%s: %s sets an API key and leaves SHIKII_MODEL as TestMain set it (local): set SHIKII_MODEL in the test too", f, fn)
		}
	}
}

// The page a hook started waits for the local model only where it was chosen: with nothing named the wait is not entered, so the page
// is not closed when the wait runs out.
func TestThePageWaitsForTheLocalModelOnlyWhereItWasChosen(t *testing.T) {
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	var waited []string
	wait := func(_ context.Context, url string, _ time.Duration, _ func(string, ...any)) error {
		waited = append(waited, url)
		return nil
	}
	t.Setenv("SHIKII_MODEL", "")
	if err := waitForPageModel(modelStore(t, ""), "http://127.0.0.1:1", wait); err != nil || len(waited) != 0 {
		t.Fatalf("nothing is named, and the page waited for the local model: %v, %v", waited, err)
	}
	if err := waitForPageModel(modelStore(t, "local"), "http://127.0.0.1:1", wait); err != nil || !slices.Equal(waited, []string{"http://127.0.0.1:1"}) {
		t.Fatalf("the project chose local: the page waits for it: %v, %v", waited, err)
	}
}

// A work record that brings a new note on a machine that named no model does not fail: the candidates come from the search, and each
// says that nobody judged it.
func TestAWorkRecordNoteWithoutANamedModelGetsSearchCandidates(t *testing.T) {
	f := newPatchPlaceFixture(t)
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	prepared, err := workCall(t, f.book, "prepare", map[string]any{"query": "changelog", "request": "Check the changelog headings"})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := workCall(t, f.book, "record", map[string]any{"receipt": prepared["receipt"],
		"observations": []any{map[string]any{"kind": "test", "title": "Heading check", "content": "The headings of the changelog were checked."}},
		"notes":        []any{map[string]any{"target": "new", "title": "Changelog headings again", "lesson": "Write the changelog headings in both languages.", "applies_to": "when writing changelog headings", "kind": "rule", "scene": "when testing", "body": "Checked.", "sources": []string{"new1"}}},
		"result":       map[string]any{"changed": "Checked the headings."}})
	if err != nil {
		t.Fatalf("a new note without a named model: %v", err)
	}
	b, _ := json.Marshal(saved)
	if !strings.Contains(string(b), `"judged":false`) || strings.Contains(string(b), `"same_topic"`) {
		t.Fatalf("the candidates of the note say that nobody judged them: %s", b)
	}
}

// The wiring: shikii mcp and the page a hook starts carry --local every time, and with no model named a decision asked of them
// reaches no model. The page does not wait for the local model either. A serve a person starts with --local names that model.
func TestTheMCPServerAndTheHooksPageAskNoModelWhereNoneIsNamed(t *testing.T) {
	model, asked := countingModel(t)
	repo := gitRepo(t)
	hookEnv(t, model, repo)
	common, _ := agentHome()
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	root := filepath.Join(repo, ".shikii")
	asked.Store(0)

	t.Chdir(repo)
	ask := mcpCall(2, "shikii_decide", map[string]any{"project": repo, "spec": "prompt-kind", "inputs": map[string]any{"request": "explain the parser"}})
	answers, err := runMCPProcess(t, []string{"--local", model.URL}, mcpInit(1), ask)
	if err != nil {
		t.Fatal(err)
	}
	if text, isErr := toolText(t, answers, 2); !isErr || !strings.Contains(text, "no decision model is named") || asked.Load() != 0 {
		t.Fatalf("shikii_decide where no model is named: error=%v asked=%d: %s", isErr, asked.Load(), text)
	}

	oldLocal := hookLocalURL // cmdServe points hookDecide at its --local
	t.Cleanup(func() { hookLocalURL, flagNamesLocal = oldLocal, false })
	flagNamesLocal = true // left by an earlier serve of this process: the hook's page must clear it
	ticks := pageOwnerTicksByHand(t)
	up := pageListening(t)
	done := make(chan error, 1)
	go func() { done <- cmdServe([]string{"--store", root, "--port", "0", "--local", model.URL}) }()
	select {
	case <-up:
	case err := <-done:
		t.Fatalf("the page did not start: %v", err)
	}
	rec, ok := readPageRecord(common, repo)
	if !ok {
		t.Fatal("the page wrote no record")
	}
	resp, err := http.Post(rec.url()+"/v1/decide", "application/json", strings.NewReader(`{"spec":"prompt-kind","inputs":{"request":"explain the parser"}}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	time.Sleep(200 * time.Millisecond) // a wait for the local model, if one was entered, has asked /health by now
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "no decision model is named") || asked.Load() != 0 || flagNamesLocal {
		t.Fatalf("the hook's page where no model is named: %d %s (asked %d, flagNamesLocal %v)", resp.StatusCode, body, asked.Load(), flagNamesLocal)
	}
	if err := os.Remove(pagePath(common, repo)); err != nil { // stop the page
		t.Fatal(err)
	}
	ticks <- time.Now()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the page does not stop once its record is gone")
	}

	// a serve started by hand with --local (here it ends at once: the store has no decisions): that URL names the model
	t.Chdir(t.TempDir())
	if err := cmdServe([]string{"--store", t.TempDir(), "--local", model.URL}); err == nil {
		t.Fatal("precondition: a store without decisions is refused")
	}
	if !flagNamesLocal {
		t.Fatal("a serve a person starts with --local names the local model for that process")
	}
}

// With a key and the local model not chosen, decisions go to Jev and shikii up does not start the local model, so doctor does not call
// its tools missing either. Where the project chose local, a key changes nothing: they are still reported.
func TestDoctorDoesNotCallTheLocalToolsMissingWhileJevIsUsed(t *testing.T) {
	t.Setenv("TYPESAFE_API_KEY", "test-key")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	oldLook := lookPath
	lookPath = func(string) (string, error) { return "", os.ErrNotExist }
	t.Cleanup(func() { lookPath = oldLook })
	root := modelStore(t, "")
	if msg := upBlocked(root); msg == "" {
		t.Fatal("with a key, shikii up does not start the local model (the premise of this test)")
	}
	out := capture(t, func() error { return cmdDoctor([]string{"--store", root, "--hosted", "", "--local", ""}) })
	if strings.Contains(out, "MISSING llama-server") || strings.Contains(out, "MISSING shikii-readout") {
		t.Fatalf("Jev is used and shikii up would not start the local model, yet doctor calls its tools missing: %s", out)
	}
	local := modelStore(t, "local")
	out = capture(t, func() error { return cmdDoctor([]string{"--store", local, "--hosted", "", "--local", ""}) })
	if !strings.Contains(out, "MISSING llama-server") {
		t.Fatalf("the project chose local: a missing llama-server is reported even with a key: %s", out)
	}
}
