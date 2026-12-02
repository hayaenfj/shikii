package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A wiki page that was edited outside shikii (a person edits the markdown) makes every read of a source refuse. A work record whose result cites evidence
// then said only "reasoning evidence is unavailable or incomplete" and, sent again, a different sentence: neither named the damaged page's cause or
// `shikii wiki lint`, and "send the evidence again" does not mend it.
func TestWorkRecordNamesTheDamagedWikiPageWhenEvidenceCannotBeRead(t *testing.T) {
	b, source := loopBook(t)
	page := loopPage(t, b, source, map[string]any{"title": "State boundary owner", "body": strings.Repeat("Keep the fixed original owner.\n\n", 80)})
	p, err := workCall(t, b, "prepare", map[string]any{"query": "lesson:" + page.ID, "reasoning": map[string]any{"depth": "brief"}})
	if err != nil {
		t.Fatal(err)
	}
	var edited string
	_ = filepath.WalkDir(filepath.Join(b.Root, "wiki"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == page.ID+".md" {
			edited = path
		}
		return nil
	})
	if edited == "" {
		t.Fatalf("the page file of %s was not found under %s", page.ID, b.Root)
	}
	f, err := os.OpenFile(edited, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\nhand edit\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()

	rec, err := workCall(t, b, "record", map[string]any{
		"receipt":      p["receipt"],
		"observations": []any{map[string]any{"kind": "test", "title": "Actual outcome", "content": "The actual owner was checked."}},
		"result":       map[string]any{"changed": "x", "evidence": []any{"new1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprint(rec["errors"])
	if !strings.Contains(text, "wiki pages need inspection") || !strings.Contains(text, "wiki lint") {
		t.Errorf("the reply must say why the evidence cannot be read (a page of the wiki needs inspection: shikii wiki lint), got %s", text)
	}
}
