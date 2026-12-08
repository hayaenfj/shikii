package notebook

import (
	"testing"
)

// A new link to a deleted or withdrawn article is refused, as one to an article whose sources fail.
func TestRelatedToGoneArticleRefused(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	a, err := b.Ingest(draft(seed(t, b, 1), "Article A"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Manage(Change{ID: a.Page.ID, Revision: a.Page.Revision, Action: "delete"}); err != nil {
		t.Fatal(err)
	}
	d := draft(seed(t, b, 2), "Article B")
	d.Related = []string{a.Page.ID}
	if r, err := b.Ingest(d); err == nil {
		t.Errorf("article %s was saved with a new link to the deleted article %s", r.Page.ID, a.Page.ID)
	}
}
