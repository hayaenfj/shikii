package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The doctor's line for a hook settings file that cannot be read said that "hook install --yes stops on it too". Since hook install goes
// on past a file it leaves as written (a file with comments, a key given twice) and prints the hooks to add, the sentence was wrong for
// those files. It says what holds for every file the doctor cannot read: hook install does not rewrite it.
func TestDoctorDoesNotSayHookInstallStopsOnAFileItCannotRead(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeHookFiles(t, home, "/gone/shikii hook stop")
	settings := filepath.Join(home, ".claude", "settings.json")
	b, _ := os.ReadFile(settings)
	if err := os.WriteFile(settings, append([]byte("// my settings\n"), b...), 0o644); err != nil {
		t.Fatal(err)
	}
	var line string
	for _, l := range registeredBinaryLines(home, mcpCommand()) {
		if strings.Contains(l, "~/.claude/settings.json") && strings.HasPrefix(l, "WARN") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("doctor must warn about the settings file it cannot read")
	}
	if strings.Contains(line, "stops on it too") {
		t.Fatalf("hook install goes on past this file; the line must not say it stops: %q", line)
	}
	if !strings.Contains(line, "hook install --yes does not rewrite it") {
		t.Fatalf("the line must say that hook install does not rewrite the file: %q", line)
	}
}
