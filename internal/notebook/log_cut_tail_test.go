package notebook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// log.md gets one line per saved article. When the last line was cut (a write that stopped half-way), the next line was written right
// after it, so the line of the new article was lost inside the cut one. The next line starts on a line of its own, as it does for the other
// record files.
func TestLogEventStartsANewLineAfterACutTail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.md")
	if err := os.WriteFile(path, []byte("- 2026-12-01T00:00:00Z | ingest 00000000000000aa@0000000000000001\n- 2026-12-02T00:00:00Z | ingest 00000000000000bb@00000"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := logEvent(dir, "ingest 00000000000000cc@0000000000000003"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n")
	if len(lines) != 3 || !strings.HasSuffix(lines[2], " | ingest 00000000000000cc@0000000000000003") || strings.Count(lines[1], "- 20") != 1 {
		t.Fatalf("the new entry was joined to the cut line before it: %q", got)
	}
}

// The newline before an entry is added only when the last line was cut: appending twice to a log.md that ends in a newline leaves two
// lines and no blank line between them.
func TestLogEventAddsNoBlankLineAfterACompleteLine(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"ingest 00000000000000aa@0000000000000001", "ingest 00000000000000bb@0000000000000002"} {
		if err := logEvent(dir, key); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dir, "log.md"))
	lines := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n")
	if len(lines) != 2 || lines[0] == "" || lines[1] == "" || !strings.HasSuffix(string(got), "\n") {
		t.Fatalf("want two lines and no blank line: %q", got)
	}
}
