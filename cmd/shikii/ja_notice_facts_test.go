package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// A notice shown in Japanese carries the same facts as its English sentence: the numbers and the conditions. go vet keeps the number of
// format arguments and the English sentences have their own tests, but neither reads a Japanese number, direction (more or fewer) or
// condition that was changed. These tests fix only those words, never the whole sentence, so rewording a notice does not break them.

// jaOnly keeps the lines of a notice that are written in Japanese (bi puts the English line first).
func jaOnly(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if auditJapanese.MatchString(l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// jaNoticeAgent is a project with the ready-made questions and the Japanese language setting.
func jaNoticeAgent(t *testing.T) string {
	t.Helper()
	repo := gitRepo(t)
	agent := hookEnv(t, nil, repo)
	t.Chdir(repo)
	setHookLanguage(t, "Japanese")
	return agent
}

// addJaNoticeTruths gives the question n human truths of the model m1 (the model with the most truths is the one in use).
func addJaNoticeTruths(t *testing.T, agent string, sp *spec.Spec, truth string, n int) {
	t.Helper()
	var labels []store.Label
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%s-%s-%03d", sp.ID, truth, i)
		labels = append(labels, store.Label{TraceID: id, SpecID: sp.ID, SpecHash: sp.Hash(), Type: string(sp.Type), Model: "m1", InputsHash: id, Truth: truth, Weight: 1, Source: "outcome", At: time.Now()})
	}
	if err := (store.Store{Dir: agent}).AppendLabels(labels); err != nil {
		t.Fatal(err)
	}
}

// A stopped question is still asked on 1 request in stoppedEvery, and the notice says how many truths it was checked on.
func TestStoppedQuestionNoticeInJapaneseSaysHowOftenTheAIIsStillAsked(t *testing.T) {
	agent := jaNoticeAgent(t)
	sp := mustLoad(t, hookSpecPath(agent, "prompt-kind")) // only the questions the hooks ask can be stopped
	const truths = 7
	addJaNoticeTruths(t, agent, sp, "no", truths)
	stop, _ := json.Marshal(stoppedLine{Model: "m1", SpecHash: sp.Hash(), AUC: 0.35, Low: 0.19, High: 0.51, Pos: 3, Neg: 4})
	if err := writeStop(agent, sp.ID, stop); err != nil {
		t.Fatal(err)
	}
	notice := jaOnly(lineSummary(agent))
	if !strings.Contains(notice, "\u300c"+questionTitle(sp, "ja")+"\u300d\u3092\u6b62\u3081\u307e\u3057\u305f") {
		t.Fatalf("premise: the Japanese notice of the stopped question is missing: %q", notice)
	}
	if want := fmt.Sprintf("\u4f9d\u983c%d\u56de\u306b1\u56de\u3060\u3051", stoppedEvery); !strings.Contains(notice, want) {
		t.Errorf("the notice must say the AI is still asked on 1 request in %d (%q): %q", stoppedEvery, want, notice)
	}
	if want := fmt.Sprintf("\u6b63\u89e3%d\u4ef6\u3067\u78ba\u304b\u3081\u307e\u3057\u305f", truths); !strings.Contains(notice, want) {
		t.Errorf("the notice must say how many truths it was checked on (%q): %q", want, notice)
	}
}

// The spot check is 1 in 20 decisions the AI made alone (store.AuditSample), and both notices that promise it say so: the one for a
// question whose truth comes from results (prompt-kind) and the one for a question people answer (quote-supports).
func TestCalibratedLineNoticeInJapaneseSaysOneInTwentyIsShownToCheck(t *testing.T) {
	const total = 20000
	hits := 0
	for i := 0; i < total; i++ {
		if store.AuditSample(fmt.Sprintf("trace-%d", i)) {
			hits++
		}
	}
	if hits < total/20*85/100 || hits > total/20*115/100 {
		t.Fatalf("premise: the notices say 1 in 20, but the spot check picked %d of %d", hits, total)
	}
	agent := jaNoticeAgent(t)
	for _, id := range []string{"prompt-kind", "quote-supports"} {
		sp := mustLoad(t, hookSpecPath(agent, id))
		addJaNoticeTruths(t, agent, sp, "yes", sp.Eval.MinN)
		method := "platt" // noul; a choice is calibrated by vector
		if sp.Type != spec.Noul {
			method = "vector"
		}
		sp.Calibration = []spec.Calibration{{Model: "m1", SpecHash: sp.Hash(), Method: method, N: sp.Eval.MinN}}
		if err := sp.Save(); err != nil {
			t.Fatal(err)
		}
	}
	all := lineSummary(agent)
	for _, id := range []string{"prompt-kind", "quote-supports"} {
		title := "\u300c" + questionTitle(mustLoad(t, hookSpecPath(agent, id)), "ja") + "\u300d"
		var notice string
		for _, l := range strings.Split(jaOnly(all), "\n") {
			if strings.Contains(l, title) {
				notice = l
			}
		}
		if !strings.Contains(notice, "\u5883\u76ee\u304c\u6c7a\u307e\u308a\u307e\u3057\u305f") {
			t.Fatalf("%s: premise: the Japanese notice that a line was drawn is missing: %q", id, all)
		}
		if !strings.Contains(notice, "20\u4ef6\u306b1\u4ef6") {
			t.Errorf("%s: the notice must say 1 in 20 of what the AI decided alone is shown to check: %q", id, notice)
		}
		if strings.Contains(notice, "the page is not up yet") { // the Japanese line says in Japanese that the page is not up
			t.Errorf("%s: the Japanese notice carries the English not-up text: %q", id, notice)
		}
	}
}

// When the routine check halts a turn, the person is told the turn is not finished and that automatic continuation was stopped (both reasons).
func TestRitualHaltInJapaneseSaysTheTurnIsNotFinished(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setHookLanguage(t, "Japanese")
	for _, verificationError := range []bool{true, false} {
		ja := jaOnly(ritualHalt(verificationError))
		if ja == "" {
			t.Fatalf("premise: no Japanese line for verificationError=%v", verificationError)
		}
		for _, want := range []string{"\u3053\u306e\u4f9d\u983c\u306f\u7d42\u308f\u3063\u3066\u3044\u307e\u305b\u3093", "\u81ea\u52d5\u3067\u7d9a\u3051\u308b\u306e\u3092\u6b62\u3081\u307e\u3057\u305f"} {
			if !strings.Contains(ja, want) {
				t.Errorf("verificationError=%v: the halt notice must say %q: %q", verificationError, want, ja)
			}
		}
	}
}

// A check that stops the turn tells the person that the agent was told to fix it before finishing (the guard id and the failure are
// fixed by TestAuditTranslationGuardStopLineInJapanese).
func TestGuardStopLineInJapaneseSaysTheAgentWasToldToFixItBeforeFinishing(t *testing.T) {
	model := fakeAgentModel(t, func(string) float64 { return .1 })
	hookEnv(t, model)
	setHookLanguage(t, "Japanese")
	repo := gitRepo(t)
	t.Chdir(repo)
	capture(t, func() error { return cmdInit(nil) })
	root := filepath.Join(repo, ".shikii")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# shikii\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo, "init")
	writeGuard(t, root, guard{ID: "no-foo", Kind: guardKindForbiddenWords, Title: "no foo", Words: []string{"foo"}})
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "g", "cwd": repo, "prompt": "add a line to the README"})
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# shikii\n\nfoo bar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runHook(t, "stop", map[string]any{"session_id": "g", "cwd": repo, "last_assistant_message": "done"})
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil || parsed["decision"] != "block" {
		t.Fatalf("premise: a failing Stop returns decision: block: %s", out)
	}
	sys, _ := parsed["systemMessage"].(string)
	ja := jaOnly(sys)
	if !strings.Contains(ja, "(no-foo)") {
		t.Fatalf("premise: the Japanese line names the guard: %q", sys)
	}
	if !strings.Contains(ja, "\u76f4\u3057\u3066\u304b\u3089\u7d42\u3048\u308b\u3088\u3046") {
		t.Errorf("the Japanese line must say the agent was told to fix it before finishing: %q", ja)
	}
}

// The notice of a changed wording says the new wording matched MORE of the truths (a direction: it is why the wording was changed or offered)
// and, when it was changed, on how many truths.
func TestWordingNoticeInJapaneseSaysTheNewWordingMatchedMoreTruths(t *testing.T) {
	for _, tc := range []struct {
		verdict, want string
		withTruths    bool
	}{
		{"same", "\u4eca\u307e\u3067\u3088\u308a\u591a\u304f\u5f53\u305f\u3063\u305f\u305f\u3081", true},    // adopted automatically
		{"unsure", "\u4eca\u307e\u3067\u3088\u308a\u591a\u304f\u5f53\u305f\u308a\u307e\u3057\u305f", false}, // waits for the person
	} {
		t.Run(tc.verdict, func(t *testing.T) {
			agent, _, res := wordingCheckFixture(t)
			if _, err := submitWordingCheck(t, checkBody(res, tc.verdict)); err != nil {
				t.Fatal(err)
			}
			if tc.verdict == "unsure" {
				// the notice that waits for the person is never shown for the questions people do not answer (changes-in-scope): move the run to prompt-kind
				rewriteRunJSON(t, agent, res.Run, func(r *tuneResult) { r.SpecID = "prompt-kind" })
			}
			ja := jaOnly(wordingSummary(agent))
			if ja == "" {
				t.Fatal("premise: no Japanese line")
			}
			if !strings.Contains(ja, tc.want) || strings.Contains(ja, "\u5c11\u306a\u304f") {
				t.Errorf("the notice must say the new wording matched more of the truths (%q): %q", tc.want, ja)
			}
			if truths := fmt.Sprintf("\u6b63\u89e3%d\u4ef6", res.Truths); tc.withTruths && !strings.Contains(ja, truths) {
				t.Errorf("the notice must say on how many truths (%q): %q", truths, ja)
			}
		})
	}
}
