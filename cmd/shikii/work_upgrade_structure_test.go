package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// structureUpgradeFixture is a project whose memory upgrade is complete and whose reviews were recorded before the articles had any
// structural reason: pairs pairs of articles that share a scene, and two articles of "when releasing" that keep their scene. The
// partner of each pair is withdrawn afterwards, which leaves the other article of the pair alone in its scene while the wiki has topics:
// a reason its recorded review does not have, with the key unchanged.
func structureUpgradeFixture(t *testing.T, pairs int) (repo, root string, b notebook.Book, alone []notebook.Page, steady []notebook.Page) {
	t.Helper()
	repo, root, _ = planningFixture(t)
	b = notebook.Book{Root: root, Scope: feedbackScope(repo)}
	s, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: "Original rule", Content: "Keep existing evidence and current preferences.", Reference: "synthetic", Version: "1", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	partners := []notebook.Page{}
	for i := 1; i <= pairs; i++ {
		scene := fmt.Sprintf("when pairing %02d", i)
		alone = append(alone, loopPage(t, b, s.ID, map[string]any{"title": fmt.Sprintf("Pair rule %02d a", i), "kind": "rule", "scene": scene}))
		partners = append(partners, loopPage(t, b, s.ID, map[string]any{"title": fmt.Sprintf("Pair rule %02d b", i), "kind": "rule", "scene": scene}))
	}
	for i := 1; i <= 2; i++ {
		steady = append(steady, loopPage(t, b, s.ID, map[string]any{"title": fmt.Sprintf("Release rule %d", i), "kind": "rule", "scene": "when releasing"}))
	}
	for round := 0; ; round++ {
		u, err := b.MemoryUpgrade()
		if err != nil {
			t.Fatal(err)
		}
		if u.Status == "complete" {
			break
		}
		if round > 20 || len(u.Tasks) == 0 {
			t.Fatalf("the upgrade does not settle: %+v", u)
		}
		for _, task := range u.Tasks {
			if _, err := b.Maintain(notebook.MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Checked the sources and the current policy."}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, p := range partners {
		if _, _, err := b.Withdraw(notebook.Withdrawal{ID: p.ID, Revision: p.Revision, Sources: []string{s.ID}, Reason: "the request was deleted"}); err != nil {
			t.Fatal(err)
		}
	}
	return repo, root, b, alone, steady
}

// upgradeBundle prepares the query memory-upgrade of a work task, as the memory nap tells the agent to, and returns the memory_upgrade
// object of the reply with the receipt and the ids of its pages.
func upgradeBundle(t *testing.T, repo, root string, b notebook.Book, session string) (reply, bundle map[string]any, ids []string, refs map[string]string) {
	t.Helper()
	runHook(t, "user-prompt-submit", map[string]any{"session_id": session, "cwd": repo, "prompt": "Check the routing implementation."})
	reply, err := workCall(t, b, "prepare", map[string]any{"session_id": session, "turn_id": loadSession(root, session).TurnID, "query": "memory-upgrade"})
	if err != nil {
		t.Fatal(err)
	}
	bundle, _ = reply["memory_upgrade"].(map[string]any)
	pages, _ := bundle["pages"].([]any)
	refs = map[string]string{}
	for _, raw := range pages {
		page := loopObject(t, raw)
		id := fmt.Sprint(loopObject(t, page["task"])["page_id"])
		if id == "<nil>" {
			id = fmt.Sprint(loopObject(t, page["article"])["id"])
		}
		ids = append(ids, id)
		refs[id], _ = page["maintenance_ref"].(string)
	}
	return reply, bundle, ids, refs
}

// A complete memory upgrade hands back, in the bundle the memory nap sends the agent to review (prepare with the query memory-upgrade), the
// articles whose recorded review lacks a structural reason they have now. It stays complete (the same message and counts, which do not go
// back), and hands back an article that keeps its structure (the two release rules) never. A review recorded through the bundle settles
// the reason there and in the usual maintenance; a review recorded by the usual maintenance settles it in the bundle.
func TestACompleteUpgradeHandsBackTheArticlesWithANewStructuralReasonOnce(t *testing.T) {
	repo, root, b, alone, steady := structureUpgradeFixture(t, 3)
	done, err := b.MemoryUpgrade()
	if err != nil || done.Status != "complete" || len(done.Tasks) != 0 {
		t.Fatalf("precondition: the upgrade is complete and the plain ask hands nothing back: %+v %v", done, err)
	}
	reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, "structure-1")
	want := []string{alone[0].ID, alone[1].ID, alone[2].ID}
	slices.Sort(want)
	got := slices.Clone(ids)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("the bundle holds the three articles that are alone in their scene now, and no steady one (%v):\nwant %v\n got %v", []string{steady[0].ID, steady[1].ID}, want, got)
	}
	if bundle["status"] != "complete" || bundle["total"] != float64(done.Total) || bundle["reviewed"] != float64(done.Reviewed) || bundle["message"] != done.Message {
		t.Fatalf("the upgrade keeps its display and its counts while it hands articles back: %v", bundle)
	}
	if next, _ := bundle["next_action"].(string); next == "" {
		t.Fatalf("the bundle says how to review: %v", bundle)
	}
	for _, raw := range bundle["pages"].([]any) {
		task := loopObject(t, loopObject(t, raw)["task"])
		if reasons := toStrings(task["reasons"]); !slices.Contains(reasons, "memory-upgrade") || !slices.Contains(reasons, "scene-alone") {
			t.Fatalf("a page of the bundle names memory-upgrade and the structural reason: %v", task["reasons"])
		}
	}
	// a review recorded with the ref of the bundle settles the reason in the bundle and in the usual maintenance
	if _, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{map[string]any{"ref": refs[alone[0].ID], "reason": "Read the article; its scene stays as it is."}}}); err != nil {
		t.Fatal(err)
	}
	// ... and a review recorded by the usual maintenance settles it in the bundle
	if tasks, err := b.MaintenanceForPages([]string{alone[1].ID}); err != nil || len(tasks) != 1 {
		t.Fatalf("the usual maintenance offers the article: %+v %v", tasks, err)
	} else if _, err := b.Maintain(notebook.MaintenanceReview{PageID: tasks[0].PageID, Revision: tasks[0].Revision, Key: tasks[0].Key, Reason: "Read the article; its scene stays as it is."}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{alone[0].ID, alone[1].ID} {
		if tasks, err := b.MaintenanceForPages([]string{id}); err != nil || len(tasks) != 0 {
			t.Fatalf("a settled reason does not bring %s back in the usual maintenance: %+v %v", id, tasks, err)
		}
	}
	_, _, ids, refs = upgradeBundle(t, repo, root, b, "structure-2")
	if !slices.Equal(ids, []string{alone[2].ID}) {
		t.Fatalf("only the article nobody reviewed since is handed back again: %v", ids)
	}
	if _, err := b.Maintain(notebook.MaintenanceReview{PageID: alone[2].ID, Revision: alone[2].Revision, Key: mustKey(t, b, alone[2]), Reason: "Read the article; its scene stays as it is."}); err != nil {
		t.Fatal(err)
	}
	_, bundle, ids, _ = upgradeBundle(t, repo, root, b, "structure-3")
	if len(ids) != 0 || bundle["status"] != "complete" {
		t.Fatalf("nothing is handed back once every reason is settled, and the upgrade is still complete: %v %v", ids, bundle)
	}
	_ = refs
}

// mustKey is the key of the current maintenance task of an article.
func mustKey(t *testing.T, b notebook.Book, p notebook.Page) string {
	t.Helper()
	keys, err := b.MaintenanceKeys()
	if err != nil || keys[p.ID].Key == "" {
		t.Fatalf("the key of %s: %v %v", p.Title, keys[p.ID], err)
	}
	return keys[p.ID].Key
}

// One bundle holds at most ten articles, whatever the number that came back; the others come in the next bundles, once each.
func TestTheArticlesAUpgradeHandsBackFillOneBatchAtATime(t *testing.T) {
	repo, root, b, alone, _ := structureUpgradeFixture(t, 12)
	seen := map[string]bool{}
	for round, wantCount := range []int{10, 2, 0} {
		reply, _, ids, refs := upgradeBundle(t, repo, root, b, fmt.Sprintf("batch-%d", round))
		if len(ids) != wantCount {
			t.Fatalf("round %d: the bundle holds %d articles, want %d: %v", round, len(ids), wantCount, ids)
		}
		items := []any{}
		for _, id := range ids {
			if seen[id] {
				t.Fatalf("round %d: %s comes back again after its review", round, id)
			}
			seen[id] = true
			items = append(items, map[string]any{"ref": refs[id], "reason": "Read the article; its scene stays as it is."})
		}
		if len(items) > 0 {
			if _, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": items}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(seen) != len(alone) {
		t.Fatalf("every article that was left alone came back once: %d of %d", len(seen), len(alone))
	}
}

// The query memory-upgrade of a preparation (what the memory nap sends the agent to) answers a complete upgrade with the upgrade as it
// was, no pages, when a file of the wiki cannot be read; it does not fail the whole preparation over it. The plain ask of the hook
// did not read the wiki, and the query reads it once more only to hand articles back.
func TestTheQueryMemoryUpgradeOfACompleteUpgradeDoesNotFailOverAFileItCannotRead(t *testing.T) {
	repo, root, b, alone, _ := structureUpgradeFixture(t, 1)
	edited := 0
	err := filepath.WalkDir(filepath.Join(root, "wiki"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != alone[0].ID+".md" {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil {
			err = os.WriteFile(path, append(data, "\nA line written by hand.\n"...), 0o600)
			edited++
		}
		return err
	})
	if err != nil || edited != 1 {
		t.Fatalf("precondition: the file of the article is edited once: %d %v", edited, err)
	}
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "unreadable-1")
	if len(ids) != 0 || bundle["status"] != "complete" {
		t.Fatalf("the upgrade is complete and hands no article back: %v %v", ids, bundle)
	}
	// An empty batch that comes from a file it could not read does not say that nothing is left: it names the file among the unavailable
	// sources, and says to run wiki lint and prepare again.
	next, _ := bundle["next_action"].(string)
	if sources, _ := bundle["unavailable_sources"].([]any); len(sources) == 0 {
		t.Fatalf("the file that cannot be read is among unavailable_sources: %v", bundle)
	}
	for _, want := range []string{"cannot be read", "unavailable_sources", "shikii wiki lint", "prepare again"} {
		if !strings.Contains(next, want) {
			t.Errorf("the next action of the empty batch lacks %q: %q", want, next)
		}
	}
	if strings.Contains(next, "Nothing is left") || strings.Contains(next, "nothing more to do") {
		t.Errorf("the batch is empty because a file was not read, not because nothing waits: %q", next)
	}
}

// An article whose link target lost its sources comes back for the structural reason it has (the target is not counted as gone, which
// it is not: its sources are what is lost), and the agent can record that review through the bundle: the review is saved with the ref of
// the bundle, the article does not come back in the next bundle, and the record's own item is not refused. The usual maintenance still
// asks for the target's sources before it offers the article (MaintenanceForPages), so the reply of the record also carries that
// refusal as procedure_reviews; the review is recorded all the same.
func TestAnArticleThatLinksToABrokenSourceIsReviewedAndRecordedThroughTheBundle(t *testing.T) {
	repo, root, _ := planningFixture(t)
	b := notebook.Book{Root: root, Scope: feedbackScope(repo)}
	capture := func(title string) string {
		s, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: title, Content: "Keep existing evidence and current preferences.", Reference: "synthetic", Version: "1", ObservedAt: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	own, targetSource := capture("Original rule"), capture("Evidence of the target")
	target := loopPage(t, b, targetSource, map[string]any{"title": "Release rule target", "kind": "rule", "scene": "when releasing"})
	loopPage(t, b, own, map[string]any{"title": "Release rule other", "kind": "rule", "scene": "when releasing"})
	for i := 1; i <= 3; i++ {
		loopPage(t, b, own, map[string]any{"title": fmt.Sprintf("Testing rule %d", i), "kind": "rule", "scene": "when testing"})
	}
	partner := loopPage(t, b, own, map[string]any{"title": "Pair rule b", "kind": "rule", "scene": "when pairing"})
	linking := loopPage(t, b, own, map[string]any{"title": "Pair rule a", "kind": "rule", "scene": "when pairing", "related": []string{target.ID}})
	for round := 0; ; round++ {
		u, err := b.MemoryUpgrade()
		if err != nil {
			t.Fatal(err)
		}
		if u.Status == "complete" {
			break
		}
		if round > 20 || len(u.Tasks) == 0 {
			t.Fatalf("the upgrade does not settle: %+v", u)
		}
		for _, task := range u.Tasks {
			if _, err := b.Maintain(notebook.MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Checked the sources and the current policy."}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// the partner goes (the linking article is alone in its scene now), and the target loses the file of its source
	if _, _, err := b.Withdraw(notebook.Withdrawal{ID: partner.ID, Revision: partner.Revision, Sources: []string{own}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	broken := 0
	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == targetSource+".json" {
			broken++
			return os.WriteFile(path, []byte(`{"changed":true}`), 0o600)
		}
		return err
	}); err != nil || broken != 1 {
		t.Fatalf("precondition: the source file of the target is changed once: %d %v", broken, err)
	}
	reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, "broken-link-1")
	if !slices.Contains(ids, linking.ID) || refs[linking.ID] == "" {
		t.Fatalf("the article that links to the broken source comes back for its structure: %v", ids)
	}
	for _, raw := range bundle["pages"].([]any) {
		task := loopObject(t, loopObject(t, raw)["task"])
		if task["page_id"] == linking.ID {
			reasons := toStrings(task["reasons"])
			if !slices.Contains(reasons, "scene-alone") || slices.Contains(reasons, "related-gone") {
				t.Fatalf("it is alone in its scene, and its link is not gone: %v", reasons)
			}
		}
	}
	rec, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{map[string]any{"ref": refs[linking.ID], "reason": "Read the article; its scene stays as it is."}}})
	if err != nil {
		t.Fatal(err)
	}
	recorded, _ := loopObject(t, rec["reflection"])["maintenance"].([]any)
	if len(recorded) != 1 || loopObject(t, recorded[0])["page_id"] != linking.ID || loopObject(t, rec["reflection"])["complete"] != true {
		t.Fatalf("the review of the article is recorded: %v", rec)
	}
	refused, _ := rec["errors"].([]any)
	for _, raw := range refused {
		if item := loopObject(t, raw); item["ref"] != "procedure_reviews" {
			t.Fatalf("the review itself is not refused: %v", item)
		}
	}
	_, _, ids, _ = upgradeBundle(t, repo, root, b, "broken-link-2")
	if slices.Contains(ids, linking.ID) {
		t.Fatalf("a recorded review settles the reason: the article does not come back: %v", ids)
	}
}
