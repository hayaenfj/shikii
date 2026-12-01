package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// An article declared blocked after the memory upgrade was complete (its original evidence cannot be checked) leaves maintenance_pending and
// the batch. It must not vanish: before, the nap and the query memory-upgrade said nothing of it, and the batch said "Nothing is left to
// review". memory_upgrade.declared_blocked counts the articles that still wait and are declared blocked (left out at 0), the reply of the
// query memory-upgrade names up to three of them with their reasons in the fields unavailable_sources and unavailable_reasons, and its
// next_action says that articles are declared blocked instead of that nothing is left.

func TestTheNapAndTheBundleSayHowManyArticlesWereDeclaredBlockedAfterTheUpgradeWasComplete(t *testing.T) {
	repo, root, b, pages, source := maintenanceWiki(t, 5)
	if mu, _ := napUpgrade(t); mu["declared_blocked"] != nil {
		t.Fatalf("nobody is declared blocked: the field is left out: %v", mu)
	}
	for _, p := range pages {
		patchLesson(t, b, source, p)
	}
	reply, _, ids, refs := upgradeBundle(t, repo, root, b, "declared-1")
	if len(ids) != 5 {
		t.Fatalf("five articles wait: %v", ids)
	}
	items := []any{}
	for _, id := range ids {
		items = append(items, blockItem(refs[id]))
	}
	if r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": items}); err != nil || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the five are declared: %v %v", r, err)
	}

	mu, _ := napUpgrade(t)
	if mu["status"] != "complete" || mu["declared_blocked"] != float64(5) || mu["maintenance_pending"] != nil || mu["structure_pending"] != nil {
		t.Fatalf("the nap says that five are declared blocked and none else waits: %v", mu)
	}
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "declared-2")
	if len(ids) != 0 || bundle["declared_blocked"] != float64(5) || bundle["maintenance_pending"] != nil {
		t.Fatalf("the batch is empty and says that five are declared blocked: %v %v", ids, bundle)
	}
	named, _ := bundle["unavailable_sources"].([]any)
	reasonsOf, _ := bundle["unavailable_reasons"].(map[string]any)
	if len(named) != 3 || len(reasonsOf) != 3 {
		t.Fatalf("up to three are named, with their reasons: %v %v", named, reasonsOf)
	}
	for _, raw := range named {
		id, _ := raw.(string)
		if !slices.ContainsFunc(pages, func(p notebook.Page) bool { return p.ID == id }) || !strings.Contains(reasonsOf[id].(string), "cannot be checked") {
			t.Fatalf("a named article is one of the declared, and its reason is the one it was declared with: %v %v", id, reasonsOf[id])
		}
	}
	next, _ := bundle["next_action"].(string)
	if strings.Contains(next, "Nothing is left to review") || !strings.Contains(next, "5 articles are declared blocked") || !strings.Contains(next, "a page linked with it") || strings.Contains(next, "until their text changes") {
		t.Fatalf("next_action says how many are declared blocked, not that nothing is left: %q", next)
	}
	// the hook asks on every request and does not count them
	if u, err := b.MemoryUpgrade(); err != nil || u.DeclaredBlocked != 0 || len(u.Blocked) != 0 {
		t.Fatalf("the plain ask reads the checkpoint alone: %+v %v", u, err)
	}
}

// Some of the articles that wait are declared blocked and others are not: the batch holds the others, the count is of the declared ones,
// and an article that is edited afterwards leaves the count (it waits for a review again, in the batch).
func TestTheDeclaredBlockedCountFollowsTheArticlesThatChange(t *testing.T) {
	repo, root, b, pages, source := maintenanceWiki(t, 3)
	for _, p := range pages {
		patchLesson(t, b, source, p)
	}
	reply, _, ids, refs := upgradeBundle(t, repo, root, b, "follow-1")
	declared := ids[0]
	if r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{blockItem(refs[declared])}}); err != nil || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("one is declared: %v %v", r, err)
	}
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "follow-2")
	if len(ids) != 2 || slices.Contains(ids, declared) || bundle["declared_blocked"] != float64(1) || bundle["maintenance_pending"] != float64(2) {
		t.Fatalf("two wait and one is declared blocked: %v %v", ids, bundle)
	}
	if next, _ := bundle["next_action"].(string); !strings.Contains(next, "2 articles still wait") {
		t.Fatalf("the batch is handed out as usual: %q", next)
	}
	current := currentPage(t, b, declared)
	if _, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": map[string]any{"id": declared, "revision": current.Revision, "sources": []string{source}, "change_reason": "Check the lesson.", "edits": []any{map[string]any{"field": "lesson", "before": "Keep the workflow compact", "after": "Keep the workflow compact and checked"}}}}); err != nil {
		t.Fatal(err)
	}
	_, bundle, ids, _ = upgradeBundle(t, repo, root, b, "follow-3")
	if !slices.Contains(ids, declared) || bundle["declared_blocked"] != nil || bundle["unavailable_sources"] != nil {
		t.Fatalf("the article that changed is back in the batch and is not counted as declared: %v %v", ids, bundle)
	}
}

// One declared article is told in the singular, and several in the plural with their number.
func TestTheNextActionOfDeclaredArticlesCountsOneAndMany(t *testing.T) {
	one := memoryUpgradeLeftNext(notebook.MemoryUpgrade{DeclaredBlocked: 1}, 0)
	if !strings.Contains(one, "but 1 article is declared blocked") || strings.Contains(one, "1 articles") {
		t.Fatalf("one declared article is told in the singular: %q", one)
	}
	if many := memoryUpgradeLeftNext(notebook.MemoryUpgrade{DeclaredBlocked: 3}, 0); !strings.Contains(many, "but 3 articles are declared blocked") {
		t.Fatalf("several declared articles are told with their number: %q", many)
	}
}
