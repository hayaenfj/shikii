package handoff

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What write took is text, whatever the extension of its name, so read returns it.
func TestReadReturnsAnyTextThatWasWritten(t *testing.T) {
	b := Book{Store: t.TempDir()}
	for _, p := range []string{"release/notes-0.48.1", "audit/hook.rs", "audit/App.tsx", "audit/setup.cfg"} {
		if _, err := b.Write(p, "checked\n", false); err != nil {
			t.Fatal(err)
		}
		f, err := b.Read(p)
		if err != nil || f.Content != "checked\n" {
			t.Errorf("%s: the written text is not read back: content=%q note=%q err=%v", p, f.Content, f.Note, err)
		}
	}
}

// A file that goes while the place is read is not listed, and the rest is (the rule Folder has).
func TestListLeavesOutAFileThatGoesWhileItIsRead(t *testing.T) {
	b := Book{Store: t.TempDir()}
	for _, p := range []string{"a.md", "b.md", "job/c.md"} {
		if _, err := b.Write(p, "x\n", false); err != nil {
			t.Fatal(err)
		}
	}
	real := infoOf
	defer func() { infoOf = real }()
	infoOf = func(d fs.DirEntry) (fs.FileInfo, error) {
		if d.Name() == "b.md" {
			_ = os.Remove(filepath.Join(b.Store, Dir, "b.md"))
		}
		return real(d)
	}
	names := func(es []Entry) string {
		var s []string
		for _, e := range es {
			s = append(s, e.Path)
		}
		return strings.Join(s, " ")
	}
	list, err := b.List()
	if err != nil || len(list) != 2 {
		t.Errorf("List: %q %v", names(list), err)
	}
	if _, err := b.Write("b.md", "x\n", false); err != nil {
		t.Fatal(err)
	}
	newest, _, err := b.Newest(5, func(string) bool { return true }, time.Time{})
	if err != nil || len(newest) != 2 {
		t.Errorf("Newest: %q %v", names(newest), err)
	}
}

// The same for a folder.
func TestListLeavesOutAFolderThatGoesWhileItIsRead(t *testing.T) {
	b := Book{Store: t.TempDir()}
	for _, p := range []string{"a.md", "job/c.md"} {
		if _, err := b.Write(p, "x\n", false); err != nil {
			t.Fatal(err)
		}
	}
	real := infoOf
	defer func() { infoOf = real }()
	infoOf = func(d fs.DirEntry) (fs.FileInfo, error) { // job goes when a.md is asked for, before job is read
		if d.Name() == "a.md" {
			_ = os.RemoveAll(filepath.Join(b.Store, Dir, "job"))
		}
		return real(d)
	}
	if list, err := b.List(); err != nil || len(list) != 1 {
		t.Errorf("List: %v %v", list, err)
	}
}

// A file that is not text is still not returned as text, whatever its name.
func TestReadDoesNotReturnBytesThatAreNotText(t *testing.T) {
	b := Book{Store: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(b.Store, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"tool.bin": "a\x00b", "old.dat": "\xff\xfe"} {
		if err := os.WriteFile(filepath.Join(b.Store, Dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if f, err := b.Read(name); err != nil || f.Content != "" || f.Note == "" {
			t.Errorf("%s: content=%q note=%q err=%v", name, f.Content, f.Note, err)
		}
	}
}

// write takes a text under any name, so read returns it even when the name is an image's. A real image is still not returned.
func TestReadReturnsATextNamedLikeAnImage(t *testing.T) {
	b := Book{Store: t.TempDir()}
	if _, err := b.Write("audit/shot.png", "a note", false); err != nil {
		t.Fatal(err)
	}
	if f, err := b.Read("audit/shot.png"); err != nil || f.Content != "a note" {
		t.Errorf("content %q, note %q, err %v", f.Content, f.Note, err)
	}
}
