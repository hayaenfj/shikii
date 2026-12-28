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

// The names of the columns are text too: the refusal says how to save the file, not that a column is missing.
func TestImportRefusesColumnNamesThatAreNotUTF8(t *testing.T) {
	dir := t.TempDir()
	path := writeSpec(t, dir, "false")
	b, _ := os.ReadFile(path)
	os.WriteFile(path, []byte(strings.ReplaceAll(strings.ReplaceAll(string(b), "{{ message }}", "{{ \u672c\u6587 }}"), "[message]", "[\u672c\u6587]")), 0o644)
	csv := filepath.Join(dir, "p.csv")
	os.WriteFile(csv, []byte("\x96\x7b\x95\xb6,truth\r\n\x92\xbc\x82\xb5\x82\xc4,change_request\r\n"), 0o644)
	err := cmdImport([]string{csv, "--spec", path})
	if err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("refusal does not say how to save it: %v", err)
	}
}
