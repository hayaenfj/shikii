package notebook

import (
	"testing"
)

// A patch whose edit is lost by the save (only spaces at the ends of a field) is refused, not replied to as saved.
func TestPatchEditLostToTrimIsRefused(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	d := draft(seed(t, b, 1), "Trim")
	r, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	res, err := b.Patch(Patch{ID: r.Page.ID, Revision: r.Page.Revision, Sources: d.Sources, ChangeReason: "indent the lesson", Edits: []TextEdit{{Field: "lesson", Before: "Check", After: "  Check"}}})
	if err == nil {
		t.Fatalf("the patch was replied to as saved (revision %s -> %s) and its edit is not in the article: lesson %q", r.Page.Revision, res.Page.Revision, res.Page.Lesson)
	}
}
