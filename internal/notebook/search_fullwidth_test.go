package notebook

import (
	"testing"
	"time"
)

func ingestForSearch(t *testing.T, b Book, title, lesson, applies string) Page {
	t.Helper()
	o, err := b.capture(Observation{Kind: "test", Title: "src " + title, Content: "content for " + title, Reference: "synthetic", Version: "1", ObservedAt: time.Unix(1, 0)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.Ingest(Draft{Title: title, Lesson: lesson, AppliesTo: applies, Kind: "fact", Scene: "hunt", Sources: []string{o.ID}})
	if err != nil {
		t.Fatal(err)
	}
	return *r.Page
}

// Full-width letters (as an IME types them) and ASCII letters are the same word to a person.
func TestFullWidthLetters(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/hunt-c"}
	ingestForSearch(t, b, "\uff21\uff30\uff29 \u30ad\u30fc rotation", "rotate the \uff21\uff30\uff29 key monthly", "\uff21\uff30\uff29")
	ingestForSearch(t, b, "other page", "unrelated words here", "unrelated")
	v, err := b.QueryPage("API rotation", "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Search == nil || v.Search.Total == 0 {
		t.Errorf("ASCII API did not find the article written with full-width API")
	}
}
