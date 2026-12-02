package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `--store ""` (a variable that was empty in a script) was read as the current folder: shikii status looked at ./records, and
// `shikii gc --apply --store ""` removed the old records in it. An empty --store is refused.
func TestAnEmptyStoreFlagIsRefusedNotTakenForTheCurrentFolder(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	records := filepath.Join(dir, "records")
	if err := os.MkdirAll(records, 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"trace_id":"0123456789abcdef","spec_id":"myspec","type":"noul","at":"2020-01-01T00:00:00Z","band":"ask","p":0.5,"spec_hash":"h","inputs_hash":"i"}` + "\n"
	file := filepath.Join(records, "myspec.jsonl")
	if err := os.WriteFile(file, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func() error{
		"gc --apply": func() error { return cmdGC([]string{"--older-than", "30d", "--apply", "--store", ""}) },
		"status":     func() error { return cmdStatus([]string{"--store", ""}) },
		"label":      func() error { return cmdLabel([]string{"--store", "", "0123456789abcdef", "yes"}) },
	} {
		_, err := captureErr(run)
		if err == nil || !strings.Contains(err.Error(), "--store") {
			t.Errorf("%s --store \"\": must be refused naming --store, got %v", name, err)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != old {
		t.Errorf("the records of the current folder must be as they were: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "labels")); err == nil {
		t.Errorf("nothing may be created in the current folder")
	}
}
