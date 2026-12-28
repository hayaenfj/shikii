package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const commentedSettings = "{\n  // my note\n  \"model\": \"opus\"\n}\n"

func TestHookUninstallPassesACommentedFileWithoutShikii(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(commentedSettings), 0o600)
	if changed, err := editHooksTo(path, false, hookEventsFor("Claude Code"), true); err != nil || changed {
		t.Errorf("no shikii hook in the file: nothing to remove: changed %v, err %v", changed, err)
	}
	// with shikii's hooks in it, uninstall still has to say so
	os.WriteFile(path, []byte("{ // my note\n \"hooks\": {\n"+handHookLines(hookEventsFor("Claude Code"))+"}}\n"), 0o600)
	if _, err := editHooksTo(path, false, hookEventsFor("Claude Code"), true); err == nil {
		t.Error("shikii's hooks are still in the commented file, and uninstall said nothing")
	}
}

func TestHookInstallSeesTheHooksAddedByHandAsItSaid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{ // my note\n \"hooks\": {\n"+handHookLines(hookEventsFor("Claude Code"))+"}}\n"), 0o600)
	if changed, err := editHooksTo(path, true, hookEventsFor("Claude Code"), true); err != nil || changed {
		t.Errorf("the hooks are there as install printed them: changed %v, err %v", changed, err)
	}
	os.WriteFile(path, []byte(commentedSettings), 0o600)
	if _, err := editHooksTo(path, true, hookEventsFor("Claude Code"), true); err == nil {
		t.Error("without them install must still say what to add")
	}
}

func TestDoctorSaysWhenAgysBinaryIsGone(t *testing.T) {
	home := agyHome(t, "", "")
	gone := filepath.Join(home, "old", "shikii")
	hooks, _ := json.Marshal(map[string]any{"shikii": agyHookEntry(gone)})
	writeFileT(t, agyHooksPath(home), string(hooks))
	servers, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"shikii": map[string]any{"command": gone, "args": codexServerArgs}}})
	writeFileT(t, agyMCPPath(home), string(servers))
	out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n")
	for _, file := range []string{"hooks.json", "mcp_config.json"} {
		if !strings.Contains(out, "~/.gemini/config/"+file) {
			t.Errorf("doctor does not say that agy's %s runs a shikii that is gone:\n%s", file, out)
		}
	}
}

// init asks which agents reach shikii: hooks a person added by hand to a settings file with comments count, as install counts them.
func TestInitSeesTheHooksInACommentedSettingsFile(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFileT(t, filepath.Join(home, ".claude", "settings.json"), "{ // my note\n \"hooks\": {\n"+handHookLines(hookEventsFor("Claude Code"))+"}}\n")
	if got := agentsWithShikiiHook(home); len(got) != 1 || got[0] != "Claude Code" {
		t.Errorf("the hooks are there: %v", got)
	}
}
