package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// An agent that reviews a batch of the memory upgrade often files one article of it first (wiki classify, or wiki patch with related
// alone) and then records the review of the others with the refs the batch gave. The key of a review covers the revision of every page
// linked with the article, so the filing of one article made the batch ref of its neighbour stale, though a save that changes only the
// scene, kind, links, reason of the change or sources leaves a recorded review of the neighbour in force (the 0.46.1 carry). A ref of the
// batch is now taken at the key the article has when nothing but such a filing happened since the batch was handed out. Anything else
// is refused as before, and the article is handed back with a new ref.

// keyOf is the key the article has now.
func (f *editedBatch) keyOf(t *testing.T, id string) string {
	t.Helper()
	keys, err := f.b.MaintenanceKeys()
	if err != nil || keys[id].Key == "" {
		t.Fatalf("the key of %s: %v", id, err)
	}
	return keys[id].Key
}

// classify files the article (its kind and scene), the save that changes nothing the neighbours read, and returns the ref of its reply.
func (f *editedBatch) classify(t *testing.T, id string) string {
	t.Helper()
	v, err := improvementCall(t, f.b, map[string]any{"operation": "classify", "id": id, "kind": "rule", "scene": "when checking edits"})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	if ref == "" {
		t.Fatalf("the reply of classify carries a maintenance_ref: %v", v)
	}
	return ref
}

// relate saves the related list of the article alone and returns the ref of its reply.
func (f *editedBatch) relate(t *testing.T, id string, related []string) string {
	t.Helper()
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": id, "revision": currentPage(t, f.b, id).Revision, "sources": []string{f.source}, "change_reason": "Mend the links.", "related": related}})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	if ref == "" {
		t.Fatalf("the reply of the patch carries a maintenance_ref: %v", v)
	}
	return ref
}

// recordedTogether checks that one record takes the ref of the filed article and the ref the batch gave for its neighbour, and that both
// reviews are in the wiki.
func (f *editedBatch) recordedTogether(t *testing.T, filed, filedRef, neighbour string) {
	t.Helper()
	r := f.record(t, reasons(filedRef, f.refs[neighbour]))
	if errs := refusedMaintenance(r); len(errs) != 0 || r["complete"] != true || r["review_complete"] != true {
		t.Fatalf("the ref of the batch is taken after the neighbour was only filed: %v", r)
	}
	for _, id := range []string{filed, neighbour} {
		if tasks, err := f.b.PendingForPages([]string{id}); err != nil || len(tasks) != 0 {
			t.Fatalf("the review of %s is recorded: %d, %v", id, len(tasks), err)
		}
	}
	if progress, err := f.b.MemoryUpgrade(); err != nil || progress.Reviewed != 2 {
		t.Fatalf("both reviews are in the upgrade: %d, %v", progress.Reviewed, err)
	}
}

// refusedAndHandedBack checks that the ref the batch gave is refused, that the article is not marked reviewed, and that the new ref the
// refusal hands back records it.
func (f *editedBatch) refusedAndHandedBack(t *testing.T, id string, others ...string) {
	t.Helper()
	r := f.record(t, reasons(append([]string{f.refs[id]}, others...)...))
	if len(refusedMaintenance(r)) == 0 || r["review_complete"] != false {
		t.Fatalf("the ref of the batch is refused: %v", r)
	}
	if tasks, err := f.b.PendingForPages([]string{id}); err != nil || len(tasks) != 1 {
		t.Fatalf("the article is not marked as reviewed: %d, %v", len(tasks), err)
	}
	fresh := reviewRefs(t, r)
	if fresh[id] == "" || fresh[id] == f.refs[id] {
		t.Fatalf("the refusal hands back a new ref in procedure_reviews: %v", fresh)
	}
	if done := f.record(t, reasons(fresh[id])); done["review_complete"] != true || len(refusedMaintenance(done)) != 0 {
		t.Fatalf("the new ref records the review: %v", done)
	}
}

// Positive: the article it links to was filed (its kind and scene) after the batch was handed out. The ref of the batch for the linked
// article is recorded, with the ref of the classify reply for the filed one.
func TestTheBatchRefIsTakenAfterTheLinkedArticleWasOnlyFiled(t *testing.T) {
	f := newLinkedBatch(t) // f.a links to f.linked
	before := f.keyOf(t, f.linked)
	ref := f.classify(t, f.a)
	if f.keyOf(t, f.linked) == before {
		t.Fatalf("precondition: filing the article changes the key of the article linked with it")
	}
	f.recordedTogether(t, f.a, ref, f.linked)
}

// Positive: the same when the article that links to it was filed.
func TestTheBatchRefIsTakenAfterTheArticleThatLinksToItWasOnlyFiled(t *testing.T) {
	f := newLinkedBatch(t) // f.a links to f.linked
	before := f.keyOf(t, f.a)
	ref := f.classify(t, f.linked)
	if f.keyOf(t, f.a) == before {
		t.Fatalf("precondition: filing the article changes the key of the article that links to it")
	}
	f.recordedTogether(t, f.linked, ref, f.a)
}

// Positive: a save of the related list alone (the links taken out, with the other article linking back or not, and a link put in).
func TestTheBatchRefIsTakenAfterTheLinkedArticleOnlyChangedItsLinks(t *testing.T) {
	for _, mutual := range []bool{false, true} {
		t.Run(fmt.Sprintf("links taken out, mutual=%v", mutual), func(t *testing.T) {
			f := newLinkedBatchOf(t, mutual)
			before := f.keyOf(t, f.linked)
			ref, _ := f.unlinkRelated(t, f.a, "The agent drops its link.")["maintenance_ref"].(string)
			if f.keyOf(t, f.linked) == before {
				t.Fatalf("precondition: the save changes the key of the article it linked to")
			}
			f.recordedTogether(t, f.a, ref, f.linked)
		})
	}
	t.Run("link put in", func(t *testing.T) {
		f := newEditedBatch(t, 2)
		a, other := f.ids[0], f.ids[1]
		before := f.keyOf(t, other)
		ref := f.relate(t, a, []string{other})
		if f.keyOf(t, other) == before {
			t.Fatalf("precondition: the link changes the key of the article it points to")
		}
		f.recordedTogether(t, a, ref, other)
	})
}

// Positive: the linked article was filed more than once (its scene, then its links, then its scene again): every save changed only what
// the neighbours do not read, so the ref of the batch still records.
func TestTheBatchRefIsTakenAfterTheLinkedArticleWasFiledSeveralTimes(t *testing.T) {
	f := newLinkedBatch(t) // f.a links to f.linked
	f.classify(t, f.a)
	f.relate(t, f.a, []string{})
	f.relate(t, f.a, []string{f.linked})
	v, err := improvementCall(t, f.b, map[string]any{"operation": "classify", "id": f.a, "kind": "howto", "scene": "when mending links"})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	f.recordedTogether(t, f.a, ref, f.linked)
}

// Negative: the linked article's text changed (a patch of its lesson). The ref of the batch is refused, the reply hands back a new ref for
// the article, and that ref records it. A scene saved before the text change does not make the text change a filing.
func TestTheBatchRefIsRefusedAfterTheLinkedArticleTextChanged(t *testing.T) {
	f := newLinkedBatch(t)
	f.edit(t, f.a, f.revs[f.a], "Keep the workflow compact and checked")
	f.refusedAndHandedBack(t, f.linked)

	g := newLinkedBatch(t)
	g.classify(t, g.a)
	g.edit(t, g.a, currentPage(t, g.b, g.a).Revision, "Keep the workflow compact and checked")
	g.refusedAndHandedBack(t, g.linked)
}

// Negative: one save that puts a link in and changes the lesson is not a filing.
func TestTheBatchRefIsRefusedWhenOneSaveFiledAndRewroteTheLinkedArticle(t *testing.T) {
	f := newEditedBatch(t, 2)
	a, other := f.ids[0], f.ids[1]
	if _, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": a, "revision": f.revs[a], "sources": []string{f.source}, "change_reason": "Link and reword.", "related": []string{other}, "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact and checked"}}}}); err != nil {
		t.Fatal(err)
	}
	f.refusedAndHandedBack(t, other)
}

// Negative: the article itself changed after the batch was handed out. Its old ref is refused though its neighbour was only filed.
func TestTheBatchRefIsRefusedAfterTheArticleItselfChanged(t *testing.T) {
	f := newLinkedBatch(t)
	f.classify(t, f.a)
	f.edit(t, f.linked, f.revs[f.linked], "Keep the workflow compact; another work rewrote this one")
	f.refusedAndHandedBack(t, f.linked)
}

// Negative: evidence of the article that came after the batch was handed out (delivery assessments), with its neighbour filed in the
// same time. The review would cover what the agent never read.
func TestTheBatchRefIsRefusedAfterTheArticleGotNewEvidence(t *testing.T) {
	f := newLinkedBatch(t)
	f.classify(t, f.a)
	addUnusedEvidence(t, f.b, currentPage(t, f.b, f.linked), 2)
	f.refusedAndHandedBack(t, f.linked)
}

// Negative: another article that is new links to the article after the batch was handed out (a new neighbour nobody read), with its
// other neighbour filed. The new article is saved with its link. One created without the link and linked by a later save is a filing of
// links, here as for a recorded review since 0.46.1, and is not refused.
func TestTheBatchRefIsRefusedAfterANewArticleLinkedToIt(t *testing.T) {
	f := newLinkedBatch(t)
	f.classify(t, f.a)
	loopPage(t, f.b, f.source, map[string]any{"title": "Late rule", "related": []string{f.linked}})
	f.refusedAndHandedBack(t, f.linked)
}

// Negative: the linked article was withdrawn after the batch was handed out.
func TestTheBatchRefIsRefusedAfterTheLinkedArticleWasWithdrawn(t *testing.T) {
	f := newLinkedBatch(t)
	if _, _, err := f.b.Withdraw(notebook.Withdrawal{ID: f.a, Revision: f.revs[f.a], Sources: []string{f.source}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	f.refusedAndHandedBack(t, f.linked)
}

// Negative: a ref a work kept no surroundings for (saved before they were kept) cannot show that nothing else changed, so it stays as it
// was handed out even when a linked article was filed.
func TestAFiledReviewKeepsTheKeyOfARefWithoutSurroundings(t *testing.T) {
	f := newLinkedBatch(t)
	f.classify(t, f.a)
	keys, err := f.b.MaintenanceKeys()
	if err != nil {
		t.Fatal(err)
	}
	handed := workMaintenanceRef{MaintenanceReview: notebook.MaintenanceReview{PageID: f.linked, Revision: f.revs[f.linked], Key: "0123456789abcdef"}}
	if got := filedReview(f.b, handed.MaintenanceReview, nil, keys); got.Key != handed.Key {
		t.Fatalf("a ref that kept no surroundings keeps its key: %v", got)
	}
}

// The ref of a patch or a classify reply is taken, too, when the pages linked with the article were only filed again since the batch was
// handed out: the agent files one article of the batch, then files or fixes the next, and records the reply ref of the next. (The reply ref
// of the first article names a key that the second save changed, so it is not current any more and is handed back as before.)

// classifiedRef files the article (kind rule and the scene) and returns the ref of the reply of classify.
func (f *editedBatch) classifiedRef(t *testing.T, id, scene string) string {
	t.Helper()
	v, err := improvementCall(t, f.b, map[string]any{"operation": "classify", "id": id, "kind": "rule", "scene": scene})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	if ref == "" {
		t.Fatalf("the reply of classify carries a maintenance_ref: %v", v)
	}
	return ref
}

// replyRefRecorded checks that the ref of a reply records the article at once, and that the review is in the wiki.
func (f *editedBatch) replyRefRecorded(t *testing.T, id, ref string) {
	t.Helper()
	r := f.record(t, reasons(ref))
	if errs := refusedMaintenance(r); len(errs) != 0 || r["review_complete"] != true {
		t.Fatalf("the reply ref is taken after the linked article was only filed: %v", r)
	}
	if tasks, err := f.b.PendingForPages([]string{id}); err != nil || len(tasks) != 0 {
		t.Fatalf("the review of the article is recorded: %d, %v", len(tasks), err)
	}
}

// Positive: the article it links to is filed, then the article itself is filed.
func TestTheClassifyRefIsTakenAfterTheLinkedArticleWasOnlyFiled(t *testing.T) {
	f := newLinkedBatch(t) // f.a links to f.linked
	f.classifiedRef(t, f.a, "when checking edits")
	ref := f.classifiedRef(t, f.linked, "when mending links")
	f.replyRefRecorded(t, f.linked, ref)
}

// Positive: the linked article is filed, then the article itself is fixed (its lesson).
func TestThePatchRefIsTakenAfterTheLinkedArticleWasOnlyFiled(t *testing.T) {
	f := newLinkedBatch(t)
	f.classifiedRef(t, f.a, "when checking edits")
	edited, _ := f.edit(t, f.linked, f.revs[f.linked], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.replyRefRecorded(t, f.linked, ref)
}

// Negative: the linked article's lesson is changed, then the article is filed. The agent has not read that text: the ref is refused, and the
// reply hands back a new ref that records it.
func TestTheClassifyRefIsRefusedAfterTheLinkedArticleTextChanged(t *testing.T) {
	f := newLinkedBatch(t)
	f.edit(t, f.a, f.revs[f.a], "Keep the workflow compact and checked")
	ref := f.classifiedRef(t, f.linked, "when mending links")
	f.refusedAndRecordedByTheNewRef(t, f.linked, ref)
}

// Negative: the linked article was only filed, but the article got new delivery evidence after the batch was handed out. The review would
// cover what the agent never read, as for the ref of the batch.
func TestThePatchRefIsRefusedAfterTheArticleGotNewEvidenceWhileTheLinkedArticleWasFiled(t *testing.T) {
	f := newLinkedBatch(t)
	f.classifiedRef(t, f.a, "when checking edits")
	addUnusedEvidence(t, f.b, currentPage(t, f.b, f.linked), 2)
	edited, _ := f.edit(t, f.linked, f.revs[f.linked], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.refusedAndRecordedByTheNewRef(t, f.linked, ref)
}

// Negative: the linked article was only filed, but a file the article watches changed after the batch was handed out.
func TestThePatchRefIsRefusedAfterAWatchedFileChangedWhileTheLinkedArticleWasFiled(t *testing.T) {
	repo, root, b := upgradeBatchFixture(t, 0)
	captured, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: "Watched behavior", Content: "Keep the rule in step with the file it watches.", Reference: "synthetic", Version: "1", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	source := captured.ID
	path := filepath.Join(b.Scope, "behavior.txt")
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := loopPage(t, b, source, map[string]any{"title": "Upgrade rule 01"})
	loopPage(t, b, source, map[string]any{"title": "Upgrade rule 02", "watch": []string{"behavior.txt"}, "related": []string{a.ID}})
	f := editedBatchOf(t, repo, root, b, 2)
	linked := f.ids[0]
	if linked == a.ID {
		linked = f.ids[1]
	}
	f.classifiedRef(t, a.ID, "when checking edits")
	if err := os.WriteFile(path, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	edited, _ := f.edit(t, linked, f.revs[linked], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.refusedAndRecordedByTheNewRef(t, linked, ref)
}

// The ref of a patch or classify reply names the key its article had when the reply was made. A save of an article that is linked with it
// afterwards (the next article of the batch is filed) changes that key, though the article is the revision the ref names. The ref is
// taken at the key the article has now when nothing but such filing happened since the batch was handed out; anything else is refused as
// before.

// Positive: the agent files the first article and keeps the ref of its reply, then files the article it links to, and sends both refs in one
// record. The first ref went stale when the second article was saved.
func TestTheClassifyRefOfTheArticleFiledFirstIsTakenAfterItsLinkedArticleWasFiled(t *testing.T) {
	f := newLinkedBatch(t) // f.a links to f.linked
	first := f.classifiedRef(t, f.a, "when checking edits")
	second := f.classifiedRef(t, f.linked, "when mending links")
	r := f.record(t, reasons(first, second))
	if errs := refusedMaintenance(r); len(errs) != 0 || r["complete"] != true || r["review_complete"] != true {
		t.Fatalf("both refs are taken: the second save only filed the article the first was linked with: %v", r)
	}
	for _, id := range []string{f.a, f.linked} {
		if tasks, err := f.b.PendingForPages([]string{id}); err != nil || len(tasks) != 0 {
			t.Fatalf("the review of %s is recorded: %d, %v", id, len(tasks), err)
		}
	}
	if progress, err := f.b.MemoryUpgrade(); err != nil || progress.Reviewed != 2 {
		t.Fatalf("both reviews are in the upgrade: %d, %v", progress.Reviewed, err)
	}
}

// Negative: the article it links to is then rewritten (its lesson), not filed. The agent never read that text, so the first ref is
// refused, and the reply hands back a new ref that records it.
func TestTheClassifyRefOfTheArticleFiledFirstIsRefusedAfterItsLinkedArticleWasRewritten(t *testing.T) {
	f := newLinkedBatch(t)
	first := f.classifiedRef(t, f.a, "when checking edits")
	f.edit(t, f.linked, f.revs[f.linked], "Keep the workflow compact and checked")
	f.refusedAndRecordedByTheNewRef(t, f.a, first)
}

// Negative: the article itself is saved again after the ref was made. The ref names the revision before that, so it is refused.
func TestTheClassifyRefIsRefusedAfterTheArticleItselfWasSavedAgain(t *testing.T) {
	f := newLinkedBatch(t)
	first := f.classifiedRef(t, f.a, "when checking edits")
	f.edit(t, f.a, currentPage(t, f.b, f.a).Revision, "Keep the workflow compact and checked")
	f.refusedAndRecordedByTheNewRef(t, f.a, first)
}

// Negative: the same, while the article it links to was only filed too (so the key differs for a reason the work could take, and only the
// revision of the article tells the ref apart).
func TestTheClassifyRefIsRefusedAfterTheArticleItselfWasSavedAgainAndItsLinkedArticleFiled(t *testing.T) {
	f := newLinkedBatch(t)
	first := f.classifiedRef(t, f.a, "when checking edits")
	f.classifiedRef(t, f.linked, "when mending links")
	f.edit(t, f.a, currentPage(t, f.b, f.a).Revision, "Keep the workflow compact and checked")
	f.refusedAndRecordedByTheNewRef(t, f.a, first)
}

// Negative: the ref of an article this work was never handed, at the revision it names but a stale key (the article it links to was filed
// after the ref was made), is refused as not handed: nothing is changed to the key it has now.
func TestTheStaleKeyOfARefOfAnArticleTheWorkWasNotHandedIsRefused(t *testing.T) {
	f := newLinkedBatch(t) // f.a is in the batch
	late := loopPage(t, f.b, f.source, map[string]any{"title": "Late rule", "related": []string{f.a}})
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": late.ID, "revision": late.Revision, "sources": []string{f.source}, "change_reason": "Check the lesson.", "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact and checked"}}}})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	before := f.keyOf(t, late.ID)
	f.classifiedRef(t, f.a, "when checking edits") // the article that Late rule links to is filed: its key changes, its revision does not
	if f.keyOf(t, late.ID) == before {
		t.Fatalf("precondition: the key of the late article changed")
	}
	r := f.record(t, reasons(ref))
	errs := refusedMaintenance(r)
	if len(errs) != 1 || !strings.Contains(errs[0], "not handed") {
		t.Fatalf("the ref of an article the work was not handed is refused: %v", errs)
	}
	if tasks, err := f.b.PendingForPages([]string{late.ID}); err != nil || len(tasks) != 1 {
		t.Fatalf("the article is not marked as reviewed: %d, %v", len(tasks), err)
	}
}
