package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A Stop killed while it wrote records/guards.jsonl leaves a line without its newline. The next record must still be read back.
func TestGuardRecordAfterAnInterruptedLineIsKept(t *testing.T) {
	root := t.TempDir()
	path := guardRecordsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"at":"2026-01-01T00:00:00Z","session_id":"old","gua`), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := guardRecord{At: time.Now().UTC(), Session: "s1", Turn: "t1", Guard: "g", Pass: false}
	if err := appendGuardRecords(root, []guardRecord{rec}); err != nil {
		t.Fatal(err)
	}
	if !shikiiStoppedSession(root, "s1") {
		data, _ := os.ReadFile(path)
		t.Fatalf("the stop of s1 is lost after an interrupted line: %q", data)
	}
}
