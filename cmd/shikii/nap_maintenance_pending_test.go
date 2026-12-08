package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// `shikii nap` said "nothing is left" when the memory upgrade was complete and no article waited for a structural reason, while
// `shikii wiki query` still named the articles the usual maintenance waits for (found with a real agent on 0.46.1). The articles that
// wait for the usual maintenance (never reviewed, changed since their review, new delivery evidence, 30 days since the review) are in
// the range of the nap now: nap and the query memory-upgrade count them in memory_upgrade.maintenance_pending, and the query hands them
// out ten at a time after the structural ones, the same way, until none is left.

// maintenanceWiki is a project of n articles of one scene (none stands alone) whose memory upgrade is complete, with the working
// folder of the test in the project, so that `shikii nap` runs in it.
func maintenanceWiki(t *testing.T, n int) (repo, root string, b notebook.Book, pages []notebook.Page, source string) {
	t.Helper()
	repo, root, _ = planningFixture(t)
	t.Chdir(repo)
	b = notebook.Book{Root: root, Scope: feedbackScope(repo)}
	s, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: "Original rule", Content: "Keep existing evidence and current preferences.", Reference: "synthetic", Version: "1", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n; i++ {
		pages = append(pages, loopPage(t, b, s.ID, map[string]any{"title": fmt.Sprintf("Care rule %02d", i)}))
	}
	completeTheUpgrade(t, b)
	return repo, root, b, pages, s.ID
}

// patchLesson changes a page through the wiki patch entry, as an agent does, and returns the page as saved.
func patchLesson(t *testing.T, b notebook.Book, source string, p notebook.Page) notebook.Page {
	t.Helper()
	v, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": map[string]any{"id": p.ID, "revision": p.Revision, "sources": []string{source}, "change_reason": "Add the checked background.", "edits": []any{map[string]any{"field": "body", "before": "", "after": "Checked background of " + p.Title + "."}}}})
	if err != nil {
		t.Fatal(err)
	}
	saved := loopObject(t, loopObject(t, v)["page"])
	p.Revision, _ = saved["revision"].(string)
	return p
}

// ageReviewOf moves the time of the recorded review of a page back by days: the test moves the clock by what the record says, it does not wait.
func ageReviewOf(t *testing.T, root, id string, days int) {
	t.Helper()
	path := ""
	if err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == ".maintenance.json" {
			path = p
		}
		return err
	}); err != nil || path == "" {
		t.Fatalf("the record of the reviews: %q %v", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]map[string]any
	if err := json.Unmarshal(data, &records); err != nil || records[id] == nil {
		t.Fatalf("a review of %s is recorded: %v", id, err)
	}
	records[id]["at"] = time.Now().Add(-time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339Nano)
	data, _ = json.Marshal(records)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// napUpgrade is memory_upgrade of what `shikii nap` prints now (read as a map, so a field that is not there is not there).
func napUpgrade(t *testing.T) (upgrade map[string]any, nextAction string) {
	t.Helper()
	out := capture(t, func() error { return cmdNap(nil) })
	var shown map[string]any
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("one JSON object: %v\n%s", err, out)
	}
	upgrade, _ = shown["memory_upgrade"].(map[string]any)
	nextAction, _ = shown["next_action"].(string)
	return upgrade, nextAction
}

func recordBundle(t *testing.T, b notebook.Book, reply map[string]any, ids []string, refs map[string]string) {
	t.Helper()
	items := []any{}
	for _, id := range ids {
		items = append(items, map[string]any{"ref": refs[id], "reason": "Read the article against its sources; it stands."})
	}
	r, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": items})
	if err != nil || r["complete"] != true || len(refusedMaintenance(r)) != 0 {
		t.Fatalf("the batch is recorded: %v %v", r, err)
	}
}

// The nap counts what the usual maintenance waits for, with the upgrade complete and no structural reason: changed since the review,
// never reviewed, and reviewed 30 days ago. Before, none of them was in the output.
func TestNapCountsTheArticlesTheUsualMaintenanceWaitsFor(t *testing.T) {
	_, root, b, pages, source := maintenanceWiki(t, 5)
	if mu, _ := napUpgrade(t); mu["status"] != "complete" || mu["maintenance_pending"] != nil || mu["structure_pending"] != nil {
		t.Fatalf("nothing waits yet, and neither field is printed: %v", mu)
	}
	patchLesson(t, b, source, pages[0])
	patchLesson(t, b, source, pages[1])
	loopPage(t, b, source, map[string]any{"title": "A rule written after the upgrade"})
	ageReviewOf(t, root, pages[2].ID, 31)
	ageReviewOf(t, root, pages[3].ID, 29) // not yet: 29 days
	mu, next := napUpgrade(t)
	if mu["status"] != "complete" || mu["maintenance_pending"] != float64(4) || mu["structure_pending"] != nil {
		t.Fatalf("four wait: two changed, one new, one reviewed 31 days ago; the one reviewed 29 days ago does not: %v", mu)
	}
	if !strings.Contains(next, "maintenance_pending") || !strings.Contains(next, "structure_pending") {
		t.Errorf("the next action names both numbers: %q", next)
	}
	// negative: the usual maintenance of the ordinary work still names two at a time, whatever the number is
	view, err := improvementCall(t, b, map[string]any{"operation": "query"})
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := loopObject(t, view)["maintenance"].([]any); len(list) != 2 {
		t.Fatalf("a query without words lists the maintenance two at a time: %d", len(list))
	}
}

// The next action goes on until both numbers are gone and says so; it is not the sentence that stopped at the structural reasons.
func TestTheNapNextActionGoesOnUntilNeitherNumberIsLeft(t *testing.T) {
	maintenanceWiki(t, 3)
	_, next := napUpgrade(t)
	for _, want := range []string{"structure_pending", "maintenance_pending", "until both are gone"} {
		if !strings.Contains(next, want) {
			t.Errorf("the next action lacks %q: %s", want, next)
		}
	}
}

// Twelve articles wait: the query memory-upgrade hands out ten, then two, each once, every page with the task the usual maintenance gives
// it, and the nap and the batch agree on the number at each step. At the end nothing is printed for either, and the reply says there is
// nothing more to do.
func TestTheQueryMemoryUpgradeHandsOutTheUsualMaintenanceUntilTheNapHasNothingLeft(t *testing.T) {
	repo, root, b, pages, source := maintenanceWiki(t, 12)
	want := []string{}
	for _, p := range pages {
		patchLesson(t, b, source, p)
		want = append(want, p.ID)
	}
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != float64(12) || mu["status"] != "complete" {
		t.Fatalf("twelve wait: %v", mu)
	}
	got := []string{}
	for round, wantBatch := range []int{10, 2} {
		reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, fmt.Sprintf("usual-%d", round))
		if len(ids) != wantBatch || bundle["maintenance_pending"] != float64(12-10*round) || bundle["structure_pending"] != nil || bundle["status"] != "complete" {
			t.Fatalf("round %d: %d pages of the %d that wait: %v", round, len(ids), 12-10*round, bundle)
		}
		next, _ := bundle["next_action"].(string)
		if !strings.Contains(next, fmt.Sprintf("%d articles still wait (maintenance_pending %d)", 12-10*round, 12-10*round)) || strings.Contains(next, "structure_pending") {
			t.Errorf("round %d: the next action counts what is left: %s", round, next)
		}
		for _, raw := range bundle["pages"].([]any) {
			task := loopObject(t, loopObject(t, raw)["task"])
			if reasons := toStrings(task["reasons"]); !slices.Contains(reasons, "page-or-related-changed") {
				t.Errorf("round %d: a page is here for the reason the usual maintenance gives: %v", round, reasons)
			}
		}
		for _, id := range ids {
			if slices.Contains(got, id) {
				t.Errorf("round %d: %s comes back after its review", round, id)
			}
			got = append(got, id)
		}
		recordBundle(t, b, reply, ids, refs)
		if mu, _ := napUpgrade(t); round == 0 && mu["maintenance_pending"] != float64(2) {
			t.Fatalf("the nap sees the two that are left: %v", mu)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("every article came once: %v want %v", got, want)
	}
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "usual-last")
	next, _ := bundle["next_action"].(string)
	if len(ids) != 0 || bundle["maintenance_pending"] != nil || !strings.Contains(next, "Nothing is left") {
		t.Fatalf("nothing is left and the reply says so: %d pages %v", len(ids), bundle)
	}
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != nil || mu["status"] != "complete" {
		t.Fatalf("the nap prints neither field: %v", mu)
	}
	// The next notice reopens the upgrade (a completed one starts again, and only what changed since comes back for review): the twelve
	// articles whose review was just recorded are not asked for again.
	if err := b.RefreshMemoryUpgrade(); err != nil {
		t.Fatal(err)
	}
	if mu, _ := napUpgrade(t); mu["status"] != "complete" || mu["reviewed"] != float64(12) || mu["maintenance_pending"] != nil {
		t.Fatalf("a review recorded after the upgrade was complete still counts when the upgrade is reopened: %v", mu)
	}
}

// Structural reasons first, then the usual maintenance, in one list, each counted once: an article that is alone in its scene and also
// changed is a structural one only.
func TestTheStructuralReasonsComeBeforeTheUsualMaintenanceAndNoArticleIsCountedTwice(t *testing.T) {
	repo, root, b, alone, steady := structureUpgradeFixture(t, 3)
	sourceID := alone[0].Sources[0].ID
	patchLesson(t, b, sourceID, alone[0]) // alone in its scene, and changed
	patchLesson(t, b, sourceID, steady[0])
	patchLesson(t, b, sourceID, steady[1])
	mu, _ := napUpgrade(t)
	if mu["structure_pending"] != float64(3) || mu["maintenance_pending"] != float64(2) {
		t.Fatalf("three wait for a structural reason, two for the usual maintenance, and none of them twice: %v", mu)
	}
	reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, "mixed-1")
	if len(ids) != 5 || bundle["structure_pending"] != float64(3) || bundle["maintenance_pending"] != float64(2) {
		t.Fatalf("five pages in one batch: %v", bundle)
	}
	first := slices.Clone(ids[:3])
	slices.Sort(first)
	wantFirst := []string{alone[0].ID, alone[1].ID, alone[2].ID}
	slices.Sort(wantFirst)
	if !slices.Equal(first, wantFirst) || !slices.Contains([]string{steady[0].ID, steady[1].ID}, ids[3]) || !slices.Contains([]string{steady[0].ID, steady[1].ID}, ids[4]) {
		t.Fatalf("the three alone come first, then the two steady ones: %v", ids)
	}
	recordBundle(t, b, reply, ids, refs)
	if mu, _ = napUpgrade(t); mu["structure_pending"] != nil || mu["maintenance_pending"] != nil {
		t.Fatalf("one record settled all five: %v", mu)
	}
}

// Negative: while the upgrade is open the nap and the batch are what they were: the number is not printed (the articles that wait for
// the usual maintenance come after the upgrade is complete), and the batch holds the upgrade's own pages with its own advice.
func TestWhileTheUpgradeIsOpenTheNapAndTheBatchAreWhatTheyWere(t *testing.T) {
	repo, root, b := upgradeBatchFixture(t, 12)
	t.Chdir(repo)
	mu, _ := napUpgrade(t)
	if mu["status"] == "complete" || mu["maintenance_pending"] != nil {
		t.Fatalf("an open upgrade prints no maintenance_pending: %v", mu)
	}
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "open-1")
	next, _ := bundle["next_action"].(string)
	if len(ids) != notebook.MemoryUpgradeBatch || bundle["maintenance_pending"] != nil || next != memoryUpgradeNext {
		t.Fatalf("ten of the upgrade's own pages with the advice of an upgrade in progress: %d %v", len(ids), bundle)
	}
	for _, raw := range bundle["pages"].([]any) {
		if reasons := toStrings(loopObject(t, loopObject(t, raw)["task"])["reasons"]); !slices.Contains(reasons, "memory-upgrade") {
			t.Errorf("a page of the open upgrade carries the upgrade's reason: %v", reasons)
		}
	}
}

// Negative: a withdrawn article is not counted, and an article whose review was recorded does not come back in the batch or the count.
func TestAWithdrawnArticleAndAReviewedArticleAreNotCountedByTheNap(t *testing.T) {
	repo, root, b, pages, source := maintenanceWiki(t, 5)
	saved := []notebook.Page{}
	for _, p := range pages[:3] {
		saved = append(saved, patchLesson(t, b, source, p))
	}
	if _, _, err := b.Withdraw(notebook.Withdrawal{ID: saved[0].ID, Revision: saved[0].Revision, Sources: []string{source}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != float64(2) {
		t.Fatalf("the withdrawn article is not counted: %v", mu)
	}
	reply, _, ids, refs := upgradeBundle(t, repo, root, b, "withdrawn-1")
	if len(ids) != 2 || slices.Contains(ids, saved[0].ID) {
		t.Fatalf("the withdrawn article is not handed out: %v", ids)
	}
	recordBundle(t, b, reply, ids[:1], refs)
	if mu, _ := napUpgrade(t); mu["maintenance_pending"] != float64(1) {
		t.Fatalf("the article whose review is recorded is not counted: %v", mu)
	}
	_, _, ids, _ = upgradeBundle(t, repo, root, b, "withdrawn-2")
	if len(ids) != 1 {
		t.Fatalf("only the one that was not reviewed comes: %v", ids)
	}
}
