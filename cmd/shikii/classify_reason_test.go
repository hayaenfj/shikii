package main

import (
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// classifyReasonOf classifies a page through the wiki entry (the CLI and MCP operation) and returns the change reason of the page afterwards.
func classifyReasonOf(t *testing.T, b notebook.Book, id, kind, scene string) string {
	t.Helper()
	if _, err := runNotebook(b.Root, b.Scope, notebookRequest{Operation: "classify", ID: id, Kind: kind, Scene: scene}); err != nil {
		t.Fatal(err)
	}
	live, err := b.LiveWhere(func(p notebook.Page) bool { return p.ID == id })
	if err != nil || len(live) != 1 {
		t.Fatal(live, err)
	}
	return live[0].ChangeReason
}

// A classify says in the page's change reason what it changed, so that a scene made to match another one stays in the history. A classify
// that changes nothing keeps the reason the page had.
func TestClassifySaysWhatItChangedInTheChangeReason(t *testing.T) {
	b, s := loopBook(t)
	p := loopPage(t, b, s, map[string]any{"kind": "rule", "scene": "when releasing a version", "change_reason": "Original reason."})
	cases := []struct {
		name, kind, scene, want string
	}{
		{"nothing changes", "rule", "when releasing a version", "Original reason."},
		{"only the scene", "rule", "when publishing", `scene: "when releasing a version" -> "when publishing"`},
		{"only the kind", "howto", "when publishing", `kind: "rule" -> "howto"`},
		{"both", "fact", "when reading the log", `kind: "howto" -> "fact"; scene: "when publishing" -> "when reading the log"`},
		{"a scene in Japanese", "fact", "\u30d0\u30fc\u30b8\u30e7\u30f3\u3092\u51fa\u3059\u6642", `scene: "when reading the log" -> "` + "\u30d0\u30fc\u30b8\u30e7\u30f3\u3092\u51fa\u3059\u6642" + `"`},
	}
	for _, c := range cases {
		if got := classifyReasonOf(t, b, p.ID, c.kind, c.scene); got != c.want {
			t.Errorf("%s: the change reason is %q, want %q", c.name, got, c.want)
		}
	}
}

// A page from before kind and scene existed is only given them: it keeps the reason it has (0.9.0 audit D1), because nothing that was set
// is changed.
func TestClassifyOfALegacyPageKeepsItsChangeReason(t *testing.T) {
	b, s := loopBook(t)
	p := loopPage(t, b, s, map[string]any{"change_reason": "Original reason."})
	if err := b.RewriteWithoutKindScene(p.ID); err != nil {
		t.Fatal(err)
	}
	if got, want := classifyReasonOf(t, b, p.ID, "howto", "when checking"), "Original reason."; got != want {
		t.Errorf("the change reason is %q, want %q", got, want)
	}
}
