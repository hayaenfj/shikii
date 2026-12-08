package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// An article that the batch of a complete memory upgrade hands out (the usual maintenance waits for it, or a structural reason brings it
// back) can be declared blocked when its original evidence cannot be read, as one in the middle of the upgrade can. It leaves the count and
// the batch, so maintenance_pending reaches 0 (before, the declaration was refused and the count stayed above 0 for good). It returns when
// its revision changes. An article that is not in the batch, or that is withdrawn, cannot be declared blocked.

func blockItem(ref string) map[string]any {
	return map[string]any{"ref": ref, "reason": "The cited source file is gone; the claim cannot be checked.", "blocked": true}
}

// An article that waits for the usual maintenance after the upgrade is complete (changed since its review, and one that is new) is declared
// blocked: the record is not refused, both leave maintenance_pending and the batch, and the nap does not count them.
func TestAnArticleOfTheBatchOfACompleteUpgradeCanBeDeclaredBlocked(t *testing.T) {
	repo, root, b, pages, source := maintenanceWiki(t, 3)
	changed := patchLesson(t, b, source, pages[0])
	fresh := loopPage(t, b, source, map[string]any{"title": "A rule written after the upgrade"})
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != float64(2) {
		t.Fatalf("two articles wait: %v", mu)
	}
	reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, "blocked-1")
	if len(ids) != 2 || bundle["maintenance_pending"] != float64(2) {
		t.Fatalf("the batch holds the two: %v %v", ids, bundle)
	}
	r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{blockItem(refs[changed.ID]), blockItem(refs[fresh.ID])}})
	if err != nil || r["complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("both declarations are taken: %v %v", r, err)
	}
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != nil || mu["status"] != "complete" {
		t.Fatalf("the two declared blocked are not counted any more, and the upgrade stays complete: %v", mu)
	}
	_, bundle, ids, _ = upgradeBundle(t, repo, root, b, "blocked-2")
	if len(ids) != 0 || bundle["maintenance_pending"] != nil {
		t.Fatalf("the batch is empty and has no count: %v %v", ids, bundle)
	}
	if u, err := b.MemoryUpgradeReview(); err != nil || u.MaintenancePending != 0 || len(u.Tasks) != 0 {
		t.Fatalf("the upgrade hands out nothing and counts nothing: %+v %v", u, err)
	}
}

// A declared article returns when its revision changes, and when what its key holds changes (a page it links to is edited), as one
// declared in the middle of the upgrade returns when its revision changes. An article nobody changed stays out.
func TestAnArticleDeclaredBlockedAfterTheUpgradeReturnsWhenItChanges(t *testing.T) {
	repo, root, b, pages, source := maintenanceWiki(t, 3)
	linking, linked, steady := pages[0], pages[1], pages[2]
	if _, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": map[string]any{"id": linking.ID, "revision": linking.Revision, "sources": []string{source}, "change_reason": "Link the second article.", "related": []string{linked.ID}}}); err != nil {
		t.Fatal(err)
	}
	reply, _, ids, refs := upgradeBundle(t, repo, root, b, "return-1")
	if len(ids) != 1 || ids[0] != linking.ID {
		t.Fatalf("the article whose links changed waits (the one it links to reads the same and does not): %v", ids)
	}
	if r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{blockItem(refs[linking.ID])}}); err != nil || r["complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("declared: %v %v", r, err)
	}
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != nil {
		t.Fatalf("none waits: %v", mu)
	}
	// the linked article is edited: it has a new revision, and the article that links to it keeps its revision and has a new key
	current, err := b.Query("lesson:" + linked.ID)
	if err != nil || len(current.Lessons) != 1 {
		t.Fatal(err)
	}
	patchLesson(t, b, source, current.Lessons[0])
	_, _, ids, _ = upgradeBundle(t, repo, root, b, "return-2")
	if !slices.Contains(ids, linked.ID) || !slices.Contains(ids, linking.ID) || slices.Contains(ids, steady.ID) || len(ids) != 2 {
		t.Fatalf("the edited article and the declared one whose linked page changed are back, the steady one is not: %v", ids)
	}
	// the declared article itself is edited: a new revision brings it back, the same as in the middle of the upgrade
	reply, _, ids, refs = upgradeBundle(t, repo, root, b, "return-3")
	items := []any{}
	for _, id := range ids {
		items = append(items, blockItem(refs[id]))
	}
	if r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": items}); err != nil || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("declared again: %v %v", r, err)
	}
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != nil {
		t.Fatalf("none waits: %v", mu)
	}
	patchLesson(t, b, source, currentPage(t, b, linking.ID))
	if _, _, ids, _ = upgradeBundle(t, repo, root, b, "return-4"); !slices.Contains(ids, linking.ID) {
		t.Fatalf("the declared article returns once its revision changes: %v", ids)
	}
}

// currentPage is the page as it is now.
func currentPage(t *testing.T, b notebook.Book, id string) notebook.Page {
	t.Helper()
	view, err := b.Query("lesson:" + id)
	if err != nil || len(view.Lessons) != 1 {
		t.Fatal(err)
	}
	return view.Lessons[0]
}

// Negative: an article that is not in the batch cannot be declared blocked (it was reviewed and nothing changed), nor can one that is
// withdrawn, nor one with a stale revision. A ref for an article the work was not handed is refused before it reaches the declaration.
func TestAnArticleOutsideTheBatchOfACompleteUpgradeCannotBeDeclaredBlocked(t *testing.T) {
	repo, root, b, pages, source := maintenanceWiki(t, 4)
	changed := patchLesson(t, b, source, pages[0])
	keys, err := b.MaintenanceKeys()
	if err != nil {
		t.Fatal(err)
	}
	reviewed, gone := pages[1], pages[2]
	if err := b.BlockMemoryUpgrade(reviewed.ID, keys[reviewed.ID].Revision, keys[reviewed.ID].Key, "Declared although nothing waits for it."); err == nil {
		t.Fatal("an article that nothing waits for is not declared blocked")
	}
	if _, _, err := b.Withdraw(notebook.Withdrawal{ID: gone.ID, Revision: gone.Revision, Sources: []string{source}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	if err := b.BlockMemoryUpgrade(gone.ID, gone.Revision, keys[gone.ID].Key, "Declared although it is withdrawn."); err == nil {
		t.Fatal("a withdrawn article is not declared blocked")
	}
	if err := b.BlockMemoryUpgrade(changed.ID, pages[0].Revision, keys[changed.ID].Key, "Declared at the revision before the patch."); err == nil {
		t.Fatal("a declaration at a revision that is not the current one is refused")
	}
	reply, _, ids, refs := upgradeBundle(t, repo, root, b, "outside-1")
	if len(ids) != 1 || ids[0] != changed.ID {
		t.Fatalf("only the changed article waits: %v", ids)
	}
	forged := "review:" + reviewed.ID + "@" + keys[reviewed.ID].Revision + ":" + keys[reviewed.ID].Key
	r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{blockItem(forged), blockItem(refs[changed.ID])}})
	if err != nil {
		t.Fatal(err)
	}
	if errs := refusedMaintenance(r); len(errs) != 1 || !strings.Contains(errs[0], "not handed") {
		t.Fatalf("the ref of an article that is not in the batch is refused, and the one of the batch is taken: %v", errs)
	}
	if u, err := b.MemoryUpgradeReview(); err != nil || u.MaintenancePending != 0 {
		t.Fatalf("the article of the batch is declared and nothing else is: %+v %v", u, err)
	}
}

// An article that waits for a structural reason after the upgrade is complete is declared blocked as well: it leaves structure_pending and
// the batch, and returns when its revision changes.
func TestAnArticleThatWaitsForAStructuralReasonCanBeDeclaredBlocked(t *testing.T) {
	repo, root, b, alone, _ := structureUpgradeFixture(t, 3)
	reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, "structure-block-1")
	if len(ids) != 3 || bundle["structure_pending"] != float64(3) {
		t.Fatalf("three articles are alone in their scene: %v %v", ids, bundle)
	}
	target := alone[0].ID
	r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{blockItem(refs[target])}})
	if err != nil || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the declaration of an article that waits for a structural reason is taken: %v %v", r, err)
	}
	_, bundle, ids, _ = upgradeBundle(t, repo, root, b, "structure-block-2")
	if slices.Contains(ids, target) || len(ids) != 2 || bundle["structure_pending"] != float64(2) {
		t.Fatalf("the declared article is out of the batch and the count: %v %v", ids, bundle["structure_pending"])
	}
	current, err := b.Query("lesson:" + target)
	if err != nil || len(current.Lessons) != 1 {
		t.Fatal(err)
	}
	if _, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": map[string]any{"id": target, "revision": current.Lessons[0].Revision, "sources": []string{current.Lessons[0].Sources[0].ID}, "change_reason": "Check the lesson.", "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact and checked"}}}}); err != nil {
		t.Fatal(err)
	}
	_, _, ids, _ = upgradeBundle(t, repo, root, b, "structure-block-3")
	if !slices.Contains(ids, target) {
		t.Fatalf("the article returns once its revision changes: %v", ids)
	}
}
