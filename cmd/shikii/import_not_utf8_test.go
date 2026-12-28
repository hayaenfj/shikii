package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Excel in Japan saves "CSV" as Shift_JIS. The text must not be kept as U+FFFD and reported as imported.
func TestImportRefusesTextThatIsNotUTF8(t *testing.T) {
	dir := t.TempDir()
	path := writeSpec(t, dir, "false")
	csv := filepath.Join(dir, "past.csv")
	sjis := "\x92\xbc\x82\xb5\x82\xc4" // "naoshite" (fix it) in Shift_JIS
	if err := os.WriteFile(csv, []byte("message,truth\r\n"+sjis+",change_request\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "truths.json")
	err := cmdImport([]string{csv, "--spec", path, "--out", out})
	b, _ := os.ReadFile(out)
	if err == nil {
		t.Fatalf("import accepted a file that is not UTF-8 and wrote:\n%s", b)
	}
	if !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("the refusal says why: %v", err)
	}
}
