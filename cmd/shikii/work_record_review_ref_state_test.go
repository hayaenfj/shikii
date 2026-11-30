package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// The maintenance_ref of a wiki patch or wiki classify reply (review:<id>@<revision>:<key>) records the review of the article it saved. It
// must not make the agent's review cover what the agent never read: a page the article links to that another work changed after the batch
// was handed out, or evidence that came after it. So a work takes such a ref only for an article it was handed itself (the batch's ref),
// and only while nothing but the article's own revision differs from what it was handed.

// linkedBatch is a batch of two articles in which the first one links to the second.
type linkedBatch struct {
	*editedBatch
	a, linked string // the article that links, and the article it links to
}

func newLinkedBatch(t *testing.T) *linkedBatch { return newLinkedBatchOf(t, false) }

// newLinkedBatchOf is a batch of two articles in which the first links to the second, and the second links back when mutual is true.
func newLinkedBatchOf(t *testing.T, mutual bool) *linkedBatch {
	t.Helper()
	repo, root, b := upgradeBatchFixture(t, 2)
	keys, err := b.MaintenanceKeys()
	if err != nil || len(keys) != 2 {
		t.Fatalf("two articles: %d, %v", len(keys), err)
	}
	ids := []string{}
	for id := range keys {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	a, linked := ids[0], ids[1]
	v, err := improvementCall(t, b, map[string]any{"operation": "query", "query": "lesson:" + a})
	if err != nil {
		t.Fatal(err)
	}
	source := loopObject(t, anyList(loopObject(t, anyList(loopObject(t, v)["lessons"])[0])["sources"])[0])["id"].(string)
	if _, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": map[string]any{"id": a, "revision": keys[a].Revision, "sources": []string{source}, "change_reason": "Link the second article.", "related": []string{linked}}}); err != nil {
		t.Fatal(err)
	}
	if mutual {
		if _, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": map[string]any{"id": linked, "revision": keys[linked].Revision, "sources": []string{source}, "change_reason": "Link the first article.", "related": []string{a}}}); err != nil {
			t.Fatal(err)
		}
	}
	reply, bundle, bids, refs := upgradeBundle(t, repo, root, b, "linked")
	f := &editedBatch{b: b, reply: reply, ids: bids, refs: refs, revs: map[string]string{}, source: source}
	for _, raw := range bundle["pages"].([]any) {
		article := loopObject(t, loopObject(t, raw)["article"])
		id, _ := article["id"].(string)
		f.revs[id], _ = article["revision"].(string)
	}
	if len(f.ids) != 2 || f.revs[a] == "" || refs[a] == "" {
		t.Fatalf("both articles are in the batch: %v %v", f.ids, f.revs)
	}
	return &linkedBatch{editedBatch: f, a: a, linked: linked}
}

func (f *linkedBatch) pending(t *testing.T, id string) int {
	t.Helper()
	tasks, err := f.b.PendingForPages([]string{id})
	if err != nil {
		t.Fatal(err)
	}
	return len(tasks)
}

// Negative: the agent read the batch (an article and the article it links to), another work then rewrote the linked article, and the agent
// fixed its own article from what it had read. The ref of the patch reply was made after the other work's change, so it names the new
// state of the linked article; it must not record a review of what the agent never read. The record is refused, the article is handed
// back with a new ref to read it again, and that ref records it.
func TestThePatchRefDoesNotReviewALinkedArticleThatChangedAfterTheBatch(t *testing.T) {
	f := newLinkedBatch(t)
	f.edit(t, f.linked, f.revs[f.linked], "Keep the workflow compact; another work rewrote this one") // its reply is never seen
	edited, _ := f.edit(t, f.a, f.revs[f.a], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	if !strings.HasPrefix(ref, "review:") {
		t.Fatalf("the patch reply carries a maintenance_ref: %q", ref)
	}
	r := f.record(t, reasons(ref))
	if len(refusedMaintenance(r)) == 0 || r["review_complete"] != false {
		t.Fatalf("the ref of the patch reply is refused: the linked article changed after the agent read the batch: %v", r)
	}
	if f.pending(t, f.a) != 1 {
		t.Fatalf("the article is not marked as reviewed")
	}
	fresh := reviewRefs(t, r)
	if fresh[f.a] == "" || fresh[f.a] == ref {
		t.Fatalf("the refusal hands back a new ref to read the article again: %v", fresh)
	}
	if done := f.record(t, reasons(fresh[f.a])); done["review_complete"] != true || len(refusedMaintenance(done)) != 0 {
		t.Fatalf("the new ref records the review once the article is read again: %v", done)
	}
	if f.pending(t, f.a) != 0 {
		t.Fatalf("the article is reviewed by the new ref")
	}
}

// Negative: a patch ref for an article this work was never handed (a new article, or one outside its batch) is refused, and the refusal
// says what to use. The article is handed back to be read, with its own new ref.
func TestThePatchRefOfAnArticleTheWorkWasNotHandedIsRefused(t *testing.T) {
	f := newEditedBatch(t, 1)
	late := loopPage(t, f.b, f.source, map[string]any{"title": "Late rule"})
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": late.ID, "revision": late.Revision, "sources": []string{f.source}, "change_reason": "Check the lesson.", "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact and checked"}}}})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	if !strings.HasPrefix(ref, "review:") {
		t.Fatalf("the patch reply carries a maintenance_ref for the new article: %q", ref)
	}
	r := f.record(t, reasons(ref))
	errs := refusedMaintenance(r)
	if len(errs) != 1 || !strings.Contains(errs[0], "not handed") || !strings.Contains(errs[0], "procedure_reviews") {
		t.Fatalf("the ref of an article the work was not handed is refused, and the refusal says where its ref is: %v", errs)
	}
	if tasks, err := f.b.PendingForPages([]string{late.ID}); err != nil || len(tasks) != 1 {
		t.Fatalf("the article is not marked as reviewed: %d, %v", len(tasks), err)
	}
	if reviewRefs(t, r)[late.ID] == "" {
		t.Fatalf("the article comes back with its own ref in procedure_reviews: %v", r["procedure_reviews"])
	}
}

// Positive: an article that only the agent changed is recorded by the ref of its own patch, in one call: when the patch changes its links
// (the article links to an article it did not link to, one the agent chose), and when it is patched twice.
func TestThePatchRefOfAnArticleOnlyTheAgentChangedIsRecordedAtOnce(t *testing.T) {
	f := newEditedBatch(t, 2)
	a, other := f.ids[0], f.ids[1]
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": a, "revision": f.revs[a], "sources": []string{f.source}, "change_reason": "Link the other article.", "related": []string{other}}})
	if err != nil {
		t.Fatal(err)
	}
	reply := loopObject(t, v)
	ref, _ := reply["maintenance_ref"].(string)
	if r := f.record(t, reasons(ref)); r["complete"] != true || r["review_complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the link the agent added is its own change: %v", r)
	}

	g := newEditedBatch(t, 1)
	first, saved := g.edit(t, g.ids[0], g.revs[g.ids[0]], "Keep the workflow compact and checked")
	if ref, _ := first["maintenance_ref"].(string); ref == "" {
		t.Fatalf("the first patch carries a ref: %v", first)
	}
	second, _ := g.edit(t, g.ids[0], saved, "Keep the workflow compact and checked twice")
	ref2, _ := second["maintenance_ref"].(string)
	if r := g.record(t, reasons(ref2)); r["complete"] != true || r["review_complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the ref of the second patch records the article: %v", r)
	}
}

// The reply of a patch holds the ref of the revision it saved. When another work saves the same article between the save and the working
// out of the ref, the ref would name that other work's revision, which the reply does not hold: the reply carries no ref then.
func TestThePatchReplyCarriesNoRefForARevisionItDoesNotHold(t *testing.T) {
	f := newEditedBatch(t, 1)
	id := f.ids[0]
	t.Cleanup(func() { beforeReviewRef = func() {} })
	beforeReviewRef = func() {
		beforeReviewRef = func() {}
		current, err := f.b.Query("lesson:" + id)
		if err != nil || len(current.Lessons) != 1 {
			t.Errorf("read the article: %v", err)
			return
		}
		if _, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": id, "revision": current.Lessons[0].Revision, "sources": []string{f.source}, "change_reason": "Another work.", "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact and checked", "after": "Keep the workflow compact and checked by another work"}}}}); err != nil {
			t.Errorf("another work saves the article: %v", err)
		}
	}
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": id, "revision": f.revs[id], "sources": []string{f.source}, "change_reason": "Check the lesson.", "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact and checked"}}}})
	if err != nil {
		t.Fatal(err)
	}
	reply := loopObject(t, v)
	saved := loopObject(t, reply["page"])["revision"].(string)
	current, err := f.b.Query("lesson:" + id)
	if err != nil || len(current.Lessons) != 1 || current.Lessons[0].Revision == saved {
		t.Fatalf("precondition: another work saved the article after the patch: %v", err)
	}
	if ref, _ := reply["maintenance_ref"].(string); ref != "" {
		t.Fatalf("the reply holds revision %s and carries a ref of another revision: %s", saved, ref)
	}
}

// Positive control for the one above: with nothing saved in between, the reply carries the ref of the revision it holds.
func TestThePatchReplyCarriesTheRefOfTheRevisionItHolds(t *testing.T) {
	f := newEditedBatch(t, 1)
	reply, saved := f.edit(t, f.ids[0], f.revs[f.ids[0]], "Keep the workflow compact and checked")
	ref, _ := reply["maintenance_ref"].(string)
	parsed, ok := notebook.ParseReviewRef(ref)
	if !ok || parsed.PageID != f.ids[0] || parsed.Revision != saved {
		t.Fatalf("the ref names the saved revision %s: %q", saved, ref)
	}
}
