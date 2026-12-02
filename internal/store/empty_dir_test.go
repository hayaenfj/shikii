package store

import (
	"os"
	"testing"
	"time"
)

// A Store with no Dir took the current folder for its storage (filepath.Abs of ""), and wrote records/ there.
func TestAStoreWithoutADirectoryWritesNothing(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	err := Store{}.AppendRecord(Record{TraceID: "0123456789abcdef", SpecID: "s", Type: "noul", At: time.Now(), Band: "ask", P: 0.5, SpecHash: "h", InputsHash: "i"})
	if err == nil {
		t.Errorf("a store without a folder must refuse to write")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("nothing may be created in the current folder, found %d entries", len(entries))
	}
}
