package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A Stop that asked to continue, whose continuation never came (agy's limit, or the person stopped it), does not swallow the next request.
func TestAgyAContinueThatNeverCameSwallowsNoRequest(t *testing.T) {
	calls := stubAgyInner(t, map[string]string{"stop": `{"decision":"block","reason":"record the work"}`})
	agyRun(t, "stop", map[string]any{"conversationId": "c1", "terminationReason": "NO_TOOL_CALL"})
	agyRun(t, "pre-invocation", map[string]any{"conversationId": "c1", "invocationNum": 0, "lastUserInput": "next"})
	if c := *calls; len(c) != 2 || c[1].event != "user-prompt-submit" || c[1].in["prompt"] != "next" {
		t.Fatalf("the next request was not taken: %+v", c)
	}
}

// The Stop of a continuation tells shikii's Stop so (stop_hook_active), so it does not ask to continue again and again.
func TestAgyStopTellsTheHookAContinuationIsActive(t *testing.T) {
	calls := stubAgyInner(t, nil)
	agyRun(t, "stop", map[string]any{"conversationId": "c1", "terminationReason": "NO_TOOL_CALL", "continuationActive": true})
	agyRun(t, "stop", map[string]any{"conversationId": "c1", "terminationReason": "NO_TOOL_CALL", "continuationActive": false})
	if c := *calls; len(c) != 2 || c[0].in["stop_hook_active"] != true || c[1].in["stop_hook_active"] != false {
		t.Fatalf("calls %+v", c)
	}
}

// A conversationId cannot name a file outside shikii's folder for agy.
func TestAgyStateFilesStayInTheirFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir, err := agyStateDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, conv := range []string{"", ".", "..", "../x", "a/b", `a\b`} {
		if p := agyStateFile("lesson", conv); p != "" {
			t.Errorf("%q names %s", conv, p)
		}
	}
	if p := agyStateFile("lesson", "c1"); filepath.Dir(p) != dir {
		t.Errorf("c1 names %s", p)
	}
}

// What the hooks leave for a conversation does not pile up: a session's start clears what is older than a week.
func TestAgyOldStateFilesAreClearedAtSessionStart(t *testing.T) {
	stubAgyInner(t, nil)
	dir, _ := agyStateDir()
	old, fresh := filepath.Join(dir, "k1.started"), filepath.Join(dir, "k2.started")
	writeFileT(t, old, "1")
	writeFileT(t, fresh, "1")
	week := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(old, week, week); err != nil {
		t.Fatal(err)
	}
	agyRun(t, "session-start", map[string]any{"conversationId": "c1"})
	if fileExists(old) || !fileExists(fresh) {
		t.Fatalf("old stays %v, fresh stays %v", fileExists(old), fileExists(fresh))
	}
}
