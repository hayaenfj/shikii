package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agyCall is one run of shikii's own hook that `shikii hook agy` made.
type agyCall struct {
	event string
	in    map[string]any
}

// stubAgyInner swaps the inner hook for one that records its input and answers with the given Claude Code JSON by event.
func stubAgyInner(t *testing.T, answers map[string]string) *[]agyCall {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	var calls []agyCall
	old := agyRunInner
	agyRunInner = func(event string, input []byte) []byte {
		var m map[string]any
		_ = json.Unmarshal(input, &m)
		calls = append(calls, agyCall{event, m})
		return []byte(answers[event])
	}
	t.Cleanup(func() { agyRunInner = old })
	return &calls
}

func agyRun(t *testing.T, event string, in map[string]any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(in)
	out, err := agyHook(event, b)
	if err != nil {
		t.Fatalf("%s: %v", event, err)
	}
	if out == nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("%s: agy cannot read %q: %v", event, out, err)
	}
	return m
}

func injected(m map[string]any) []string {
	var texts []string
	steps, _ := m["injectSteps"].([]any)
	for _, s := range steps {
		sm, _ := s.(map[string]any)["systemMessage"].(map[string]any)
		if len(sm) != 1 { // agy drops a step with any other key (metadata) without a word
			texts = append(texts, "BAD STEP")
			continue
		}
		texts = append(texts, sm["systemMessage"].(string))
	}
	return texts
}

func TestAgyRequestIsTheFirstModelCallOfATurn(t *testing.T) {
	calls := stubAgyInner(t, map[string]string{"user-prompt-submit": `{"hookSpecificOutput":{"hookEventName":"UserPromptSubmit","additionalContext":"LESSONS"},"systemMessage":"for the person"}`})
	base := map[string]any{"conversationId": "c1", "rootConversationId": "c1", "cwd": "/w", "lastUserInput": "fix it"}
	base["invocationNum"] = 0
	out := agyRun(t, "pre-invocation", base)
	if got := injected(out); len(got) != 1 || got[0] != "LESSONS" {
		t.Fatalf("injected %q, want the context only", got)
	}
	if len(*calls) != 1 || (*calls)[0].event != "user-prompt-submit" || (*calls)[0].in["prompt"] != "fix it" || (*calls)[0].in["session_id"] != "c1" || (*calls)[0].in["cwd"] != "/w" || (*calls)[0].in["agent_id"] != nil {
		t.Fatalf("inner calls %+v", *calls)
	}
	base["invocationNum"] = 1 // the model call after a tool: not a new request
	if out := agyRun(t, "pre-invocation", base); len(injected(out)) != 0 || len(*calls) != 1 {
		t.Fatalf("a later model call asked again: %v %+v", out, *calls)
	}
}

func TestAgyToolLessonWaitsForTheNextModelCall(t *testing.T) {
	calls := stubAgyInner(t, map[string]string{"tool-lesson": `{"hookSpecificOutput":{"hookEventName":"PreToolUse","additionalContext":"LESSON ON GIT"}}`})
	tool := map[string]any{"conversationId": "c1", "rootConversationId": "c1", "cwd": "/w", "toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": "git commit -m x"}}}
	if out := agyRun(t, "tool-lesson", tool); out != nil {
		t.Fatalf("PreToolUse printed %v; anything (even {}) denies the tool in agy -p", out)
	}
	in := (*calls)[0].in
	if in["tool_name"] != "Bash" || in["tool_input"].(map[string]any)["command"] != "git commit -m x" {
		t.Fatalf("tool mapped to %+v", in)
	}
	next := agyRun(t, "pre-invocation", map[string]any{"conversationId": "c1", "rootConversationId": "c1", "invocationNum": 2})
	if got := injected(next); len(got) != 1 || !strings.Contains(got[0], "LESSON ON GIT") {
		t.Fatalf("next model call got %q", got)
	}
	if got := injected(agyRun(t, "pre-invocation", map[string]any{"conversationId": "c1", "rootConversationId": "c1", "invocationNum": 3})); len(got) != 0 {
		t.Fatalf("the lesson came twice: %q", got)
	}
	edit := map[string]any{"conversationId": "c1", "toolCall": map[string]any{"name": "edit_file", "args": map[string]any{"Path": "/w/a.go"}}}
	agyRun(t, "tool-lesson", edit)
	if in := (*calls)[1].in; in["tool_name"] != "Edit" || in["tool_input"].(map[string]any)["file_path"] != "/w/a.go" {
		t.Fatalf("edit mapped to %+v", in)
	}
	if out := agyRun(t, "tool-lesson", map[string]any{"conversationId": "c1", "toolCall": map[string]any{"name": "view_file"}}); out != nil || len(*calls) != 2 {
		t.Fatalf("another tool ran the hook: %v", out)
	}
}

func TestAgyGuardDeniesTheTool(t *testing.T) {
	stubAgyInner(t, map[string]string{"tool-lesson": `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"no push"}}`})
	out := agyRun(t, "tool-lesson", map[string]any{"conversationId": "c1", "toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": "git push"}}})
	if out["decision"] != "deny" || out["reason"] != "no push" || len(out) != 2 {
		t.Fatalf("got %v", out)
	}
}

func TestAgyStopContinuesAndTheContinuationIsNoRequest(t *testing.T) {
	calls := stubAgyInner(t, map[string]string{"stop": `{"decision":"block","reason":"record the work"}`})
	stop := map[string]any{"conversationId": "c1", "rootConversationId": "c1", "terminationReason": "NO_TOOL_CALL", "continuationActive": false}
	out := agyRun(t, "stop", stop)
	if out["decision"] != "continue" || out["reason"] != "record the work" {
		t.Fatalf("got %v", out)
	}
	// agy 1.5.29 numbers the model call a continue begins 1, not 0.
	agyRun(t, "pre-invocation", map[string]any{"conversationId": "c1", "rootConversationId": "c1", "invocationNum": 1, "lastUserInput": "fix it"})
	for _, c := range *calls {
		if c.event == "user-prompt-submit" {
			t.Fatalf("the continuation was taken as a new request")
		}
	}
	if agyRun(t, "stop", map[string]any{"conversationId": "c1", "terminationReason": "USER_CANCELED"}); len(*calls) != 1 {
		t.Fatalf("a canceled turn was judged")
	}
	agyRun(t, "pre-invocation", map[string]any{"conversationId": "c1", "rootConversationId": "c1", "invocationNum": 0, "lastUserInput": "second"})
	if c := *calls; len(c) != 2 || c[1].event != "user-prompt-submit" || c[1].in["prompt"] != "second" {
		t.Fatalf("the next request after a continue was not taken: %+v", c)
	}
}

func TestAgySubagentStartsAndStopsAsAChild(t *testing.T) {
	calls := stubAgyInner(t, map[string]string{"subagent-start": `{"hookSpecificOutput":{"hookEventName":"SubagentStart","additionalContext":"RULES"}}`})
	child := map[string]any{"conversationId": "k", "rootConversationId": "c1", "invocationNum": 0, "lastUserInput": "task"}
	if got := injected(agyRun(t, "pre-invocation", child)); len(got) != 1 || got[0] != "RULES" {
		t.Fatalf("got %q", got)
	}
	agyRun(t, "pre-invocation", child)
	agyRun(t, "stop", map[string]any{"conversationId": "k", "rootConversationId": "c1", "terminationReason": "NO_TOOL_CALL"})
	if out := agyRun(t, "session-start", map[string]any{"conversationId": "k", "rootConversationId": "c1"}); len(out) != 0 {
		t.Fatalf("a subagent got the session's start: %v", out)
	}
	c := *calls
	if len(c) != 3 || c[0].event != "subagent-start" || c[0].in["agent_id"] != "k" || c[0].in["session_id"] != "c1" || c[0].in["continued"] != false || c[1].in["continued"] != true || c[2].event != "subagent-stop" {
		t.Fatalf("calls %+v", c)
	}
}

func TestAgyHooksInstallKeepsOtherKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	if err := os.WriteFile(path, []byte(`{"herdr":{"PreInvocation":[{"command":"x"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := editAgyHooks(path, true, true); err != nil || !changed {
		t.Fatalf("install: %v %v", changed, err)
	}
	var cfg map[string]map[string]any
	b, _ := os.ReadFile(path)
	if err := json.Unmarshal(b, &cfg); err != nil || cfg["herdr"] == nil || cfg["shikii"] == nil {
		t.Fatalf("file after install: %s", b)
	}
	for _, ev := range []string{"SessionStart", "PreInvocation", "Stop", "PreToolUse"} {
		if !strings.Contains(string(b), "hook agy "+agyHookEvents[ev]) || cfg["shikii"][ev] == nil {
			t.Fatalf("%s missing: %s", ev, b)
		}
	}
	if changed, _ := editAgyHooks(path, true, true); changed {
		t.Fatal("a second install changed the file")
	}
	if changed, err := editAgyHooks(path, false, true); err != nil || !changed {
		t.Fatalf("uninstall: %v %v", changed, err)
	}
	b, _ = os.ReadFile(path)
	if strings.Contains(string(b), "shikii") || !strings.Contains(string(b), "herdr") {
		t.Fatalf("file after uninstall: %s", b)
	}
}

func TestAgyEmptyFilesAreEmptyObjects(t *testing.T) {
	dir := t.TempDir()
	hooks, mcp := filepath.Join(dir, "hooks.json"), filepath.Join(dir, "mcp_config.json")
	for _, p := range []string{hooks, mcp} {
		if err := os.WriteFile(p, nil, 0o644); err != nil { // agy creates mcp_config.json empty
			t.Fatal(err)
		}
	}
	if changed, err := editAgyHooks(hooks, true, true); err != nil || !changed {
		t.Fatalf("hooks: %v %v", changed, err)
	}
	if did, err := addAgyServer(mcp); err != nil || did != "added" {
		t.Fatalf("mcp: %v %v", did, err)
	}
	var cfg struct {
		Servers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	b, _ := os.ReadFile(mcp)
	if err := json.Unmarshal(b, &cfg); err != nil || cfg.Servers["shikii"].Command == "" || strings.Join(cfg.Servers["shikii"].Args, " ") != strings.Join(codexServerArgs, " ") {
		t.Fatalf("mcp file: %s", b)
	}
	if did, _ := addAgyServer(mcp); did != "" {
		t.Fatal("a second add changed the file")
	}
}

// shikii update rewrites the hooks when one runs the binary it replaced. On a machine with only agy's hooks (no Claude Code, Codex or
// OpenCode hook) it must rewrite them too, or a later version's hooks never reach agy. agy hooks of another binary do not count.
func TestUpdateRewritesAgyHooksOnAMachineWithOnlyAgy(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	bin, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(bin, "ran")
	exe := writeStub(t, bin, "shikii", "printf '%s\\n' \"$*\" >> '"+ran+"'\n")
	for _, c := range []struct {
		name string
		bin  string
		runs bool
	}{{"agy hooks of this binary", exe, true}, {"agy hooks of another binary", "/elsewhere/shikii", false}} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			_ = os.Remove(ran)
			hooks := agyHooksPath(home)
			if err := os.MkdirAll(filepath.Dir(hooks), 0o755); err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(map[string]any{"herdr": map[string]any{}, "shikii": agyHookEntry(c.bin)})
			if err := os.WriteFile(hooks, b, 0o600); err != nil {
				t.Fatal(err)
			}
			out := capture(t, func() error { return finishUpdate(context.Background(), exe) })
			got, _ := os.ReadFile(ran)
			if c.runs != (strings.TrimSpace(string(got)) == "hook install --yes") {
				t.Errorf("runs=%v, ran %q\n%s", c.runs, got, out)
			}
		})
	}
}

// agy's Stop carries no reply, but its transcriptPath does: the last model reply with text is the reply of the request, for the parent and for a subagent (whose evaluation lines are read from it).
func TestAgyStopReadsTheLastReplyFromTheTranscript(t *testing.T) {
	calls := stubAgyInner(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.jsonl")
	lines := `{"step_index":0,"type":"USER_INPUT","content":"<USER_REQUEST>do it</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","content":"first","tool_calls":[{"name":"run_command"}]}
{"step_index":2,"type":"GENERIC","content":"Command output: hi"}
{"step_index":3,"type":"PLANNER_RESPONSE","content":"done\nshikii: lesson:a:b helpful - used it"}
{"step_index":4,"type":"PLANNER_RESPONSE","tool_calls":[{"name":"x"}]}
not json
`
	if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "done\nshikii: lesson:a:b helpful - used it"
	agyRun(t, "stop", map[string]any{"conversationId": "c1", "terminationReason": "NO_TOOL_CALL", "transcriptPath": path})
	agyRun(t, "stop", map[string]any{"conversationId": "k", "rootConversationId": "c1", "terminationReason": "NO_TOOL_CALL", "transcriptPath": path})
	agyRun(t, "stop", map[string]any{"conversationId": "c2", "terminationReason": "NO_TOOL_CALL", "transcriptPath": filepath.Join(dir, "missing.jsonl")})
	c := *calls
	if len(c) != 3 || c[0].event != "stop" || c[0].in["last_assistant_message"] != want || c[1].event != "subagent-stop" || c[1].in["last_assistant_message"] != want || c[2].in["last_assistant_message"] != "" {
		t.Fatalf("calls %+v", c)
	}
}
