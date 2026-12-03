package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// E3: finishUpdate reads the hook settings with a stricter shape than editHooks, so an entry editHooks keeps stops the update.
func TestFinishUpdateReadsWhatEditHooksKeeps(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	bin, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(bin, "ran")
	exe := writeStub(t, bin, "shikii", "printf '%s\\n' \"$*\" >> '"+ran+"'\n")
	home := t.TempDir()
	t.Setenv("HOME", home)
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "`+exe+` hook stop"}]}], "Notification": ["person-text"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := editHooksTo(settings, true, hookEventsFor("Claude Code"), false); err != nil {
		t.Fatalf("editHooks: %v", err)
	}
	err = finishUpdate(context.Background(), exe)
	got, _ := os.ReadFile(ran)
	if err != nil || strings.TrimSpace(string(got)) != "hook install --yes" {
		t.Fatalf("the update stops on settings editHooks reads: err=%v ran=%q", err, got)
	}
}
