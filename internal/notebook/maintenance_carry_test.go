package notebook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// carryWiki is a settled wiki (every article reviewed) with a hub, two articles that link to it, a lonely article that links to it,
// and a control that is not linked to anything. The hub is in "when testing", which has five articles besides it.
type carryWiki struct {
	b       Book
	src     string
	hub     Page
	linked  []Page // the articles that name the hub in their related
	lonely  Page   // alone in its scene, named the hub in its related
	control Page
}

func newCarryWiki(t *testing.T) carryWiki {
	t.Helper()
	return newCarryWikiAt(t, "/work/project")
}

// newCarryWikiAt is newCarryWiki for a project at scope (a folder that exists, when the hub watches a file in it).
func newCarryWikiAt(t *testing.T, scope string) carryWiki {
	t.Helper()
	b, src := structureWikiAt(t, scope)
	hub := structureArticle(t, b, src, "Hub rule", "rule", "when testing")
	w := carryWiki{b: b, src: src, hub: hub}
	w.linked = []Page{
		structureArticle(t, b, src, "Links to the hub one", "rule", "when testing", hub.ID),
		structureArticle(t, b, src, "Links to the hub two", "rule", "when testing", hub.ID),
	}
	w.lonely = structureArticle(t, b, src, "Lonely rule", "rule", "when lonely", hub.ID)
	w.control = structureArticle(t, b, src, "Control rule", "howto", "when releasing")
	settle(t, b)
	return w
}

// pendingAmong is the articles of pages that the preparation offers for review now.
func pendingAmong(t *testing.T, b Book, pages ...Page) []string {
	t.Helper()
	out := []string{}
	for _, p := range pages {
		if _, ok := taskOf(t, b, p); ok {
			out = append(out, p.Title)
		}
	}
	return out
}

func currentOf(t *testing.T, b Book, id string) Page {
	t.Helper()
	live, err := b.Live()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range live {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("article %s is not live", id)
	return Page{}
}

func (w carryWiki) neighbours() []Page { return append(slices.Clone(w.linked), w.lonely) }

// Saving an article without changing anything a reader of its neighbours reads (the title, the lesson, when it applies, the body, the
// rationale) is not new work for the articles that link to it: they keep their review. The hub itself is read again.
func TestSavingTheSameTextKeepsTheReviewOfTheLinkedArticles(t *testing.T) {
	releasing := "when releasing"
	paths := map[string]func(t *testing.T, w carryWiki){
		"classify to another scene": func(t *testing.T, w carryWiki) {
			if _, err := w.b.Classify(w.hub.ID, "rule", releasing); err != nil {
				t.Fatal(err)
			}
		},
		"classify to another kind": func(t *testing.T, w carryWiki) {
			if _, err := w.b.Classify(w.hub.ID, "howto", "when testing"); err != nil {
				t.Fatal(err)
			}
		},
		"ingest with another scene": func(t *testing.T, w carryWiki) {
			d := draft(w.src, w.hub.Title)
			d.ID, d.Scene = w.hub.ID, releasing
			if _, err := w.b.Ingest(d); err != nil {
				t.Fatal(err)
			}
		},
		"patch of the scene": func(t *testing.T, w carryWiki) {
			_, err := w.b.Patch(Patch{ID: w.hub.ID, Revision: w.hub.Revision, Sources: []string{w.src}, ChangeReason: "files under the other topic", Edits: []TextEdit{{Field: "scene", Before: "when testing", After: releasing}}})
			if err != nil {
				t.Fatal(err)
			}
		},
		"patch of the links": func(t *testing.T, w carryWiki) {
			related := []string{w.control.ID}
			if _, err := w.b.Patch(Patch{ID: w.hub.ID, Revision: w.hub.Revision, Sources: []string{w.src}, ChangeReason: "links to the control", Related: &related}); err != nil {
				t.Fatal(err)
			}
		},
		"person's edit of the scene on the Knowledge page": func(t *testing.T, w carryWiki) {
			_, _, err := w.b.Manage(Change{ID: w.hub.ID, Revision: w.hub.Revision, Action: "edit", Title: w.hub.Title, Lesson: w.hub.Lesson, AppliesTo: w.hub.AppliesTo, Body: w.hub.Body, Kind: "rule", Scene: releasing})
			if err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, save := range paths {
		t.Run(name, func(t *testing.T) {
			w := newCarryWiki(t)
			save(t, w)
			if got := pendingAmong(t, w.b, w.neighbours()...); len(got) != 0 {
				t.Fatalf("the articles that link to the hub are read again though no text of it changed: %v", got)
			}
			if got := pendingAmong(t, w.b, w.control); len(got) != 0 {
				t.Fatalf("an article that is not linked to it is not read again: %v", got)
			}
			task, ok := taskOf(t, w.b, currentOf(t, w.b, w.hub.ID))
			if !ok || task.Reasons[0] != "page-or-related-changed" {
				t.Fatalf("the article that was saved is read again, as before: %+v", task)
			}
			reviewNoChange(t, w.b, task)
			if got := pendingAmong(t, w.b, append(w.neighbours(), w.control, currentOf(t, w.b, w.hub.ID))...); len(got) != 0 {
				t.Fatalf("nothing is left after the hub is reviewed: %v", got)
			}
		})
	}
}

// A change to what the neighbours read still sends them back, one field at a time.
func TestChangingTheTextBringsTheLinkedArticlesBack(t *testing.T) {
	edits := map[string]TextEdit{
		"title":      {Field: "title", Before: "Hub rule", After: "Hub rule, reworded"},
		"lesson":     {Field: "lesson", Before: "model startup instructions", After: "the model startup instructions"},
		"applies_to": {Field: "applies_to", Before: "README installation", After: "the README installation"},
		"body":       {Field: "body", After: "A body the neighbours have not read."},
		"rationale":  {Field: "rationale", After: "Why the rule holds."},
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			w := newCarryWiki(t)
			if _, err := w.b.Patch(Patch{ID: w.hub.ID, Revision: w.hub.Revision, Sources: []string{w.src}, ChangeReason: "the text changed", Edits: []TextEdit{edit}}); err != nil {
				t.Fatal(err)
			}
			for _, p := range w.neighbours() {
				task, ok := taskOf(t, w.b, p)
				if !ok || task.Reasons[0] != "page-or-related-changed" {
					t.Fatalf("%s: an article that links to an article whose %s changed is read again: %+v", p.Title, name, task)
				}
			}
		})
	}
	t.Run("the text and the scene change together", func(t *testing.T) {
		w := newCarryWiki(t)
		_, err := w.b.Patch(Patch{ID: w.hub.ID, Revision: w.hub.Revision, Sources: []string{w.src}, ChangeReason: "the text and the scene", Edits: []TextEdit{{Field: "body", After: "New text."}, {Field: "scene", Before: "when testing", After: "when releasing"}}})
		if err != nil {
			t.Fatal(err)
		}
		if got := pendingAmong(t, w.b, w.neighbours()...); len(got) != 3 {
			t.Fatalf("a save that changes the text too is not carried: %v", got)
		}
	})
}

// What an article cites and what it watches are read by the articles around it too. A save that changes only them (not the text, not
// the scene) still sends the linked articles back to review, whichever way it comes in: a patch of the passages, an ingest that names
// the files to watch.
func TestChangingThePassagesOrTheWatchedFilesBringsTheLinkedArticlesBack(t *testing.T) {
	t.Run("the passages of a patch", func(t *testing.T) {
		w := newCarryWiki(t)
		body := "The hub holds when the model starts."
		if _, err := w.b.Patch(Patch{ID: w.hub.ID, Revision: w.hub.Revision, Sources: []string{w.src}, ChangeReason: "the text", Edits: []TextEdit{{Field: "body", After: body}}}); err != nil {
			t.Fatal(err)
		}
		settle(t, w.b)
		hub := currentOf(t, w.b, w.hub.ID)
		passages := []KnowledgePassage{{Role: "current", Quote: body, Conditions: "when the model starts", Reason: "the body says so"}}
		if _, err := w.b.Patch(Patch{ID: hub.ID, Revision: hub.Revision, Sources: []string{w.src}, ChangeReason: "the passage", Passages: &passages}); err != nil {
			t.Fatal(err)
		}
		if got := pendingAmong(t, w.b, w.neighbours()...); len(got) != 3 {
			t.Fatalf("a hub that now cites a passage is read again by the articles that link to it: %v", got)
		}
	})
	t.Run("the files an ingest watches", func(t *testing.T) {
		scope := t.TempDir()
		if err := os.WriteFile(filepath.Join(scope, "routing.txt"), []byte("tenant-one"), 0o600); err != nil {
			t.Fatal(err)
		}
		w := newCarryWikiAt(t, scope)
		d := draft(w.src, w.hub.Title)
		d.ID, d.Kind, d.Scene, d.Watch = w.hub.ID, "rule", "when testing", &[]string{"routing.txt"}
		if _, err := w.b.Ingest(d); err != nil {
			t.Fatal(err)
		}
		if got := currentOf(t, w.b, w.hub.ID); len(got.Premises) != 1 {
			t.Fatalf("precondition: the hub watches the file now: %+v", got.Premises)
		}
		if got := pendingAmong(t, w.b, w.neighbours()...); len(got) != 3 {
			t.Fatalf("a hub that now watches a file is read again by the articles that link to it: %v", got)
		}
	})
}

func TestAWithdrawnOrDeletedHubStillBringsTheLinkedArticlesBack(t *testing.T) {
	w := newCarryWiki(t)
	withdraw(t, w.b, w.src, w.hub)
	for _, p := range w.neighbours() {
		task, ok := taskOf(t, w.b, p)
		if !ok || task.Reasons[0] != "page-or-related-changed" || !slices.Contains(task.Reasons, "related-gone") {
			t.Fatalf("%s: an article that links to a withdrawn article is read again, with the reason its link is gone: %+v", p.Title, task)
		}
	}
	w = newCarryWiki(t)
	if _, _, err := w.b.Manage(Change{ID: w.hub.ID, Revision: w.hub.Revision, Action: "delete"}); err != nil {
		t.Fatal(err)
	}
	if got := pendingAmong(t, w.b, w.neighbours()...); len(got) != 3 {
		t.Fatalf("deleting the hub brings its neighbours back: %v", got)
	}
}

// A neighbour that was waiting before the save keeps waiting: carrying a record forward only keeps a review that was in force.
func TestACarryDoesNotSettleAnArticleThatWasWaiting(t *testing.T) {
	t.Run("it waited for a change of the hub's text", func(t *testing.T) {
		w := newCarryWiki(t)
		hub := w.hub
		if _, err := w.b.Patch(Patch{ID: hub.ID, Revision: hub.Revision, Sources: []string{w.src}, ChangeReason: "the text changed", Edits: []TextEdit{{Field: "body", After: "A new body."}}}); err != nil {
			t.Fatal(err)
		}
		if got := pendingAmong(t, w.b, w.neighbours()...); len(got) != 3 {
			t.Fatalf("they wait for the new text: %v", got)
		}
		if _, err := w.b.Classify(hub.ID, "rule", "when releasing"); err != nil {
			t.Fatal(err)
		}
		for _, p := range w.neighbours() {
			task, ok := taskOf(t, w.b, p)
			if !ok || task.Reasons[0] != "page-or-related-changed" {
				t.Fatalf("%s: moving the hub to another scene does not make the unread text read: %+v", p.Title, task)
			}
		}
	})
	t.Run("it was never reviewed", func(t *testing.T) {
		w := newCarryWiki(t)
		fresh := structureArticle(t, w.b, w.src, "Fresh link", "rule", "when testing", w.hub.ID)
		if _, err := w.b.Classify(w.hub.ID, "rule", "when releasing"); err != nil {
			t.Fatal(err)
		}
		task, ok := taskOf(t, w.b, fresh)
		if !ok || task.Reasons[0] != "unreviewed" {
			t.Fatalf("an article that was never reviewed is still unreviewed: %+v", task)
		}
	})
	t.Run("it was edited itself", func(t *testing.T) {
		w := newCarryWiki(t)
		edited := w.linked[0]
		if _, err := w.b.Patch(Patch{ID: edited.ID, Revision: edited.Revision, Sources: []string{w.src}, ChangeReason: "the text changed", Edits: []TextEdit{{Field: "body", After: "Its own new body."}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.b.Classify(w.hub.ID, "rule", "when releasing"); err != nil {
			t.Fatal(err)
		}
		task, ok := taskOf(t, w.b, currentOf(t, w.b, edited.ID))
		if !ok || task.Reasons[0] != "page-or-related-changed" {
			t.Fatalf("an article with its own new text still waits: %+v", task)
		}
		if got := pendingAmong(t, w.b, w.linked[1], w.lonely); len(got) != 0 {
			t.Fatalf("the other neighbours keep their review: %v", got)
		}
	})
}

// The record of a review that is carried forward keeps what it remembered: when it was made, and the structural reasons it settled.
func TestACarryKeepsTheStructureAndTheTimeOfTheRecord(t *testing.T) {
	w := newCarryWiki(t)
	read := func() map[string]map[string]any {
		dir, err := w.b.directory(false, "pages")
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, ".maintenance.json"))
		if err != nil {
			t.Fatal(err)
		}
		var records map[string]map[string]any
		if err := json.Unmarshal(data, &records); err != nil {
			t.Fatal(err)
		}
		return records
	}
	before := read()[w.lonely.ID]
	if !slices.Equal(stringsOf(before["structure"]), []string{"scene-alone"}) {
		t.Fatalf("the lonely article's review remembers scene-alone: %v", before)
	}
	if _, err := w.b.Classify(w.hub.ID, "rule", "when releasing"); err != nil {
		t.Fatal(err)
	}
	after := read()[w.lonely.ID]
	keys, err := w.b.MaintenanceKeys()
	if err != nil {
		t.Fatal(err)
	}
	if after["key"] != keys[w.lonely.ID].Key || after["key"] == before["key"] {
		t.Fatalf("the record is for the key the article has now: %v, was %v, now %s", after["key"], before["key"], keys[w.lonely.ID].Key)
	}
	for _, field := range []string{"at", "revision", "reason", "structure", "page_id"} {
		if before[field] == nil || fmt.Sprint(after[field]) != fmt.Sprint(before[field]) {
			t.Fatalf("%s of the record is kept as it was: %v, was %v", field, after[field], before[field])
		}
	}
	if got := pendingAmong(t, w.b, w.lonely); len(got) != 0 {
		t.Fatalf("the structural reason it settled is still settled: %v", got)
	}
}

// A record from before the structural reasons (no structure) and one from before the content keys (no basis_key, no content_key) are read as before.
func TestACarryWorksOnRecordsFromAnOlderVersion(t *testing.T) {
	for name, strip := range map[string][]string{
		"no structure":                   {"structure"},
		"no structure and no basis keys": {"structure", "basis_key", "content_key"},
	} {
		t.Run(name, func(t *testing.T) {
			// no article here has a structural reason, so a record that remembers none is still enough
			b, src := structureWiki(t)
			hub := structureArticle(t, b, src, "Hub rule", "rule", "when testing")
			linked := []Page{structureArticle(t, b, src, "Links to the hub one", "rule", "when testing", hub.ID), structureArticle(t, b, src, "Links to the hub two", "rule", "when testing", hub.ID)}
			settle(t, b)
			dir, err := b.directory(false, "pages")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, ".maintenance.json")
			data, _ := os.ReadFile(path)
			var records map[string]map[string]any
			if err := json.Unmarshal(data, &records); err != nil {
				t.Fatal(err)
			}
			for _, record := range records {
				for _, field := range strip {
					delete(record, field)
				}
			}
			data, _ = json.Marshal(records)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if got := pendingAmong(t, b, linked...); len(got) != 0 {
				t.Fatalf("an old record reads as reviewed: %v", got)
			}
			if _, err := b.Classify(hub.ID, "rule", "when releasing"); err != nil {
				t.Fatal(err)
			}
			if got := pendingAmong(t, b, linked...); len(got) != 0 {
				t.Fatalf("an old record is carried forward too: %v", got)
			}
			if _, err := b.Patch(Patch{ID: hub.ID, Revision: currentOf(t, b, hub.ID).Revision, Sources: []string{src}, ChangeReason: "the text changed", Edits: []TextEdit{{Field: "body", After: "A new body."}}}); err != nil {
				t.Fatal(err)
			}
			if got := pendingAmong(t, b, linked...); len(got) != 2 {
				t.Fatalf("and a change of the text still brings them back: %v", got)
			}
		})
	}
}

// The memory upgrade counts an article reviewed by the key of its review. The reviews of the neighbours are carried forward with the
// records, so the upgrade's progress does not go back when an article is filed under another scene.
func TestACarryKeepsTheProgressOfTheMemoryUpgrade(t *testing.T) {
	w := newCarryWiki(t)
	u, err := w.b.MemoryUpgrade()
	for rounds := 0; err == nil && u.Status != "complete" && rounds < 10; rounds++ {
		for _, task := range u.Tasks {
			reviewNoChange(t, w.b, task)
		}
		u, err = w.b.MemoryUpgrade()
	}
	if err != nil || u.Status != "complete" {
		t.Fatalf("the upgrade completes: %+v %v", u, err)
	}
	if _, err := w.b.Classify(w.hub.ID, "rule", "when releasing"); err != nil {
		t.Fatal(err)
	}
	// a new article reopens the upgrade, which then counts every review that still stands
	structureArticle(t, w.b, w.src, "Newcomer", "rule", "when testing")
	if err := w.b.RefreshMemoryUpgrade(); err != nil {
		t.Fatal(err)
	}
	u, err = w.b.MemoryUpgrade()
	if err != nil || u.Status != "upgrading" {
		t.Fatalf("the upgrade is open again: %+v %v", u, err)
	}
	pending := []string{}
	for _, task := range u.Tasks {
		pending = append(pending, task.Title)
	}
	slices.Sort(pending)
	if !slices.Equal(pending, []string{"Hub rule", "Newcomer"}) || u.Reviewed != u.Total-2 {
		t.Fatalf("only the hub, whose scene changed, and the newcomer come back for the upgrade: %v (reviewed %d of %d)", pending, u.Reviewed, u.Total)
	}
}
