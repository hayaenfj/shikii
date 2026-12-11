package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// Antigravity (the agy CLI, measured on 1.5.28) reads hooks from ~/.gemini/config/hooks.json: a JSON object whose top-level keys are
// hook names, each holding its events. shikii owns the key "shikii" and nothing else in the file. Its events and JSON differ from
// Claude Code's, so each handler runs `shikii hook agy <event>`, which turns agy's input into the JSON the Claude Code hooks read, runs the
// same hook, and turns its answer into agy's:
//   - SessionStart → session-start; the context goes back as injectSteps (a systemMessage step)
//   - PreInvocation runs before every model call of a turn. invocationNum 0 is the person's request (user-prompt-submit), or in a
//     subagent (conversationId other than rootConversationId) the subagent's start. A later call only hands over the lesson a PreToolUse
//     kept (agy's PreToolUse cannot add context, so the lesson waits for the model call right after the tool)
//   - Stop → stop (subagent-stop in a subagent); a required record continues the turn with {"decision":"continue"}
//   - PreToolUse (run_command, write_file, edit_file) → tool-lesson as Bash / Write / Edit; a guard's refusal is {"decision":"deny"}
//
// Measured: a systemMessage step with metadata is dropped without a word (agy parses strictly), and a PreToolUse answering {} denied the
// tool in agy -p, so a PreToolUse with nothing to say prints nothing. agy has no field for text shown only to the person, so shikii's
// messages for the person (systemMessage in Claude Code) are not shown in agy.

// agyHookEvents are the arguments of `shikii hook agy`, by agy's event name.
var agyHookEvents = map[string]string{"SessionStart": "session-start", "PreInvocation": "pre-invocation", "Stop": "stop", "PreToolUse": "tool-lesson"}

// agyToolMatcher is the PreToolUse matcher: the tools tool-lesson reads (agyTools).
const agyToolMatcher = "^(run_command|write_file|edit_file)$"

// agyTools maps agy's tools to the Claude Code tool tool-lesson reads, and the argument holding the command or the file.
var agyTools = map[string]struct{ name, arg, field string }{
	"run_command": {"Bash", "CommandLine", "command"},
	"write_file":  {"Write", "Path", "file_path"},
	"edit_file":   {"Edit", "Path", "file_path"},
}

func agyConfigDir(home string) string      { return filepath.Join(home, ".gemini", "config") }
func agyHooksPath(home string) string      { return filepath.Join(agyConfigDir(home), "hooks.json") }
func agyMCPPath(home string) string        { return filepath.Join(agyConfigDir(home), "mcp_config.json") }
func agyInstalled(home string) bool        { return fileExists(agyConfigDir(home)) }
func agyHookCommand(exe, ev string) string { return hookCommand(exe, "agy "+ev) }

// agyHookEntry is shikii's entry under "shikii" in agy's hooks.json.
func agyHookEntry(exe string) map[string]any {
	handler := func(ev string) map[string]any {
		return map[string]any{"type": "command", "command": agyHookCommand(exe, agyHookEvents[ev]), "timeout": hookTimeout}
	}
	stop := handler("Stop")
	stop["timeout"] = hookTimeout + 5
	return map[string]any{
		"SessionStart":  []any{handler("SessionStart")},
		"PreInvocation": []any{handler("PreInvocation")},
		"Stop":          []any{stop},
		"PreToolUse":    []any{map[string]any{"matcher": agyToolMatcher, "hooks": []any{handler("PreToolUse")}}},
	}
}

// readAgyJSON reads one of agy's JSON files. agy creates them empty, so an empty file is an empty object, as a missing one is.
func readAgyJSON(path, key string) (map[string]any, map[string]any, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) || (err == nil && len(bytes.TrimSpace(b)) == 0) {
		return map[string]any{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return readJSONSettings(b, key)
}

// editAgyHooks puts shikii's entry in agy's hooks.json (install) or takes it out (uninstall); the other keys stay. It says whether it
// changed (or, with write false, would change) the file.
func editAgyHooks(path string, install, write bool) (bool, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	cfg, _, err := readAgyJSON(path, "shikii")
	if jc := (*jsoncSettings)(nil); !install && errors.As(err, &jc) && jc.section == nil {
		return false, nil // a file with comments and no "shikii" key: nothing of shikii's to take out
	}
	if err != nil {
		return false, err
	}
	cur, has := cfg["shikii"]
	if install {
		want := agyHookEntry(shikiiBinaryPath())
		if m, ok := cur.(map[string]any); ok && m["enabled"] != nil {
			want["enabled"] = m["enabled"] // agy's switch for a named hook: the person's to set, and update runs install
		}
		if has && sameJSON(cur, want) {
			return false, nil
		}
		cfg["shikii"] = want
	} else {
		if !has {
			return false, nil
		}
		delete(cfg, "shikii")
	}
	if !write {
		return true, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, writePersonJSON(path, cfg)
}

// addAgyServer registers shikii's MCP server in agy's mcp_config.json, shared by every project like Codex's (each tool call names its
// project), and says "added" or "fixed". An entry already there is kept, except one still in the form shikii writes whose command is
// the bare name or an absolute path that is gone, which is pointed at this binary ("fixed"), as fixCodexServer does for Codex.
func addAgyServer(path string) (string, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	cfg, section, err := readAgyJSON(path, "mcpServers")
	if err != nil {
		if jc := (*jsoncSettings)(nil); errors.As(err, &jc) && jc.section != nil && jc.section["shikii"] != nil {
			return "", nil
		}
		return "", err
	}
	if section == nil {
		section = map[string]any{}
	}
	did := "added"
	if cur, ok := section["shikii"]; ok {
		m, _ := cur.(map[string]any)
		cmd, _ := m["command"].(string)
		if len(m) != 2 || !sameJSON(m["args"], codexServerArgs) || cmd == mcpCommand() || (cmd != "shikii" && (!filepath.IsAbs(cmd) || fileExists(cmd))) {
			return "", nil
		}
		did = "fixed"
	}
	section["shikii"] = map[string]any{"command": mcpCommand(), "args": codexServerArgs}
	cfg["mcpServers"] = section
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return did, writePersonJSON(path, cfg)
}

func sameJSON(a, b any) bool {
	ja, err1 := json.Marshal(a)
	jb, err2 := json.Marshal(b)
	if err1 != nil || err2 != nil {
		return false
	}
	var x, y any
	_ = json.Unmarshal(ja, &x)
	_ = json.Unmarshal(jb, &y)
	return reflect.DeepEqual(x, y)
}

// agyHookBinaries are the binaries shikii's entry in agy's hooks.json runs (each in the form shikii writes), for shikii update.
func agyHookBinaries(home string) []string {
	cfg, _, err := readAgyJSON(agyHooksPath(home), "shikii")
	if err != nil {
		return nil
	}
	var bins []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if c, ok := x["command"].(string); ok {
				if bin, ok := hookBinary(c); ok && strings.Contains(c, " hook agy ") {
					bins = append(bins, bin)
				}
			}
			for _, y := range x {
				walk(y)
			}
		case []any:
			for _, y := range x {
				walk(y)
			}
		}
	}
	walk(cfg["shikii"])
	return bins
}

// installAgy is the agy part of hook install and uninstall (after the other agents): it prints what it did, and leaves a file it cannot
// change to the person with the lines to add by hand.
func installAgy(home string, install bool, tilde func(string) string) error {
	if !agyInstalled(home) {
		return nil // no agy here: nothing to say (update runs hook install again, and so can the person after installing agy)
	}
	hooks := agyHooksPath(home)
	// A file shikii cannot change (comments, broken, read-only) is the person's, and does not stop the rest: before 0.47.0 shikii did not
	// read it at all
	changed, err := editAgyHooks(hooks, install, true)
	switch {
	case err != nil && install:
		b, _ := json.MarshalIndent(map[string]any{"shikii": agyHookEntry(shikiiBinaryPath())}, "", "  ")
		fmt.Fprintf(stdout, "%s: shikii did not add its hooks (%v); add this key to the top-level object by hand to use shikii from Antigravity (agy):\n%s\n", tilde(hooks), err, b)
	case err != nil:
		fmt.Fprintf(stdout, "%s: shikii could not check it for its hooks (%v); if it has the key \"shikii\", remove that key by hand (Antigravity agy)\n", tilde(hooks), err)
	case changed && install:
		fmt.Fprintf(stdout, "%s: hooks added under \"shikii\" (Antigravity agy; your other hooks stay). Start a new agy session for them to take effect\n", tilde(hooks))
	case changed:
		fmt.Fprintf(stdout, "%s: the \"shikii\" hooks removed (Antigravity agy; other hooks stay)\n", tilde(hooks))
	case install:
		fmt.Fprintf(stdout, "%s: hooks were already there, nothing changed (Antigravity agy)\n", tilde(hooks))
	}
	if !install {
		return nil
	}
	mcp := agyMCPPath(home)
	switch did, err := addAgyServer(mcp); {
	case err != nil:
		fmt.Fprintf(stdout, "%s: shikii did not add its MCP server (%v); add under \"mcpServers\": \"shikii\": {\"command\": %q, \"args\": [%s]} (Antigravity agy)\n", tilde(mcp), err, mcpCommand(), quotedList(codexServerArgs))
	case did == "added":
		fmt.Fprintf(stdout, "%s: added the shikii MCP server (Antigravity agy)\n", tilde(mcp))
	case did == "fixed":
		fmt.Fprintf(stdout, "%s: pointed the shikii MCP server at %s (Antigravity agy; it ran shikii by name or a binary that is gone)\n", tilde(mcp), mcpCommand())
	}
	return nil
}

// ---------------------------------------------------------------- shikii hook agy <event>

// agyInput is the part of agy's hook JSON shikii reads (camelCase, as agy writes it).
type agyInput struct {
	ConversationID     string   `json:"conversationId"`
	RootConversationID string   `json:"rootConversationId"`
	CWD                string   `json:"cwd"`
	WorkspacePaths     []string `json:"workspacePaths"`
	LastUserInput      string   `json:"lastUserInput"`
	InvocationNum      int      `json:"invocationNum"`
	ContinuationActive bool     `json:"continuationActive"`
	TerminationReason  string   `json:"terminationReason"`
	TranscriptPath     string   `json:"transcriptPath"`
	ToolCall           struct {
		Name string         `json:"name"`
		Args map[string]any `json:"args"`
	} `json:"toolCall"`
}

// agyTranscriptTail bounds how much of the end of agy's transcript agyLastReply reads.
const agyTranscriptTail = 4 << 20

// agyLastReply returns the text of the last model reply in agy's transcript (transcriptPath: one JSON step per line,
// a model reply is a PLANNER_RESPONSE step with content). agy's Stop carries no reply, so this is where the reply of the
// request, and a subagent's evaluation lines, are read from. It returns "" when the file cannot be read.
func agyLastReply(path string) string {
	// opening a FIFO would wait for a writer, so look before opening (the Stat after Open checks the file it opened)
	if st, err := os.Stat(path); path == "" || err != nil || !st.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	if info.Size() > agyTranscriptTail {
		if _, err := f.Seek(info.Size()-agyTranscriptTail, io.SeekStart); err != nil {
			return ""
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, agyTranscriptTail))
	if err != nil {
		return ""
	}
	last := ""
	for _, line := range bytes.Split(b, []byte("\n")) {
		var step struct {
			Type    string `json:"type"`
			Content string `json:"content"`
		}
		if json.Unmarshal(line, &step) == nil && step.Type == "PLANNER_RESPONSE" && strings.TrimSpace(step.Content) != "" {
			last = step.Content
		}
	}
	return last
}

// agyRunInner runs one of shikii's own hooks with the given JSON on standard input and returns what it printed. Tests swap it.
var agyRunInner func(event string, input []byte) []byte

func init() { agyRunInner = agyRunOwnHook }

func agyRunOwnHook(event string, input []byte) []byte {
	oldIn, oldOut := stdin, stdout
	var out bytes.Buffer
	stdin, stdout = bytes.NewReader(input), &out
	defer func() { stdin, stdout = oldIn, oldOut }()
	_ = cmdHook([]string{event})
	return out.Bytes()
}

// agyStateDir keeps what one agy hook leaves for the next of the same conversation: a lesson for the next model call, a subagent already
// started. A session's start removes what is older than agyStateAge.
func agyStateDir() (string, error) {
	agent, err := agentHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(agent, "agy"), nil
}

func agyStateFile(kind, conv string) string {
	dir, err := agyStateDir()
	if err != nil || conv == "" || strings.ContainsAny(conv, `/\`) || conv == "." || conv == ".." {
		return ""
	}
	return filepath.Join(dir, conv+"."+kind)
}

// agyTake reads and removes a state file; "" when there is none.
func agyTake(kind, conv string) string {
	p := agyStateFile(kind, conv)
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	_ = os.Remove(p)
	return string(b)
}

// agyStateAge is how long a conversation's state file is kept: a subagent continued after a week is taken as newly started.
const agyStateAge = 7 * 24 * time.Hour

// agyClearOldState removes the state files older than agyStateAge, so they do not pile up one per subagent.
func agyClearOldState() {
	if dir, err := agyStateDir(); err == nil {
		removeFilesOlderThan(dir, agyStateAge)
	}
}

func agyPut(kind, conv, text string, appendTo bool) {
	p := agyStateFile(kind, conv)
	if p == "" || os.MkdirAll(filepath.Dir(p), 0o700) != nil {
		return
	}
	flag := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendTo {
		flag = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(p, flag, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = io.WriteString(f, text)
}

// claudeHookOut is the part of the Claude Code hook answer that agy can carry.
type claudeHookOut struct {
	Specific struct {
		Context  string `json:"additionalContext"`
		Decision string `json:"permissionDecision"`
		Reason   string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func parseClaudeOut(b []byte) claudeHookOut {
	var o claudeHookOut
	_ = json.Unmarshal(bytes.TrimSpace(b), &o)
	return o
}

func agyInject(texts ...string) []byte {
	var steps []any
	for _, t := range texts {
		if strings.TrimSpace(t) != "" {
			steps = append(steps, map[string]any{"systemMessage": map[string]any{"systemMessage": t}})
		}
	}
	if len(steps) == 0 {
		return []byte("{}")
	}
	b, _ := json.Marshal(map[string]any{"injectSteps": steps})
	return b
}

// runAgyHook is `shikii hook agy <event>`. It never stops agy: what goes wrong goes to hook.log and agy gets an answer that changes nothing.
func runAgyHook(event string) error {
	raw, err := io.ReadAll(io.LimitReader(stdin, 4<<20))
	if err != nil {
		return err
	}
	out, err := agyHook(event, raw)
	if len(out) > 0 {
		fmt.Fprintln(stdout, string(out))
	}
	return err
}

func agyHook(event string, raw []byte) ([]byte, error) {
	var in agyInput
	if err := json.Unmarshal(raw, &in); err != nil {
		if event == "tool-lesson" {
			return nil, fmt.Errorf("agy %s: stdin is not agy's hook JSON: %w", event, err)
		}
		return []byte("{}"), fmt.Errorf("agy %s: stdin is not agy's hook JSON: %w", event, err)
	}
	conv := in.ConversationID
	session, child := conv, ""
	if in.RootConversationID != "" && in.RootConversationID != conv {
		session, child = in.RootConversationID, conv
	}
	cwd := in.CWD
	if cwd == "" && len(in.WorkspacePaths) > 0 {
		cwd = in.WorkspacePaths[0]
	}
	base := map[string]any{"session_id": session, "cwd": cwd}
	if child != "" {
		base["agent_id"] = child
	}
	inner := func(ev, name string, extra map[string]any) claudeHookOut {
		m := map[string]any{"hook_event_name": name}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		b, _ := json.Marshal(m)
		return parseClaudeOut(agyRunInner(ev, b))
	}
	switch event {
	case "session-start":
		if child != "" {
			return []byte("{}"), nil
		}
		agyClearOldState()
		return agyInject(inner("session-start", "SessionStart", map[string]any{"source": "startup"}).Specific.Context), nil
	case "pre-invocation":
		kept := agyTake("lesson", conv)
		// A later model call of the turn is no new request, and that includes the call a Stop's continue begins: it stays in the turn,
		// and agy (1.5.29, as its documents say) numbers it 1 or more. So no state file marks a continue, and none can be left to swallow
		// the next request when the continuation never comes.
		if in.InvocationNum != 0 {
			return agyInject(kept), nil
		}
		if child != "" {
			continued := agyStateFile("started", conv) != "" && fileExists(agyStateFile("started", conv))
			agyPut("started", conv, "1", false)
			return agyInject(kept, inner("subagent-start", "SubagentStart", map[string]any{"continued": continued}).Specific.Context), nil
		}
		return agyInject(kept, inner("user-prompt-submit", "UserPromptSubmit", map[string]any{"prompt": in.LastUserInput}).Specific.Context), nil
	case "stop":
		if in.TerminationReason == "USER_CANCELED" {
			return []byte("{}"), nil
		}
		if child != "" {
			inner("subagent-stop", "SubagentStop", map[string]any{"last_assistant_message": agyLastReply(in.TranscriptPath)})
			return []byte("{}"), nil
		}
		o := inner("stop", "Stop", map[string]any{"stop_hook_active": in.ContinuationActive, "last_assistant_message": agyLastReply(in.TranscriptPath)})
		if o.Decision == "block" && o.Reason != "" {
			b, _ := json.Marshal(map[string]any{"decision": "continue", "reason": o.Reason})
			return b, nil
		}
		return []byte("{}"), nil
	case "tool-lesson":
		t, ok := agyTools[in.ToolCall.Name]
		if !ok {
			return nil, nil
		}
		arg, _ := in.ToolCall.Args[t.arg].(string)
		o := inner("tool-lesson", "PreToolUse", map[string]any{"tool_name": t.name, "tool_input": map[string]any{t.field: arg}})
		if o.Specific.Decision == "deny" && o.Specific.Reason != "" {
			b, _ := json.Marshal(map[string]any{"decision": "deny", "reason": o.Specific.Reason})
			return b, nil
		}
		if o.Specific.Context != "" {
			agyPut("lesson", conv, o.Specific.Context+"\n", true)
		}
		return nil, nil // {} would deny the tool in agy -p
	}
	return nil, fmt.Errorf("hook agy: unknown event %q (session-start | pre-invocation | stop | tool-lesson)", event)
}
