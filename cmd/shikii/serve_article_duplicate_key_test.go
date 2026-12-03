package main

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// The article endpoint of the page reads its body with its own decoder, not through decodeObject, so `"action":"edit",…,"action":"delete"`
// was read as a delete: the later value won and the article was deleted. A key given twice is refused here as everywhere else.
func TestArticleEntryRefusesAKeyGivenTwice(t *testing.T) {
	root := t.TempDir()
	b := notebook.Book{Root: filepath.Join(root, ".shikii"), Scope: root}
	src, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: "Fixture", Content: "Article source", Reference: "test", Version: "v1", ObservedAt: time.Unix(1, 0)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.Ingest(notebook.Draft{Title: "Article", Lesson: "Summary", AppliesTo: "Docs", Kind: "howto", Scene: "Docs", Sources: []string{src.ID}})
	if err != nil {
		t.Fatal(err)
	}
	h := localHostOnly(newServer(serveOpts{storeDir: b.Root, projectScope: root}))
	body := `{"id":"` + r.Page.ID + `","revision":"` + r.Page.Revision + `","action":"edit","title":"T","lesson":"L","applies_to":"Docs","body":"x","kind":"howto","scene":"Docs","action":"delete"}`
	req := httptest.NewRequest("POST", "http://127.0.0.1:8095/v1/wiki/article", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 400 || !strings.Contains(w.Body.String(), `action\" twice`) {
		t.Fatalf("the key action given twice must be refused, naming the key: %d %s", w.Code, strings.TrimSpace(w.Body.String()))
	}
	if view, err := b.Query("lesson:" + r.Page.ID); err != nil || len(view.Lessons) != 1 || view.Lessons[0].Title != "Article" {
		t.Fatalf("the refused request changed the article: %+v %v", view.Lessons, err)
	}
}
