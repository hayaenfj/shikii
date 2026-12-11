package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// Settings that are JSON but no object are not called JSONC.
func TestSettingsThatAreNoObjectAreNotCalledJSONC(t *testing.T) {
	for _, b := range []string{`[1,2]`, `"x"`, `3`} {
		_, _, err := readJSONSettings([]byte(b), "k")
		var left *personFileError
		if err == nil || strings.Contains(err.Error(), "JSONC") || !strings.Contains(err.Error(), "not an object") || !errors.As(err, &left) {
			t.Errorf("%s: %v", b, err) // the person's file: init and hook install say what to add by hand and go on, as 0.46.9 did
		}
	}
}

// A settings.json that is an array stops neither hook install nor init (0.46.9 went on to the other agents too).
func TestSettingsThatAreNoObjectStopNoInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	writeFileT(t, filepath.Join(home, ".claude", "settings.json"), "[1,2]")
	if err := cmdHook([]string{"install", "--yes"}); err != nil {
		t.Fatalf("hook install: %v", err)
	}
	if !fileExists(filepath.Join(home, ".codex", "hooks.json")) {
		t.Fatal("Codex's hooks were not added after the array settings.json")
	}
	repo := gitRepo(t)
	writeFileT(t, filepath.Join(repo, ".mcp.json"), "[]")
	t.Chdir(repo)
	if err := captureNoFailErr(func() error { return cmdInit(nil) }); err != nil {
		t.Fatalf("init: %v", err)
	}
}

func captureNoFailErr(fn func() error) error {
	var err error
	captureNoFail(func() error { err = fn(); return nil })
	return err
}
