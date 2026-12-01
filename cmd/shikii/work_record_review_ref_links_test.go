package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// The maintenance_ref of a wiki patch or wiki classify reply records the review of the article it saved. What the patch can change is the
// article itself: its revision and the links it points to. A change of anything else after the batch was handed out (what a page it
// links to, or one that links to it, says, its evidence, its watched files) is not the agent's: the ref is refused, and the article is
// handed back to be read again. A page linked with it that was only filed again (its scene, kind, links, reason of the change or
// sources: the saves that leave a recorded review in force since 0.46.1) is no such change, the same as for a ref of the batch.

// unlinkRelated is the patch that takes every link out of the related of an article.
func (f *editedBatch) unlinkRelated(t *testing.T, id, reason string) map[string]any {
	t.Helper()
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": id, "revision": currentPage(t, f.b, id).Revision, "sources": []string{f.source}, "change_reason": reason, "related": []string{}}})
	if err != nil {
		t.Fatalf("the patch is accepted: %v", err)
	}
	return loopObject(t, v)
}

// refusedAndRecordedByTheNewRef checks that the ref of the patch reply is refused (the article was not read after the other work's
// change), that the article is not marked reviewed, and that the new ref the refusal hands back records it once.
func (f *editedBatch) refusedAndRecordedByTheNewRef(t *testing.T, id, ref string) {
	t.Helper()
	pending := func() int {
		tasks, err := f.b.PendingForPages([]string{id})
		if err != nil {
			t.Fatal(err)
		}
		return len(tasks)
	}
	r := f.record(t, reasons(ref))
	if len(refusedMaintenance(r)) == 0 || r["review_complete"] != false {
		t.Fatalf("the ref of the patch reply is refused: another work changed something the agent never read: %v", r)
	}
	if pending() != 1 {
		t.Fatalf("the article is not marked as reviewed")
	}
	fresh := reviewRefs(t, r)
	if fresh[id] == "" || fresh[id] == ref {
		t.Fatalf("the refusal hands back a new ref to read the article again: %v", fresh)
	}
	if done := f.record(t, reasons(fresh[id])); done["review_complete"] != true || len(refusedMaintenance(done)) != 0 || pending() != 0 {
		t.Fatalf("the new ref records the review: %v", done)
	}
}

// rewriteAndUnlink is another work's one patch that takes every link out of the related of an article and rewrites its lesson: more than
// a filing.
func (f *editedBatch) rewriteAndUnlink(t *testing.T, id string) {
	t.Helper()
	if _, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": id, "revision": currentPage(t, f.b, id).Revision, "sources": []string{f.source}, "change_reason": "Another work drops the link and rewrites the lesson.", "related": []string{}, "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact; another work rewrote this one"}}}}); err != nil {
		t.Fatal(err)
	}
}

// recordedAtOnce checks that the ref of the patch reply of an article is taken: no refusal, and the article is reviewed.
func (f *editedBatch) recordedAtOnce(t *testing.T, id, ref string) {
	t.Helper()
	r := f.record(t, reasons(ref))
	if r["review_complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the ref of the patch reply is taken: nothing but a filing of a linked article happened since the batch: %v", r)
	}
	if tasks, err := f.b.PendingForPages([]string{id}); err != nil || len(tasks) != 0 {
		t.Fatalf("the article is reviewed: %d, %v", len(tasks), err)
	}
}

// Positive: the article is linked from another article (an incoming link). Another work then takes that link out and changes nothing else:
// a save of the links alone leaves the review of a linked article in force (0.46.1), so the ref of the patch reply of the article is
// taken, as the ref of the batch is.
func TestThePatchRefIsTakenAfterAnotherWorkOnlyRemovedAnIncomingLink(t *testing.T) {
	f := newLinkedBatch(t) // f.a links to f.linked
	f.unlinkRelated(t, f.a, "Another work drops the link.")
	edited, _ := f.edit(t, f.linked, f.revs[f.linked], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.recordedAtOnce(t, f.linked, ref)
}

// Negative: the same, but the other work's save that takes the link out also rewrites the text of the article that linked: the agent
// never read that text, so the ref is refused and the article is handed back.
func TestThePatchRefDoesNotReviewAnIncomingLinkAnotherWorkRemovedAndRewrote(t *testing.T) {
	f := newLinkedBatch(t)
	f.rewriteAndUnlink(t, f.a)
	edited, _ := f.edit(t, f.linked, f.revs[f.linked], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.refusedAndRecordedByTheNewRef(t, f.linked, ref)
}

// Positive: another work makes another article link to this one after the batch was handed out, and changes nothing else of it.
func TestThePatchRefIsTakenAfterAnotherWorkOnlyLinkedToTheArticle(t *testing.T) {
	f := newEditedBatch(t, 2)
	a, other := f.ids[0], f.ids[1]
	f.relate(t, other, []string{a})
	edited, _ := f.edit(t, a, f.revs[a], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.recordedAtOnce(t, a, ref)
}

// Negative: the other work's link also rewrites the text of the article that links.
func TestThePatchRefDoesNotReviewALinkAnotherWorkAddedWhileRewritingTheLinker(t *testing.T) {
	f := newEditedBatch(t, 2)
	a, other := f.ids[0], f.ids[1]
	if _, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": other, "revision": f.revs[other], "sources": []string{f.source}, "change_reason": "Link and rewrite.", "related": []string{a}, "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact; another work rewrote this one"}}}}); err != nil {
		t.Fatal(err)
	}
	edited, _ := f.edit(t, a, f.revs[a], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.refusedAndRecordedByTheNewRef(t, a, ref)
}

// Negative: a new article links to this one after the batch was handed out. Nobody read it.
func TestThePatchRefDoesNotReviewALinkFromANewArticleAddedAfterTheBatch(t *testing.T) {
	f := newEditedBatch(t, 1)
	id := f.ids[0]
	loopPage(t, f.b, f.source, map[string]any{"title": "Late rule", "related": []string{id}})
	edited, _ := f.edit(t, id, f.revs[id], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.refusedAndRecordedByTheNewRef(t, id, ref)
}

// Positive: two articles link to each other. Another work takes its link to this article out and nothing else; the agent then takes its own
// link out of the article it fixes.
func TestThePatchRefIsTakenAfterAnotherWorkOnlyRemovedItsLinkWhileTheAgentRemovedItsOwn(t *testing.T) {
	f := newLinkedBatchOf(t, true)
	f.unlinkRelated(t, f.linked, "Another work drops the link back.")
	edited := f.unlinkRelated(t, f.a, "The agent drops its link.")
	ref, _ := edited["maintenance_ref"].(string)
	f.recordedAtOnce(t, f.a, ref)
}

// Negative: the same, with the other work's save that takes its link out also rewriting its text.
func TestThePatchRefDoesNotReviewAnIncomingLinkAnotherWorkRemovedAndRewroteWhileTheAgentRemovedItsOwn(t *testing.T) {
	f := newLinkedBatchOf(t, true)
	f.rewriteAndUnlink(t, f.linked)
	edited := f.unlinkRelated(t, f.a, "The agent drops its link.")
	ref, _ := edited["maintenance_ref"].(string)
	f.refusedAndRecordedByTheNewRef(t, f.a, ref)
}

// Positive: the agent takes out the link its own article has (nothing else changed): one call records it, whether the other article
// links back (the incoming link stays) or does not.
func TestThePatchRefOfAnArticleTheAgentUnlinkedIsRecordedAtOnce(t *testing.T) {
	for _, mutual := range []bool{false, true} {
		t.Run(fmt.Sprintf("mutual=%v", mutual), func(t *testing.T) {
			f := newLinkedBatchOf(t, mutual)
			edited := f.unlinkRelated(t, f.a, "The agent drops its link.")
			ref, _ := edited["maintenance_ref"].(string)
			if !strings.HasPrefix(ref, "review:") {
				t.Fatalf("the patch reply carries a maintenance_ref: %q", ref)
			}
			if r := f.record(t, reasons(ref)); r["review_complete"] != true || len(refusedMaintenance(r)) != 0 || f.pending(t, f.a) != 0 {
				t.Fatalf("the link the agent took out is its own change: %v", r)
			}
		})
	}
}

// Positive: the agent changes the scene of the article (the field that files it).
func TestThePatchRefOfAnArticleTheAgentFiledIsRecordedAtOnce(t *testing.T) {
	f := newEditedBatch(t, 2)
	id := f.ids[0]
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": id, "revision": f.revs[id], "sources": []string{f.source}, "change_reason": "File it.", "edits": []any{map[string]any{"field": "scene", "before": currentPage(t, f.b, id).Scene, "after": "when auditing a release"}}}})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	if r := f.record(t, reasons(ref)); len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the scene the agent set is its own change: %v", r)
	}
	if tasks, err := f.b.PendingForPages([]string{id}); err != nil || len(tasks) != 0 {
		t.Fatalf("the article is reviewed: %d, %v", len(tasks), err)
	}
}

// addUnusedEvidence gives the article n assessments that count as delivery evidence (unused at one door, never helpful). They are kept by
// article, not by revision, so they are still its evidence after the article is fixed.
func addUnusedEvidence(t *testing.T, b notebook.Book, p notebook.Page, n int) {
	t.Helper()
	st := store.Store{Dir: b.Root}
	key := "lesson:" + p.ID + ":" + p.Revision
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%016x", 0x5a00+i)
		d := store.MemoryDelivery{ID: id, Scope: b.Scope, Request: "Check the routing implementation", Phrase: "git diff", Quotes: []store.MemoryQuote{{Key: key, ID: p.ID, Revision: p.Revision, Lesson: p.Lesson, AppliesTo: p.AppliesTo, Sources: []string{p.Sources[0].ID}}}}
		if err := st.SaveMemoryDelivery(d); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveMemoryAssessment(b.Scope, store.MemoryAssessment{SourceID: id, Key: key, Result: "unused", Decision: "Not needed", Evidence: fmt.Sprintf("Inspection %d: it did not come up", i), InRequest: true}); err != nil {
			t.Fatal(err)
		}
	}
}

// An article with more evidence than a work keeps of what it handed out (32 keys) cannot be shown to be unchanged but for its own fix, so
// the ref of its patch reply is refused though the agent changed only the article. The refusal says so (it does not claim that something
// changed), and the new ref it hands back records the review in one call.
func TestThePatchRefOfAnArticleWithMoreEvidenceThanAWorkKeepsIsRefusedForThatAndTheNewRefRecordsIt(t *testing.T) {
	repo, root, b := upgradeBatchFixture(t, 1)
	keys, err := b.MaintenanceKeys()
	if err != nil || len(keys) != 1 {
		t.Fatalf("one article: %d, %v", len(keys), err)
	}
	for id := range keys {
		addUnusedEvidence(t, b, currentPage(t, b, id), 40)
	}
	f := editedBatchOf(t, repo, root, b, 1)
	id := f.ids[0]
	edited, _ := f.edit(t, id, f.revs[id], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	r := f.record(t, reasons(ref))
	errs := refusedMaintenance(r)
	if len(errs) != 1 || !strings.Contains(errs[0], "more evidence than a work keeps") {
		t.Fatalf("the refusal names the evidence the work cannot compare, not only a change: %v", errs)
	}
	fresh := reviewRefs(t, r)
	if fresh[id] == "" || fresh[id] == ref {
		t.Fatalf("the refusal hands back a new ref: %v", fresh)
	}
	if done := f.record(t, reasons(fresh[id])); done["review_complete"] != true || len(refusedMaintenance(done)) != 0 {
		t.Fatalf("the new ref records the review in one call: %v", done)
	}
	if tasks, err := f.b.PendingForPages([]string{id}); err != nil || len(tasks) != 0 {
		t.Fatalf("the article is reviewed: %d, %v", len(tasks), err)
	}
}
