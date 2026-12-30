package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const settingsWithComment = "{\n  // my note\n  \"model\": \"opus\"\n}\n"

func TestHookUninstallPassesACommentedFileWithoutShikii(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(settingsWithComment), 0o600)
	if changed, err := editHooksTo(path, false, hookEventsFor("Claude Code"), true); err != nil || changed {
		t.Errorf("no shikii hook in the file: nothing to remove: changed %v, err %v", changed, err)
	}
	// with shikii's hooks in it, uninstall still has to say so
	os.WriteFile(path, []byte("{ // my note\n \"hooks\": {\n"+handHookLines(hookEventsFor("Claude Code"))+"}}\n"), 0o600)
	if _, err := editHooksTo(path, false, hookEventsFor("Claude Code"), true); err == nil {
		t.Error("shikii's hooks are still in the commented file, and uninstall said nothing")
	}
	writeFileT(t, path, "{ // mine\n \"limit\":1e400, \"hooks\": {\n"+handHookLines(hookEventsFor("Claude Code"))+"}}\n")
	if _, err := editHooksTo(path, false, hookEventsFor("Claude Code"), true); err == nil {
		t.Error("a large number hid the hooks still in the commented file")
	}
}

func TestHookInstallSeesTheHooksAddedByHandAsItSaid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{ // my note\n \"hooks\": {\n"+handHookLines(hookEventsFor("Claude Code"))+"}}\n"), 0o600)
	if changed, err := editHooksTo(path, true, hookEventsFor("Claude Code"), true); err != nil || changed {
		t.Errorf("the hooks are there as install printed them: changed %v, err %v", changed, err)
	}
	os.WriteFile(path, []byte(settingsWithComment), 0o600)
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

// A hook a person wrote in another form stays theirs, and uninstall names it in a file with comments too.
func TestAHandWrittenHookInACommentedFileIsNamed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	const hand = "$HOME/go/bin/shikii hook user-prompt-submit"
	writeFileT(t, path, "{ // mine\n \"hooks\": {\"UserPromptSubmit\": [{\"hooks\": [{\"type\": \"command\", \"command\": \""+hand+"\"}]}]}}\n")
	if got := handWrittenShikiiHooksIn(path); len(got) != 1 || got[0] != hand {
		t.Errorf("the hand-written hook is not named: %q", got)
	}
}

// doctor and the end of an update read the hooks of a commented file as install does.
func TestDoctorAndUpdateReadACommentedSettingsFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeFileT(t, filepath.Join(home, ".claude", "settings.json"), "{ // my note\n \"hooks\": {\n"+handHookLines(hookEventsFor("Claude Code"))+"}}\n")
	out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n")
	if strings.Contains(out, "cannot read it") {
		t.Error("doctor cannot read the commented file that install and init read")
	}
	if err := finishUpdate(context.Background(), "/new/shikii"); err != nil {
		t.Errorf("update: %v", err)
	}
	path := filepath.Join(home, ".claude", "settings.json")
	for _, body := range []string{"", " \n", `{"limit":1e400}`, `{"limit":1e400} // mine`} {
		writeFileT(t, path, body)
		if out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n"); strings.Contains(out, "cannot read it") {
			t.Errorf("doctor rejected %q: %s", body, out)
		}
		if err := finishUpdate(context.Background(), "/new/shikii"); err != nil {
			t.Errorf("update rejected %q: %v", body, err)
		}
	}
}

// hook uninstall names it as well: "no shikii hooks found" alone hid a hook that stops working once the program is gone.
func TestHookUninstallNamesAHandWrittenHook(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	const hand = "$HOME/go/bin/shikii hook stop"
	writeFileT(t, filepath.Join(home, ".claude", "settings.json"), `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "`+hand+`"}]}]}}`)
	out := capture(t, func() error { return cmdHook([]string{"uninstall", "--yes"}) })
	if !strings.Contains(out, hand) {
		t.Errorf("the hand-written hook is not named:\n%s", out)
	}
}

// doctor's way to repair a gone program must work: hook install --yes does not rewrite a file with comments, it prints what to write.
func TestDoctorSaysTheHandEditForACommentedFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeFileT(t, filepath.Join(home, ".claude", "settings.json"), "{ // mine\n \"hooks\": {\"Stop\": [{\"hooks\": [{\"type\": \"command\", \"command\": \"/gone/shikii hook stop\"}]}]}}\n")
	out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n")
	if !strings.Contains(out, "MISSING hooks in ~/.claude/settings.json") || !strings.Contains(out, "by hand") {
		t.Errorf("the repair for a commented file is a hand edit:\n%s", out)
	}
	writeFileT(t, filepath.Join(home, ".claude", "settings.json"), `{"a":1,"a":2,"hooks":{"Stop":[{"hooks":[{"command":"/gone/shikii hook stop"}]}]}}`)
	if out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n"); !strings.Contains(out, "by hand") {
		t.Errorf("a duplicate key also requires a hand edit: %s", out)
	}
}

// Settings that are no object hold no hooks shikii can read: doctor says so, with comments or without.
func TestDoctorNamesSettingsThatAreNoObject(t *testing.T) {
	for _, body := range []string{"null", "null // mine", "{} {}", "{} broken", "[]", `"x"`, "// c\n[]\n"} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		writeFileT(t, filepath.Join(home, ".claude", "settings.json"), body)
		if out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n"); !strings.Contains(out, "WARN hooks in ~/.claude/settings.json: cannot read it") {
			t.Errorf("%q: doctor says nothing about the file: %q", body, out)
		}
	}
}

// A comment after the settings is a comment too: doctor gives the hand edit, update goes on, and install prints the hooks to add.
func TestACommentAfterTheSettingsIsRead(t *testing.T) {
	for _, after := range []string{"\n// mine\n", "\n// mine"} { // the last line may have no line break
		home := t.TempDir()
		t.Setenv("HOME", home)
		path := filepath.Join(home, ".claude", "settings.json")
		writeFileT(t, path, `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/gone/shikii hook stop"}]}]}}`+after)
		if out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n"); !strings.Contains(out, "MISSING") || !strings.Contains(out, "by hand") {
			t.Errorf("the repair is a hand edit: %s", out)
		}
		if err := finishUpdate(context.Background(), "/new/shikii"); err != nil {
			t.Errorf("update: %v", err)
		}
		if _, err := editHooksTo(path, true, hookEventsFor("Claude Code"), true); err == nil || strings.Contains(err.Error(), "something follows") {
			t.Errorf("install must read the comment as one: %v", err)
		}
	}
}

// hook install adds nothing to a file with comments, so doctor's note on a hand-written hook must not say that it does.
func TestDoctorsNoteOnAHandWrittenHookInACommentedFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeFileT(t, filepath.Join(home, ".claude", "settings.json"), `{ // mine
 "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "$HOME/go/bin/shikii hook stop"}]}]}}`)
	if out := strings.Join(registeredBinaryLines(home, "/new/shikii"), "\n"); !strings.Contains(out, "written by hand") || strings.Contains(out, "adds shikii's own hook") {
		t.Errorf("doctor's note: %s", out)
	}
}
