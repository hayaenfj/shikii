package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shikii leaves a settings file as the person wrote it when a rewrite would lose something (comments, a key written twice) or when it
// cannot write the file. hook install used to stop right there with exit 1: the hooks of Codex (~/.codex/hooks.json), OpenCode's plugin
// and the model were never set up, and install.sh and shikii update stop on that exit. init already says what to add by hand and goes
// on (init.go, opencode.json); hook install does the same now, and ends with exit 0 as init does.
func TestHookInstallGoesOnPastASettingsFileShikiiLeavesAsWritten(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		readOnly bool
	}{
		{"comments (JSONC)", "{ // my comment\n  \"model\": \"opus\",\n}\n", false},
		{"a key written twice", "{\"model\": \"a\", \"model\": \"b\"}\n", false},
		{"a file that cannot be written", "{\"model\": \"a\"}\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.readOnly && os.Geteuid() == 0 {
				t.Skip("root writes read-only files")
			}
			home := t.TempDir() // a new HOME: the real ~/.claude and ~/.codex are never touched
			t.Setenv("HOME", home)
			hookEnvGlobals(t, nil)
			t.Chdir(t.TempDir())
			settings := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settings, []byte(c.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.readOnly {
				if err := os.Chmod(settings, 0o400); err != nil { // a constant permission, as the allowlist of executable writes reads it
					t.Fatal(err)
				}
			}
			var err error
			out := capture(t, func() error { err = hookInstall([]string{"--yes"}, true); return nil })
			if err != nil {
				t.Errorf("a settings file shikii leaves as written stops the install (exit 1) before Codex and OpenCode: %v", err)
			}
			if got, _ := os.ReadFile(settings); string(got) != c.body {
				t.Errorf("the person's file is changed:\nbefore: %q\nafter:  %q", c.body, got)
			}
			// the next files are set up
			codexHooks, _ := os.ReadFile(filepath.Join(home, ".codex", "hooks.json"))
			var config map[string]any
			if err := json.Unmarshal(codexHooks, &config); err != nil {
				t.Errorf("~/.codex/hooks.json is not written: %v\n%s", err, out)
			}
			n := 0
			for _, command := range commandsOfHookSettings(config) {
				if isShikiiHook(command) {
					n++
				}
			}
			if want := len(hookEventsFor("Codex")); n != want {
				t.Errorf("~/.codex/hooks.json holds %d shikii hooks, want %d\n%s", n, want, out)
			}
			if !fileExists(filepath.Join(opencodePluginDir(home), "index.ts")) {
				t.Errorf("OpenCode's plugin is not written\n%s", out)
			}
			if !strings.Contains(out, "model: ") { // "model: TypeSafe Jev" or "local model: …", the last step of an install
				t.Errorf("the install does not reach the model step\n%s", out)
			}
			// what is said: which file was left, and the hooks to add by hand (event, command, timeout and the matcher of the tool hook)
			if !strings.Contains(out, "~/.claude/settings.json: shikii did not add its hooks (") || !strings.Contains(out, "by hand") || !strings.Contains(out, "Claude Code") {
				t.Errorf("the file left as written is not named with what to do by hand:\n%s", out)
			}
			for _, ev := range hookEventsFor("Claude Code") {
				if !strings.Contains(out, `"`+ev.event+`"`) || !strings.Contains(out, ev.cmd) || (ev.matcher != "" && !strings.Contains(out, ev.matcher)) {
					t.Errorf("the hook %s to add by hand is not shown (%s, matcher %q):\n%s", ev.event, ev.cmd, ev.matcher, out)
				}
			}
			if !strings.Contains(out, "separate the entries with commas") { // lines pasted after an entry already under "hooks" need a comma between them
				t.Errorf("the lines do not say that entries are separated with commas:\n%s", out)
			}
			if !strings.Contains(out, "already has a list") { // the person who has an event's list already adds the group to it
				t.Errorf("the lines do not say what to do for an event that already has a list:\n%s", out)
			}
			if strings.Contains(out, "broken") {
				t.Errorf("a file that is not broken is called broken:\n%s", out)
			}
		})
	}
}

// A file that is really broken still stops the install: shikii cannot tell what the person meant, and there is nothing to add by hand.
func TestHookInstallStillStopsOnASettingsFileThatIsBroken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	hookEnvGlobals(t, nil)
	t.Chdir(t.TempDir())
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{\"model\": \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var err error
	capture(t, func() error { err = hookInstall([]string{"--yes"}, true); return nil })
	if err == nil || !strings.Contains(err.Error(), "check the JSON") {
		t.Errorf("a settings file that is not JSON stops the install: %v", err)
	}
	if fileExists(filepath.Join(home, ".codex", "hooks.json")) {
		t.Error("the install went on past a file it cannot read")
	}
}

// The error text said "does not overwrite a broken file" about a file with comments or a key written twice, which is not broken. It is
// the text hook uninstall and shikii uninstall show for such a file (they still stop on it), so it must hold for any file shikii leaves.
func TestEditHooksErrorDoesNotCallAFileShikiiLeavesBroken(t *testing.T) {
	for name, body := range map[string]string{
		"comments":    "{ // my comment\n  \"model\": \"opus\",\n}\n",
		"a key twice": "{\"model\": \"a\", \"model\": \"b\"}\n",
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := editHooksTo(path, true, hookEventsFor("Claude Code"), false)
		if err == nil || !strings.Contains(err.Error(), "left it as written") || !strings.Contains(err.Error(), "fix it by hand") || strings.Contains(err.Error(), "broken") {
			t.Errorf("%s: want the file said to be left as written and to fix by hand, without calling it broken: %v", name, err)
		}
	}
}
