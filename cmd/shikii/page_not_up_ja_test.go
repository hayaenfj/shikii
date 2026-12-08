package main

import (
	"strings"
	"testing"
)

// "The page is not up yet" is written in Japanese on the Japanese line of a notice and stays English on the English line. The Stop notice of the
// waiting answers carried the English text on its Japanese line, and so did every other notice that gives the page this way.
func TestStopNoticeInJapaneseSaysInJapaneseThatThePageIsNotUp(t *testing.T) {
	patientProbe(t)
	model := fakeAgentModel(t, func(string) float64 { return 0.6 })
	cwd := t.TempDir()
	hookEnv(t, model, cwd)
	setHookLanguage(t, "Japanese")
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "s", "cwd": cwd, "prompt": "add a --json flag to the status command"})
	out := runHook(t, "stop", map[string]any{"session_id": "s", "cwd": cwd, "last_assistant_message": "Added."})
	var english, japanese string
	for _, l := range strings.Split(out, "\\n") {
		switch {
		case strings.Contains(l, "decisions wait for your answer"):
			english = l
		case strings.Contains(l, "\u5224\u65ad\u304c1\u4ef6\u3042\u308a\u307e\u3059"):
			japanese = l
		}
	}
	if english == "" || japanese == "" {
		t.Fatalf("premise: the notice has an English line and a Japanese line: %q", out)
	}
	if !strings.Contains(english, pageNotUp) {
		t.Errorf("the English line keeps the English text: %q", english)
	}
	if strings.Contains(japanese, "the page is not up yet") || !strings.Contains(japanese, pageNotUpJA) {
		t.Errorf("the Japanese line must say in Japanese that the page is not up (%q): %q", pageNotUpJA, japanese)
	}
}

func TestPageNotUpInJapaneseTakesTheSpaceAfterAFullStopOutAndKeepsTheEnglishLine(t *testing.T) {
	if got, want := pageNotUpInJapanese("\u3002 "+pageNotUp), "\u3002"+pageNotUpJA; got != want {
		t.Errorf("a space between a full stop and the text goes: got %q, want %q", got, want)
	}
	if got, want := pageNotUpInJapanese("→: "+pageNotUp), "→: "+pageNotUpJA; got != want {
		t.Errorf("a space after a colon stays: got %q, want %q", got, want)
	}
	const two = "Answer here: " + pageNotUp + "\n\u3053\u3053\u3067\u7b54\u3048\u3066\u304f\u3060\u3055\u3044: " + pageNotUp
	want := "Answer here: " + pageNotUp + "\n\u3053\u3053\u3067\u7b54\u3048\u3066\u304f\u3060\u3055\u3044: " + pageNotUpJA
	if got := pageNotUpInJapaneseLines(two); got != want {
		t.Errorf("only the line with Japanese in it changes:\n got %q\nwant %q", got, want)
	}
	if got := pageNotUpInJapaneseLines("Answer here: http://127.0.0.1:8096/"); got != "Answer here: http://127.0.0.1:8096/" {
		t.Errorf("a URL is not touched: %q", got)
	}
}
