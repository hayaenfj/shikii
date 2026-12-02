package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Excel saves a UTF-8 CSV with a byte order mark and quotes the header cells. import trimmed the mark from the first column name, but only
// after csv.Reader had read the line, and a quote that does not open the cell (the mark comes first) is a parse error: "bare \" in non-quoted-field".
func TestImportReadsAQuotedHeaderAfterAByteOrderMark(t *testing.T) {
	dir := t.TempDir()
	specPath := writeSpec(t, dir, "false")
	csvPath := filepath.Join(dir, "past.csv")
	out := filepath.Join(dir, "truths.json")
	for name, src := range map[string]string{
		"quoted header with a mark": "\xef\xbb\xbf\"message\",\"truth\"\n\"fix a\",\"change_request\"\n",
		"plain header with a mark":  "\xef\xbb\xbfmessage,truth\nfix a,change_request\n",
		"quoted header, no mark":    "\"message\",\"truth\"\n\"fix a\",\"change_request\"\n",
	} {
		if err := os.WriteFile(csvPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := captureErr(func() error { return cmdImport([]string{csvPath, "--spec", specPath, "--out", out}) })
		if err != nil || !strings.Contains(got, "1 truths") {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
	}
}
