package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// rereadFixture is a memory upgrade of one hub page and n spoke pages that name the hub in related, already prepared (query
// memory-upgrade). edit changes the hub's text after the batch was handed out, which changes the key of the hub and of every spoke.
type rereadFixture struct {
	b       notebook.Book
	receipt any
	hub     string
	source  string
	refs    map[string]string // page id -> the maintenance_ref the batch handed out
}

func newRereadFixture(t *testing.T, spokes int) *rereadFixture {
	t.Helper()
	repo, root, b := upgradeBatchFixture(t, 0)
	s, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: "Hub evidence", Content: "Keep linked pages in step.", Reference: "synthetic", Version: "1", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	body := "Hub body. Original sentence."
	hub, err := b.Ingest(notebook.Draft{Sources: []string{s.ID}, Title: "Hub rule", Lesson: "Hub lesson.", AppliesTo: "hub", Kind: "rule", Scene: "hubbing", Body: &body})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= spokes; i++ {
		pb := fmt.Sprintf("Spoke %d body.", i)
		if _, err := b.Ingest(notebook.Draft{Sources: []string{s.ID}, Title: fmt.Sprintf("Spoke rule %d", i), Lesson: fmt.Sprintf("Spoke lesson %d.", i), AppliesTo: "spoke", Kind: "rule", Scene: "hubbing", Body: &pb, Related: []string{hub.Page.ID}}); err != nil {
			t.Fatal(err)
		}
	}
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "reread", "cwd": repo, "prompt": "Check the routing implementation."})
	v, err := workCall(t, b, "prepare", map[string]any{"session_id": "reread", "turn_id": loadSession(root, "reread").TurnID, "query": "memory-upgrade"})
	if err != nil {
		t.Fatal(err)
	}
	f := &rereadFixture{b: b, receipt: v["receipt"], hub: hub.Page.ID, source: s.ID, refs: map[string]string{}}
	for _, raw := range v["memory_upgrade"].(map[string]any)["pages"].([]any) {
		p := raw.(map[string]any)
		f.refs[p["article"].(map[string]any)["id"].(string)] = p["maintenance_ref"].(string)
	}
	if len(f.refs) != spokes+1 {
		t.Fatalf("the batch holds the hub and %d spokes: %v", spokes, f.refs)
	}
	return f
}

// editHub changes the hub's body: the pages of the batch were read before, so each of them has to be read again.
func (f *rereadFixture) editHub(t *testing.T) {
	t.Helper()
	live, err := f.b.LiveWhere(func(p notebook.Page) bool { return p.ID == f.hub })
	if err != nil || len(live) != 1 {
		t.Fatal(live, err)
	}
	if _, err := f.b.Patch(notebook.Patch{ID: f.hub, Revision: live[0].Revision, Sources: []string{f.source}, ChangeReason: "Edit the hub.", Edits: []notebook.TextEdit{{Field: "body", Before: "Original sentence.", After: "Changed sentence."}}}); err != nil {
		t.Fatal(err)
	}
}

func (f *rereadFixture) record(t *testing.T, refs []string) map[string]any {
	t.Helper()
	items := []any{}
	for _, ref := range refs {
		items = append(items, map[string]any{"ref": ref, "reason": "Checked the article against its sources."})
	}
	r, err := workCall(t, f.b, "record", map[string]any{"receipt": f.receipt, "maintenance": items})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// recordResult records an observation only: no review of a page, so the reply carries what the receipt still holds.
func (f *rereadFixture) recordResult(t *testing.T, title string) map[string]any {
	t.Helper()
	r, err := workCall(t, f.b, "record", map[string]any{"receipt": f.receipt, "observations": []any{map[string]any{"kind": "test", "title": title, "content": "Checked the linked pages again."}}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *rereadFixture) oldRefs() []string {
	out := []string{}
	for _, ref := range f.refs {
		out = append(out, ref)
	}
	return out
}

// reviewRefs reads the refs a reply hands out in procedure_reviews, by page id, and fails when one has no way to read its article.
func reviewRefs(t *testing.T, r map[string]any) map[string]string {
	t.Helper()
	out := map[string]string{}
	reviews, _ := r["procedure_reviews"].([]any)
	for _, raw := range reviews {
		review := raw.(map[string]any)
		id, _ := review["page_id"].(string)
		ref, _ := review["ref"].(string)
		if review["article"] == nil && review["article_query"] == nil {
			t.Errorf("a review without its article or the query that reads it: %v", review)
		}
		out[id] = ref
	}
	return out
}

// A record whose reviews all went stale hands back a new ref for every one of them, not two, and says how many are left.
func TestARecordReturnsEveryArticleItMustReadAgain(t *testing.T) {
	f := newRereadFixture(t, 5)
	f.editHub(t)
	r := f.record(t, f.oldRefs())
	got := reviewRefs(t, r)
	if len(got) != 6 {
		t.Fatalf("every one of the six stale pages comes back with a new ref, got %d: %v", len(got), got)
	}
	for id, old := range f.refs {
		if got[id] == "" || got[id] == old {
			t.Errorf("page %s has no new ref (old %s, reply %q)", id, old, got[id])
		}
	}
	if r["review_complete"] != false {
		t.Errorf("six reviews wait: review_complete is false, got %v", r["review_complete"])
	}
	if next, _ := r["next_action"].(string); !strings.HasPrefix(next, "6 left: ") {
		t.Errorf("next_action starts with how many are left: %q", next)
	}
	refs := []string{}
	for _, ref := range got {
		refs = append(refs, ref)
	}
	done := f.record(t, refs)
	if done["complete"] != true || done["review_complete"] != true {
		t.Fatalf("the new refs record all six reviews: %v", done)
	}
	if progress, err := f.b.MemoryUpgrade(); err != nil || progress.Reviewed != 6 {
		t.Fatalf("the upgrade holds the six reviews: %d, %v", progress.Reviewed, err)
	}
}

// A record that sends only some of the new refs does not say the reviews are complete while the others are still to read again.
func TestARecordOfSomeNewRefsKeepsTheRestOpen(t *testing.T) {
	f := newRereadFixture(t, 5)
	f.editHub(t)
	first := reviewRefs(t, f.record(t, f.oldRefs()))
	ids := []string{}
	for id := range first {
		ids = append(ids, id)
	}
	partial := f.record(t, []string{first[ids[0]], first[ids[1]]})
	if partial["review_complete"] != false {
		t.Fatalf("four pages are still to read again: review_complete is false, got %v", partial["review_complete"])
	}
	if next, _ := partial["next_action"].(string); !strings.HasPrefix(next, "4 left: ") {
		t.Errorf("next_action starts with how many are left: %q", next)
	}
	left := reviewRefs(t, partial)
	if len(left) != 4 || left[ids[0]] != "" || left[ids[1]] != "" {
		t.Fatalf("the reply lists the four pages that are left, and not the two just recorded: %v", left)
	}
	rest := []string{}
	for _, ref := range left {
		rest = append(rest, ref)
	}
	done := f.record(t, rest)
	if done["review_complete"] != true || done["complete"] != true {
		t.Fatalf("the last four reviews end the list: %v", done)
	}
	if next, _ := done["next_action"].(string); strings.Contains(next, " left: ") {
		t.Errorf("nothing is left to read again: %q", next)
	}
}

// Negative example: reviews that did not go stale add no list and no sentence.
func TestARecordOfCurrentReviewsAddsNoRereadList(t *testing.T) {
	f := newRereadFixture(t, 2)
	r := f.record(t, f.oldRefs())
	if r["complete"] != true || r["review_complete"] != true || r["procedure_reviews"] != nil {
		t.Fatalf("current reviews record as they did: %v", r)
	}
	if next, _ := r["next_action"].(string); strings.Contains(next, " left: ") {
		t.Errorf("no sentence about reviews left: %q", next)
	}
}

// A page refused as stale and then recorded with its new ref is settled: a later record of a result does not list it again, and
// review_complete does not go back to false. Some of the six are recorded first, then the rest.
func TestAReviewRecordedWithTheNewRefLeavesTheListForGood(t *testing.T) {
	f := newRereadFixture(t, 5)
	f.editHub(t)
	first := reviewRefs(t, f.record(t, f.oldRefs()))
	if len(first) != 6 {
		t.Fatalf("the six stale pages come back with new refs: %v", first)
	}
	ids := []string{}
	for id := range first {
		ids = append(ids, id)
	}
	if partial := f.record(t, []string{first[ids[0]], first[ids[1]]}); partial["review_complete"] != false {
		t.Fatalf("four pages are still to read again: %v", partial)
	}
	later := f.recordResult(t, "Result after two reviews")
	left := reviewRefs(t, later)
	if len(left) != 4 || left[ids[0]] != "" || left[ids[1]] != "" {
		t.Fatalf("a later record lists the four pages that are left and not the two recorded: %v", left)
	}
	if next, _ := later["next_action"].(string); !strings.HasPrefix(next, "4 left: ") || later["review_complete"] != false {
		t.Errorf("four are left: %q, review_complete %v", next, later["review_complete"])
	}
	rest := []string{}
	for _, ref := range left {
		rest = append(rest, ref)
	}
	if done := f.record(t, rest); done["review_complete"] != true {
		t.Fatalf("the last four end the list: %v", done)
	}
	after := f.recordResult(t, "Result after all six reviews")
	if list, _ := after["procedure_reviews"].([]any); len(list) != 0 {
		t.Fatalf("a page whose review is recorded does not come back: %v", after)
	}
	if next, _ := after["next_action"].(string); strings.Contains(next, " left: ") || after["review_complete"] == false {
		t.Errorf("nothing is left to read again: %q, review_complete %v", next, after["review_complete"])
	}
}

// The pages left to read again are checked for a review still to record by working out the maintenance once for all of them, not once
// for every two: the cost of a record does not grow with the number of pages that are left. The test counts how many times the record
// asks for the maintenance of the pages (maintenanceOfPages), for three pages and for six.
func TestTheMaintenanceIsWorkedOutOnceForTheArticlesLeftToReadAgain(t *testing.T) {
	asked := func(spokes int) (asks, stale int) {
		f := newRereadFixture(t, spokes)
		f.editHub(t)
		original := maintenanceOfPages
		maintenanceOfPages = func(book notebook.Book, ids []string) ([]notebook.MaintenanceTask, error) {
			asks++
			return original(book, ids)
		}
		defer func() { maintenanceOfPages = original }()
		r := f.record(t, f.oldRefs())
		return asks, len(reviewRefs(t, r))
	}
	for _, spokes := range []int{2, 5, 9} {
		asks, stale := asked(spokes)
		if stale != spokes+1 {
			t.Fatalf("every page of the batch is stale and comes back with a new ref: %d of %d", stale, spokes+1)
		}
		if asks != 1 {
			t.Errorf("%d pages are left to read again and the maintenance was worked out %d times for them, not once", spokes+1, asks)
		}
	}
}
