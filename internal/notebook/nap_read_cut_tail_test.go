package notebook

import (
	"os"
	"testing"
)

// The ids a nap printed are appended to .shikii/nap-read. When the file ends without a newline (an interrupted write), the next ids start
// on a line of their own: written straight after it, the last id and the first new one would join into a name nobody has, and the
// conversation of the last id would print again.
func TestRecordNapReadStartsANewLineAfterACutTail(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(napReadPath(root), []byte("0000000000000001\n0000000000000002"), 0o600); err != nil {
		t.Fatal(err)
	}
	Book{Root: root}.RecordNapRead([]string{"0000000000000003"})
	ids := NapReadIDs(root)
	if !ids["0000000000000002"] || !ids["0000000000000003"] {
		t.Fatalf("an id was lost or joined to the one before it: %v", ids)
	}
}
