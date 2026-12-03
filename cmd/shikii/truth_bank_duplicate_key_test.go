package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// The file of correct answers is read by calibrate and check (decodeLabeledRows) and by tune, bias and wiki verify (truthBank): all
// of them refuse the same key twice, not only the first two.
func TestTruthBankRefusesTheSameKeyTwiceLikeCalibrateAndCheck(t *testing.T) {
	dir := t.TempDir()
	sp, err := spec.Load(writeSpec(t, dir, "false"))
	if err != nil {
		t.Fatal(err)
	}
	st := store.Store{Dir: filepath.Join(dir, "store")}
	path := filepath.Join(dir, "rows.json")
	twice := `[{"inputs":{"message":"fix the typo"},"truth":"question","truth":"change_request"}]`
	if err := os.WriteFile(path, []byte(twice), 0o600); err != nil {
		t.Fatal(err)
	}
	rows, _, err := truthBank(sp, st, path)
	if err == nil || !strings.Contains(err.Error(), `"truth" twice`) {
		t.Errorf("truthBank must refuse the same key twice as calibrate and check do, got err=%v rows=%+v", err, rows)
	}
	once := `[{"inputs":{"message":"fix the typo"},"truth":"change_request"}]`
	if err := os.WriteFile(path, []byte(once), 0o600); err != nil {
		t.Fatal(err)
	}
	if rows, _, err := truthBank(sp, st, path); err != nil || len(rows) != 1 {
		t.Errorf("a key once is still read: %v %+v", err, rows)
	}
}
