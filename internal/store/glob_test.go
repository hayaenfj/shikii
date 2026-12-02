package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// A project kept in a folder whose name has pattern characters ([ ] * ? \) must still be read: SpecIDs and FindRecord listed the
// records with filepath.Glob over the whole path, which read "proj[1]" as a character class and found nothing ("proj[x" was a syntax error).
func TestRecordsAreFoundInAFolderWhoseNameHasPatternCharacters(t *testing.T) {
	for _, name := range []string{"plain", "proj[1]", "proj[x", "a*b", "what?", `back\slash`} {
		t.Run(name, func(t *testing.T) {
			st := Store{Dir: filepath.Join(t.TempDir(), name, ".shikii")}
			rec := Record{TraceID: "0123456789abcdef", SpecID: "myspec", Type: "noul", At: time.Now(), Band: "ask", P: 0.5, SpecHash: "h", InputsHash: "i"}
			if err := st.AppendRecord(rec); err != nil {
				t.Fatal(err)
			}
			ids, err := st.SpecIDs()
			if err != nil || !reflect.DeepEqual(ids, []string{"myspec"}) {
				t.Fatalf("SpecIDs = %v, %v", ids, err)
			}
			got, err := st.FindRecord("", rec.TraceID)
			if err != nil || got == nil || got.TraceID != rec.TraceID {
				t.Fatalf("FindRecord = %v, %v", got, err)
			}
		})
	}
}

func TestGlobInListsNamesInOrderAndReadsTheFolderAsAPlainPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p[1]")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"b.jsonl", "a.jsonl", "c.txt", "d.jsonl.lock"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := GlobIn(dir, "*.jsonl")
	want := []string{filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("GlobIn = %v, %v; want %v", got, err, want)
	}
	if got, err := GlobIn(filepath.Join(dir, "missing"), "*.jsonl"); err != nil || len(got) != 0 {
		t.Fatalf("a folder that is not there lists nothing, as Glob did: %v, %v", got, err)
	}
	if _, err := GlobIn(dir, "[a-"); err == nil {
		t.Fatalf("a bad pattern is an error, as Glob said")
	}
}

// A spec id is part of the pattern of "<id>-v*.yaml": an id with pattern characters must match only itself.
func TestEscapePatternMatchesOnlyTheTextItself(t *testing.T) {
	for _, name := range []string{"plain", "a[1]", "a*b", "what?", `back\slash`, "[x", "]"} {
		ok, err := filepath.Match(EscapePattern(name)+"-v*.yaml", name+"-v2.yaml")
		if err != nil || !ok {
			t.Errorf("%q must match itself: %v %v", name, ok, err)
		}
		if other, _ := filepath.Match(EscapePattern(name)+"-v*.yaml", "zzz-v2.yaml"); other {
			t.Errorf("%q must not match another name", name)
		}
	}
	if ok, _ := filepath.Match(EscapePattern("a[12]")+"*", "a1"); ok {
		t.Errorf("a[12] is not the class [12]")
	}
}
