package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// Settings that are no object hold no shikii hooks: uninstall has nothing to take out and says nothing stays.
func TestSettingsThatAreNoObjectHoldNoHooksToRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFileT(t, path, "[1,2]")
	if changed, err := editHooksTo(path, false, hookEventsFor("Claude Code"), false); err != nil || changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
	if changed, err := editHooks(path, true, hookEventsFor("Claude Code")); err == nil || changed {
		t.Fatalf("install must leave it to the person: changed %v, err %v", changed, err)
	}
}

// removeFilesOlderThan removes old regular files only: an old folder in the same place stays.
func TestRemoveFilesOlderThanLeavesFolders(t *testing.T) {
	dir := t.TempDir()
	file, sub := filepath.Join(dir, "f"), filepath.Join(dir, "d")
	writeFileT(t, file, "x")
	writeFileT(t, filepath.Join(sub, "inner"), "x")
	old := time.Now().Add(-48 * time.Hour)
	for _, p := range []string{file, sub, filepath.Join(sub, "inner")} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(sub, "inner")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sub, old, old); err != nil {
		t.Fatal(err)
	}
	removeFilesOlderThan(dir, time.Hour)
	if fileExists(file) || !fileExists(sub) {
		t.Fatalf("file stays %v, folder stays %v", fileExists(file), fileExists(sub))
	}
}

// An object with a key written twice may hold shikii's hooks: uninstall still says it could not check it.
func TestSettingsWithAKeyTwiceStillFailUninstall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFileT(t, path, `{"hooks":{},"hooks":{}}`)
	if _, err := editHooksTo(path, false, hookEventsFor("Claude Code"), false); err == nil {
		t.Fatal("a key written twice was taken as nothing to remove")
	}
}
