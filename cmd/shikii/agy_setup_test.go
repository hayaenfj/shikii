package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agyHome is a home with ~/.gemini/config (agy installed) and the given hooks.json and mcp_config.json ("" for none).
func agyHome(t *testing.T, hooks, mcp string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	if err := os.MkdirAll(agyConfigDir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{agyHooksPath(home): hooks, agyMCPPath(home): mcp} {
		if body != "" {
			writeFileT(t, p, body)
		}
	}
	return home
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, b)
	}
	return m
}

// hook install puts shikii's hooks and MCP server in agy's files, and hook uninstall takes the hooks out; other keys stay.
func TestHookInstallAndUninstallWriteAgysFiles(t *testing.T) {
	home := agyHome(t, `{"herdr":{}}`, "")
	capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	hooks := readJSONFile(t, agyHooksPath(home))
	if hooks["herdr"] == nil || !sameJSON(hooks["shikii"], agyHookEntry(shikiiBinaryPath())) {
		t.Fatalf("hooks.json after install: %v", hooks)
	}
	servers, _ := readJSONFile(t, agyMCPPath(home))["mcpServers"].(map[string]any)
	if servers["shikii"] == nil {
		t.Fatalf("mcp_config.json after install: %v", servers)
	}
	capture(t, func() error { return cmdHook([]string{"uninstall", "--yes"}) })
	if hooks := readJSONFile(t, agyHooksPath(home)); hooks["herdr"] == nil || hooks["shikii"] != nil {
		t.Fatalf("hooks.json after uninstall: %v", hooks)
	}
}

// shikii uninstall takes shikii out of both of agy's files; other keys stay.
func TestUninstallTakesShikiiOutOfAgysFiles(t *testing.T) {
	b := newUninstallBox(t)
	hooks, _ := json.Marshal(map[string]any{"herdr": map[string]any{}, "shikii": agyHookEntry(b.exe)})
	writeFileT(t, agyHooksPath(b.home), string(hooks))
	writeFileT(t, agyMCPPath(b.home), `{"mcpServers":{"other":{"command":"x"},"shikii":{"command":"shikii","args":["mcp"]}}}`)
	out := capture(t, func() error { return cmdUninstall([]string{"--yes"}) })
	if h := readJSONFile(t, agyHooksPath(b.home)); h["herdr"] == nil || h["shikii"] != nil {
		t.Errorf("hooks.json: %v\n%s", h, out)
	}
	if s, _ := readJSONFile(t, agyMCPPath(b.home))["mcpServers"].(map[string]any); s["other"] == nil || s["shikii"] != nil {
		t.Errorf("mcp_config.json: %v\n%s", s, out)
	}
	if !strings.Contains(out, "Codex, Antigravity (agy) and OpenCode sessions") {
		t.Errorf("the last line does not name agy's sessions to reopen:\n%s", out)
	}
}

// init registers shikii's MCP server for agy, also when the hooks are already there (then init does not run hook install).
func TestInitRegistersShikiiInAgysMCPConfig(t *testing.T) {
	home := agyHome(t, "", "")
	capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	writeFileT(t, agyMCPPath(home), "")
	t.Chdir(gitRepo(t))
	capture(t, func() error { return cmdInit(nil) })
	if s, _ := readJSONFile(t, agyMCPPath(home))["mcpServers"].(map[string]any); s["shikii"] == nil {
		t.Fatalf("mcp_config.json: %v", s)
	}
}

// On a machine without agy, hook install and init write nothing under ~/.gemini and print no line about its files.
func TestNoAgyMeansNoGeminiFilesAndNoWord(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	if err := os.MkdirAll(filepath.Join(home, ".gemini"), 0o755); err != nil { // Gemini CLI, not agy
		t.Fatal(err)
	}
	out := capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	t.Chdir(gitRepo(t))
	out += capture(t, func() error { return cmdInit(nil) })
	if fileExists(agyConfigDir(home)) || strings.Contains(out, ".gemini") {
		t.Fatalf("wrote %v, said:\n%s", fileExists(agyConfigDir(home)), out)
	}
}

// "enabled": false, agy's way to switch off a named hook, survives hook install (which update runs).
func TestAgyHookInstallKeepsTheHooksSwitchedOff(t *testing.T) {
	home := agyHome(t, `{"shikii":{"enabled":false,"Stop":[{"type":"command","command":"/old/shikii hook agy stop"}]}}`, "")
	capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	got, _ := readJSONFile(t, agyHooksPath(home))["shikii"].(map[string]any)
	if got["enabled"] != false || got["PreInvocation"] == nil {
		t.Fatalf("shikii after install: %v", got)
	}
}

// An MCP entry in the form shikii writes, whose command is gone, is pointed at this binary; one a person edited, or on another binary
// that is there, stays.
func TestAgyMCPEntryOnAGoneBinaryIsPointedAtThisOne(t *testing.T) {
	args, _ := json.Marshal(codexServerArgs)
	there := filepath.Join(t.TempDir(), "shikii")
	writeFileT(t, there, "binary")
	for _, c := range []struct {
		name, entry string
		fixed       bool
	}{
		{"gone", `{"command":"/gone/shikii","args":` + string(args) + `}`, true},
		{"bare name", `{"command":"shikii","args":` + string(args) + `}`, true},
		{"another binary that is there", `{"command":"` + there + `","args":` + string(args) + `}`, false},
		{"edited", `{"command":"/gone/shikii","args":` + string(args) + `,"env":{"A":"1"}}`, false},
		{"other args", `{"command":"/gone/shikii","args":["mcp"]}`, false},
		{"a path that is not absolute", `{"command":"~/bin/shikii","args":` + string(args) + `}`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := agyHome(t, "", `{"mcpServers":{"shikii":`+c.entry+`}}`)
			out := capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
			s, _ := readJSONFile(t, agyMCPPath(home))["mcpServers"].(map[string]any)
			cmd := s["shikii"].(map[string]any)["command"]
			if c.fixed != (cmd == mcpCommand()) {
				t.Fatalf("command %v\n%s", cmd, out)
			}
		})
	}
}

// A broken hooks.json of agy's stops neither hook install nor hook uninstall (0.46.9 did not read it): install says what to add by hand.
func TestAgyBrokenHooksFileStopsNoHookInstall(t *testing.T) {
	home := agyHome(t, `{"a":1`, "")
	var out string
	for _, sub := range []string{"install", "uninstall"} {
		out = captureNoFail(func() error {
			if err := cmdHook([]string{sub, "--yes"}); err != nil {
				t.Errorf("hook %s: %v", sub, err)
			}
			return nil
		})
		if sub == "install" && !strings.Contains(out, `"shikii"`) {
			t.Errorf("install names nothing to add by hand:\n%s", out)
		}
	}
	if b, _ := os.ReadFile(agyHooksPath(home)); string(b) != `{"a":1` {
		t.Fatalf("the broken file was changed: %s", b)
	}
}

// A hooks.json with comments and no "shikii" key has nothing of shikii's to take out.
func TestAgyCommentedHooksWithoutShikiiNeedNoUninstall(t *testing.T) {
	home := agyHome(t, "{\"a\":{} // mine\n}", "")
	if changed, err := editAgyHooks(agyHooksPath(home), false, false); err != nil || changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
}
