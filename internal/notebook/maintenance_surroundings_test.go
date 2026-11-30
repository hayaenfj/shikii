package notebook

import (
	"fmt"
	"slices"
	"testing"
)

// Surroundings is what a task's key holds besides the article's own revision, as a work saw it when it handed the task out. A ref of a
// patch or a classify reply is taken for an article the work handed out only when what came after is the article's own change.

func TestSurroundingsAllowOnlyTheArticlesOwnChange(t *testing.T) {
	seen := Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2"}, Evidence: []string{"e1", "e2"}, Premises: "p1"}
	for _, c := range []struct {
		name  string
		now   Surroundings
		allow bool
	}{
		{"the same", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2"}, Evidence: []string{"e1", "e2"}, Premises: "p1"}, true},
		{"a page it links to has another revision", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r9"}, Evidence: []string{"e1", "e2"}, Premises: "p1"}, false},
		{"a link is gone (the agent took it out)", Surroundings{Links: map[string]string{"aaaa000000000001": "r1"}, Evidence: []string{"e1", "e2"}, Premises: "p1"}, true},
		{"a link the article added itself", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2", "aaaa000000000003": "r3"}, own: []string{"aaaa000000000003"}, Evidence: []string{"e1", "e2"}, Premises: "p1"}, true},
		{"a page that came to link to the article", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2", "aaaa000000000003": "r3"}, Evidence: []string{"e1", "e2"}, Premises: "p1"}, false},
		{"evidence went away (a harmful note of the old revision)", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2"}, Evidence: []string{"e2"}, Premises: "p1"}, true},
		{"new evidence", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2"}, Evidence: []string{"e1", "e2", "e3"}, Premises: "p1"}, false},
		{"another premise state", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2"}, Evidence: []string{"e1", "e2"}, Premises: "p2"}, false},
		{"a premise changed that did not", Surroundings{Links: map[string]string{"aaaa000000000001": "r1", "aaaa000000000002": "r2"}, Evidence: []string{"e1", "e2"}}, false},
	} {
		if got := seen.Allows(c.now); got != c.allow {
			t.Errorf("%s: Allows = %v, want %v", c.name, got, c.allow)
		}
	}
	// A work keeps at most seenEvidenceMax keys of what it handed out: what was cut off cannot be taken for seen.
	many := Surroundings{}
	for i := 0; i < seenEvidenceMax+3; i++ {
		many.Evidence = append(many.Evidence, fmt.Sprintf("k%03d", i))
	}
	kept := many.Kept()
	if len(kept.Evidence) != seenEvidenceMax || len(many.Evidence) != seenEvidenceMax+3 {
		t.Fatalf("Kept cuts a copy to %d keys: %d, and leaves the original: %d", seenEvidenceMax, len(kept.Evidence), len(many.Evidence))
	}
	if kept.Allows(many) {
		t.Error("a hand-out that kept only the first keys does not allow the whole of them")
	}
	if !kept.Allows(Surroundings{Evidence: many.Evidence[:seenEvidenceMax]}) {
		t.Error("what it kept is allowed")
	}
}

// What a task hands out is read from the wiki: the revisions of the pages the article is linked with, the pages it links to itself, the
// keys of its evidence. The article's own patch changes its revision, its text and the links it chooses, and nothing else.
func TestTheSurroundingsOfATaskFollowTheWikiAndNotTheArticlesOwnRevision(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	src := seed(t, b, 1)
	mk := func(title string, related ...string) Page {
		d := draft(src, title)
		d.Related = related
		r, err := b.Ingest(d)
		if err != nil {
			t.Fatal(err)
		}
		return *r.Page
	}
	other, third := mk("Other article"), mk("Third article")
	a := mk("The article", other.ID)
	task := func(id string) MaintenanceTask {
		keys, err := b.MaintenanceKeys()
		if err != nil {
			t.Fatal(err)
		}
		return keys[id]
	}
	handed := task(a.ID).Surroundings().Kept()
	if handed.Links[other.ID] != other.Revision || len(handed.Links) != 1 {
		t.Fatalf("the article is linked with the one it links to: %v", handed.Links)
	}
	patch := func(id, revision string, related *[]string) Page {
		t.Helper()
		p := Patch{ID: id, Revision: revision, Sources: []string{src}, ChangeReason: "A change.", Related: related}
		if related == nil {
			p.Edits = []TextEdit{{Field: "lesson", Before: "Check model startup", After: "Check the model startup"}}
		}
		res, err := b.Patch(p)
		if err != nil {
			t.Fatal(err)
		}
		return *res.Page
	}
	// the agent's own patches: a link it adds, then the text
	withThird := []string{other.ID, third.ID}
	own := patch(a.ID, a.Revision, &withThird)
	own = patch(a.ID, own.Revision, nil)
	if own.Revision == a.Revision || !handed.Allows(task(a.ID).Surroundings()) {
		t.Errorf("the revision of the article, its text and a link it added are its own change")
	}
	// another work changes a page it links to
	patch(other.ID, other.Revision, nil)
	if handed.Allows(task(a.ID).Surroundings()) {
		t.Errorf("a change of a page the article links to is not the article's own")
	}
}

// A page that comes to link to the article after the hand-out is not the article's own change, though the article's key now holds it.
func TestAPageThatCameToLinkToTheArticleIsNotItsOwnChange(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	src := seed(t, b, 1)
	x, err := b.Ingest(draft(src, "X"))
	if err != nil {
		t.Fatal(err)
	}
	surroundings := func() Surroundings {
		keys, err := b.MaintenanceKeys()
		if err != nil {
			t.Fatal(err)
		}
		return keys[x.Page.ID].Surroundings()
	}
	handed := surroundings().Kept()
	d := draft(src, "Y")
	d.Related = []string{x.Page.ID}
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	if handed.Allows(surroundings()) {
		t.Errorf("an article that came to link to this one is not this article's own change")
	}
}

// Evidence that is new since the hand-out is not the article's own change; the evidence that was there is.
func TestTheSurroundingsCarryTheEvidenceOfTheTask(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	p := feedbackPage(t, b)
	assessLesson(t, b, p, 10, "git diff", "unused")
	assessLesson(t, b, p, 11, "git diff", "unused")
	task := func() MaintenanceTask {
		keys, err := b.MaintenanceKeys()
		if err != nil {
			t.Fatal(err)
		}
		return keys[p.ID]
	}
	handed := task().Surroundings().Kept()
	if len(handed.Evidence) != 2 || !slices.IsSorted(handed.Evidence) {
		t.Fatalf("two assessments are the evidence: %v", handed.Evidence)
	}
	if !handed.Allows(task().Surroundings()) {
		t.Fatal("nothing came after the hand-out")
	}
	assessLesson(t, b, p, 12, "git diff", "unused")
	now := task().Surroundings()
	if len(now.Evidence) != 3 || handed.Allows(now) {
		t.Fatalf("an assessment that came after the hand-out is new evidence: %v", now.Evidence)
	}
}

// SavedReviewRef names the article's ref only for the revision the caller saved.
func TestSavedReviewRefIsForTheRevisionTheCallerSaved(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	src := seed(t, b, 1)
	r, err := b.Ingest(draft(src, "The article"))
	if err != nil {
		t.Fatal(err)
	}
	saved := r.Page.Revision
	ref := b.SavedReviewRef(r.Page.ID, saved)
	if parsed, ok := ParseReviewRef(ref); !ok || parsed.PageID != r.Page.ID || parsed.Revision != saved {
		t.Fatalf("the ref of the revision that was saved: %q", ref)
	}
	if got := b.SavedReviewRef(r.Page.ID, "0000000000000000"); got != "" {
		t.Fatalf("a ref for another revision than the article has is empty: %q", got)
	}
}
