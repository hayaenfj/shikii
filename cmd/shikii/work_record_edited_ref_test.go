package main

import (
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// An agent that reviews the batch of the memory upgrade fixes an article with wiki patch or wiki classify, which changes the revision,
// and then records the review. The ref the batch gave names the revision it handed out, so it was refused once per batch and the agent
// had to read the new refs out of the refusal. The reply of the patch or the classify now carries the ref that records the review of
// what it just saved (maintenance_ref), so the record goes through the first time. The refusal of a page that someone else changed is
// the same as before.

type editedBatch struct {
	b      notebook.Book
	reply  map[string]any
	ids    []string
	refs   map[string]string // page id -> the maintenance_ref the batch handed out
	revs   map[string]string // page id -> the revision the batch handed out
	source string
}

func newEditedBatch(t *testing.T, pages int) *editedBatch {
	t.Helper()
	repo, root, b := upgradeBatchFixture(t, pages)
	return editedBatchOf(t, repo, root, b, pages)
}

// editedBatchOf prepares the batch of the memory upgrade of a project that holds the given number of pages.
func editedBatchOf(t *testing.T, repo, root string, b notebook.Book, pages int) *editedBatch {
	t.Helper()
	reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, "edited-ref")
	f := &editedBatch{b: b, reply: reply, ids: ids, refs: refs, revs: map[string]string{}}
	for _, raw := range bundle["pages"].([]any) {
		article := loopObject(t, loopObject(t, raw)["article"])
		id, _ := article["id"].(string)
		f.revs[id], _ = article["revision"].(string)
		f.source = loopObject(t, anyList(article["sources"])[0])["id"].(string)
	}
	if len(f.ids) != pages || f.source == "" {
		t.Fatalf("the batch holds the %d pages and their source: %v", pages, f.ids)
	}
	return f
}

func anyList(v any) []any { l, _ := v.([]any); return l }

// edit changes the lesson of a page of the batch through the wiki patch entry and returns the reply and the revision it saved.
func (f *editedBatch) edit(t *testing.T, id, revision, after string) (map[string]any, string) {
	t.Helper()
	v, err := improvementCall(t, f.b, map[string]any{"operation": "patch", "patch": map[string]any{"id": id, "revision": revision, "sources": []string{f.source}, "change_reason": "Check the lesson.", "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": after}}}})
	if err != nil {
		t.Fatalf("the patch is accepted: %v", err)
	}
	reply := loopObject(t, v)
	return reply, loopObject(t, reply["page"])["revision"].(string)
}

func (f *editedBatch) record(t *testing.T, items map[string]string) map[string]any {
	t.Helper()
	list := []any{}
	for ref, reason := range items {
		list = append(list, map[string]any{"ref": ref, "reason": reason})
	}
	r, err := workCall(t, f.b, "record", map[string]any{"receipt": f.reply["receipt"], "maintenance": list})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// reasons maps each ref to the reason that records it.
func reasons(refs ...string) map[string]string {
	out := map[string]string{}
	for _, ref := range refs {
		out[ref] = "Checked the saved article against its sources."
	}
	return out
}

func refusedMaintenance(r map[string]any) []string {
	out := []string{}
	for _, raw := range anyList(r["errors"]) {
		if item, _ := raw.(map[string]any); item != nil {
			out = append(out, item["error"].(string))
		}
	}
	return out
}

// The reply of a patch gives the ref that records the review of the saved article, and the record that holds it, with the refs of the batch
// for the pages that were not edited, is not refused: the whole batch is recorded at once.
func TestARecordTakesTheRefThePatchReplyGaveForAnArticleItEdited(t *testing.T) {
	f := newEditedBatch(t, 3)
	edited, _ := f.edit(t, f.ids[0], f.revs[f.ids[0]], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	if ref == "" || ref == f.refs[f.ids[0]] {
		t.Fatalf("the reply of the patch carries a maintenance_ref for the saved revision, not the ref of the batch: %q (batch %q)", ref, f.refs[f.ids[0]])
	}
	r := f.record(t, reasons(ref, f.refs[f.ids[1]], f.refs[f.ids[2]]))
	if r["complete"] != true || r["review_complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the edited page and the two that were not edited are recorded by this one record: %v", r)
	}
	if progress, err := f.b.MemoryUpgrade(); err != nil || progress.Reviewed != 3 {
		t.Fatalf("all three reviews are in the upgrade: %d, %v", progress.Reviewed, err)
	}
	if left, _ := r["procedure_reviews"].([]any); len(left) != 0 {
		t.Fatalf("nothing is left to read again: %v", left)
	}
}

// The reply of classify carries the ref the same way (the scene of the page is the thing it changes).
func TestARecordTakesTheRefTheClassifyReplyGaveForAnArticleItFiled(t *testing.T) {
	f := newEditedBatch(t, 2)
	v, err := improvementCall(t, f.b, map[string]any{"operation": "classify", "id": f.ids[0], "kind": "rule", "scene": "when checking edits"})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := loopObject(t, v)["maintenance_ref"].(string)
	if ref == "" || ref == f.refs[f.ids[0]] {
		t.Fatalf("the reply of classify carries a maintenance_ref for the saved revision: %q", ref)
	}
	if r := f.record(t, reasons(ref, f.refs[f.ids[1]])); r["complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the record is not refused: %v", r)
	}
}

// Negative: an article that someone else changed is not marked as reviewed by the ref the batch gave for the revision before the change.
// The record refuses it, hands back a new ref to read it again, and records it only with that ref.
func TestAnArticleAnotherWorkChangedIsNotReviewedByTheOldRef(t *testing.T) {
	f := newEditedBatch(t, 3)
	f.edit(t, f.ids[0], f.revs[f.ids[0]], "Keep the workflow compact and someone else's words") // another work, its reply is never seen
	r := f.record(t, reasons(f.refs[f.ids[0]], f.refs[f.ids[1]], f.refs[f.ids[2]]))
	if len(refusedMaintenance(r)) == 0 || r["review_complete"] != false {
		t.Fatalf("the old ref of the changed page is refused, and the review is not complete: %v", r)
	}
	if progress, err := f.b.MemoryUpgrade(); err != nil || progress.Reviewed != 2 {
		t.Fatalf("only the two pages nobody changed are reviewed: %d, %v", progress.Reviewed, err)
	}
	fresh := reviewRefs(t, r)
	if fresh[f.ids[0]] == "" || fresh[f.ids[0]] == f.refs[f.ids[0]] {
		t.Fatalf("the refusal hands back a new ref to read the page again: %v", fresh)
	}
	if done := f.record(t, reasons(fresh[f.ids[0]])); done["complete"] != true || done["review_complete"] != true {
		t.Fatalf("the new ref records the review after the page is read again: %v", done)
	}
}

// Negative: the ref of a patch reply is for the revision the patch saved. When someone else changes the article after it, the ref is
// refused the same way, and the page is read again.
func TestTheRefOfAPatchReplyIsRefusedOnceTheArticleChangedAgain(t *testing.T) {
	f := newEditedBatch(t, 2)
	edited, saved := f.edit(t, f.ids[0], f.revs[f.ids[0]], "Keep the workflow compact and checked")
	ref, _ := edited["maintenance_ref"].(string)
	f.edit(t, f.ids[0], saved, "Keep the workflow compact and checked twice") // a later change by another work
	r := f.record(t, reasons(ref, f.refs[f.ids[1]]))
	if len(refusedMaintenance(r)) == 0 || r["review_complete"] != false {
		t.Fatalf("the ref of the earlier save is refused: %v", r)
	}
	if progress, err := f.b.MemoryUpgrade(); err != nil || progress.Reviewed != 1 {
		t.Fatalf("the changed page is not reviewed: %d, %v", progress.Reviewed, err)
	}
	if fresh := reviewRefs(t, r); fresh[f.ids[0]] == "" || fresh[f.ids[0]] == ref {
		t.Fatalf("a new ref comes back for the page: %v", fresh)
	}
}

// Negative: a ref that is neither a prepared one nor one a patch or classify gave is refused with the same sentence as before, and
// the sentence now says where a ref comes from.
func TestARefNoReplyGaveIsStillRefused(t *testing.T) {
	f := newEditedBatch(t, 1)
	r := f.record(t, reasons("review:"+f.ids[0]+"@"+f.revs[f.ids[0]], "maintenance99"))
	errs := refusedMaintenance(r)
	if len(errs) != 2 {
		t.Fatalf("both refs are refused: %v", errs)
	}
	for _, e := range errs {
		if !strings.Contains(e, "unknown prepared maintenance reference") || !strings.Contains(e, "maintenance_ref") {
			t.Errorf("the refusal says the ref is unknown and where a ref comes from: %q", e)
		}
	}
	if progress, err := f.b.MemoryUpgrade(); err != nil || progress.Reviewed != 0 {
		t.Fatalf("nothing is reviewed: %d, %v", progress.Reviewed, err)
	}
}
