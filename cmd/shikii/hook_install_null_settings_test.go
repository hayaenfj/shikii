package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A settings file whose whole content is JSON null decodes into a nil map, and the install then assigned cfg["hooks"] into it:
// "panic: assignment to entry in nil map", after the specs and the skill were already placed, and shikii update goes the same way.
// init already refuses the same file ("the settings are not an object"); the hook install refuses it too, and leaves the file as it was.
func TestHookInstallRefusesASettingsFileThatIsJSONNullInsteadOfPanicking(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	hookEnvGlobals(t, nil)
	t.Chdir(t.TempDir())
	for _, c := range []struct{ dir, file string }{{".claude", "settings.json"}, {".codex", "hooks.json"}} {
		if err := os.MkdirAll(filepath.Join(home, c.dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, c.dir, c.file), []byte("null\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("hook install --yes panicked on a settings file that is null: %v", r)
			}
		}()
		capture(t, func() error { err = hookInstall([]string{"--yes"}, true); return nil })
	}()
	if err == nil || !strings.Contains(err.Error(), "not an object") {
		t.Errorf("a settings file that is null is not an object: want it refused, got %v", err)
	}
	got, readErr := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if readErr != nil || string(got) != "null\n" {
		t.Errorf("a refused file is left as it was: %q %v", got, readErr)
	}
}
