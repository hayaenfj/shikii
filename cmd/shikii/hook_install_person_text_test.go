package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// E1: editHooks reads a settings file less strictly than readJSONSettings (init and uninstall of .mcp.json),
// and its rewrite silently drops what the person wrote.
func TestEditHooksKeepsPersonText(t *testing.T) {
	cases := map[string]string{
		"hooks-not-object": `{"hooks": ["person-keep"], "model": "x"}`,
		"duplicate-key":    `{"permissions": {"allow": ["person-keep"]}, "permissions": {"deny": []}}`,
		"trailing-value":   `{"model": "x"} {"person-keep": 1}`,
		"invalid-utf8":     "{\"env\": {\"A\": \"person-keep-\xff\"}}",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			changed, err := editHooks(path, true, hookEventsFor("Claude Code"))
			after, _ := os.ReadFile(path)
			if err == nil && changed && !strings.Contains(string(after), "person-keep") && name != "invalid-utf8" {
				t.Fatalf("install rewrote the file and dropped the person's text:\nbefore: %s\nafter: %s", body, after)
			}
			if name == "invalid-utf8" && err == nil && !strings.Contains(string(after), "person-keep-\xff") {
				t.Fatalf("install replaced the person's bytes:\nbefore: %q\nafter (env part): %q", body, after[strings.Index(string(after), "person-keep"):][:20])
			}
		})
	}
}
