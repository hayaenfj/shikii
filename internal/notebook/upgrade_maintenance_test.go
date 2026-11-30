package notebook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Once the memory upgrade is complete, the articles the usual maintenance waits for (never reviewed, changed since their review, new
// delivery evidence, 30 days since the review) are counted in MaintenancePending and handed out ten at a time by MemoryUpgradeReview,
// after the articles that wait for a structural reason. The usual maintenance, two at a time, and the hook's own ask are as they were.

// touch fills the empty body of an article with a patch, which changes its revision: its review no longer matches, and it waits.
func touch(t *testing.T, b Book, src string, p Page) Page {
	t.Helper()
	r, err := b.Patch(Patch{ID: p.ID, Revision: p.Revision, Sources: []string{src}, ChangeReason: "Add the checked background.", Edits: []TextEdit{{Field: "body", After: "Checked background of " + p.Title + "."}}})
	if err != nil {
		t.Fatal(err)
	}
	return *r.Page
}

func ids(tasks []MaintenanceTask) []string {
	out := []string{}
	for _, task := range tasks {
		out = append(out, task.PageID)
	}
	return out
}

func idsOfPages(pages []Page) []string {
	out := []string{}
	for _, p := range pages {
		out = append(out, p.ID)
	}
	return out
}

// ageReview moves the recorded review of an article back by days, which is what days passing since it was recorded look like
// (the maintenance reads the time of the review, not the clock of the test).
func ageReview(t *testing.T, b Book, id string, days int) {
	t.Helper()
	dir, err := b.directory(false, "pages")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".maintenance.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]map[string]any
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	if records[id] == nil {
		t.Fatalf("no review is recorded for %s", id)
	}
	records[id]["at"] = time.Now().Add(-time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339Nano)
	data, _ = json.Marshal(records)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A complete upgrade counts the articles that wait for the usual maintenance, hands out ten of them, and the number goes down as the
// reviews are recorded: every article comes once, and none comes again after its review.
func TestACompleteUpgradeCountsAndHandsOutTheUsualMaintenanceTenAtATime(t *testing.T) {
	b, src, testing14, _ := completedUpgradeWiki(t)
	want := []string{}
	for _, p := range testing14[:12] {
		touch(t, b, src, p)
		want = append(want, p.ID)
	}
	if hook, err := b.MemoryUpgrade(); err != nil || hook.MaintenancePending != 0 || len(hook.Tasks) != 0 {
		t.Fatalf("the hook's own ask reads the checkpoint alone and counts nothing: %+v %v", hook, err)
	}
	if tasks, err := b.Maintenance(); err != nil || len(tasks) != 2 {
		t.Fatalf("the usual maintenance still names two at a time: %d %v", len(tasks), err)
	}
	seen := []string{}
	for round, wantBatch := range []int{10, 2} {
		u, err := b.MemoryUpgradeReview()
		if err != nil || u.Status != "complete" || u.StructurePending != 0 || u.MaintenancePending != 12-10*round || len(u.Tasks) != wantBatch {
			t.Fatalf("round %d: a batch of %d of the %d that wait, and the upgrade stays complete: %+v %v", round, wantBatch, 12-10*round, u, err)
		}
		if u.Policy == "" {
			t.Errorf("round %d: the batch carries the policy it is reviewed by", round)
		}
		for _, task := range u.Tasks {
			if !slices.Contains(task.Reasons, "page-or-related-changed") || slices.Contains(task.Reasons, "memory-upgrade") {
				t.Errorf("round %d: an article is here for the reason the usual maintenance gives, not as the upgrade's own: %v", round, task.Reasons)
			}
			if slices.Contains(seen, task.PageID) {
				t.Errorf("round %d: %s comes back after its review", round, task.PageID)
			}
			seen = append(seen, task.PageID)
			reviewNoChange(t, b, task)
		}
	}
	slices.Sort(seen)
	slices.Sort(want)
	if !slices.Equal(seen, want) {
		t.Fatalf("every article that waited came once: %v want %v", seen, want)
	}
	u, err := b.MemoryUpgradeReview()
	if err != nil || len(u.Tasks) != 0 || u.MaintenancePending != 0 || u.Status != "complete" {
		t.Fatalf("nothing waits after the twelve reviews: %+v %v", u, err)
	}
	data, _ := json.Marshal(u)
	if strings.Contains(string(data), "maintenance_pending") {
		t.Fatalf("the field is left out when it is 0: %s", data)
	}
	u.MaintenancePending = 4
	if data, _ = json.Marshal(u); !strings.Contains(string(data), `"maintenance_pending":4`) {
		t.Fatalf("the field is called maintenance_pending: %s", data)
	}
}

// An article that waits for a structural reason is counted in StructurePending only, and is handed out before the ones that wait for the
// usual maintenance, even when it also changed (it is not counted twice).
func TestAnArticleThatWaitsForAStructuralReasonIsNotCountedAsMaintenanceToo(t *testing.T) {
	b, src, testing14, releasing2 := completedUpgradeWiki(t)
	alone := []Page{}
	for i := 0; i < 3; i++ { // filed under a scene of their own: each is alone in it, and its own review is stale since the save changed its revision
		if _, err := b.Classify(testing14[i].ID, "rule", fmt.Sprintf("when alone %02d", i)); err != nil {
			t.Fatal(err)
		}
		alone = append(alone, testing14[i])
	}
	for _, p := range releasing2 {
		touch(t, b, src, p)
	}
	u, err := b.MemoryUpgradeReview()
	if err != nil || u.StructurePending != 3 || u.MaintenancePending != 2 || len(u.Tasks) != 5 {
		t.Fatalf("three wait for a structural reason, two for the usual maintenance, five in the batch: %+v %v", u, err)
	}
	got := ids(u.Tasks)
	if !slices.Equal(got[3:], idsOfPages(releasing2)) && !slices.Equal(got[3:], []string{releasing2[1].ID, releasing2[0].ID}) {
		t.Errorf("the usual maintenance comes after the structural reasons: %v", got)
	}
	first := slices.Clone(got[:3])
	want := idsOfPages(alone)
	slices.Sort(first)
	slices.Sort(want)
	if !slices.Equal(first, want) {
		t.Errorf("the three that are alone come first: %v want %v", first, want)
	}
}

// Negative: an article whose review is recorded is not counted again, a withdrawn article is not counted, and an article declared
// blocked at its current revision is not handed out.
func TestTheUsualMaintenanceOfACompleteUpgradeLeavesOutWhatIsReviewedWithdrawnOrBlocked(t *testing.T) {
	b, src, testing14, _ := completedUpgradeWiki(t)
	edited := []Page{}
	for _, p := range testing14[:6] {
		edited = append(edited, touch(t, b, src, p))
	}
	if u, err := b.MemoryUpgradeReview(); err != nil || u.MaintenancePending != 6 {
		t.Fatalf("six wait: %+v %v", u, err)
	}
	withdraw(t, b, src, edited[0])
	u, err := b.MemoryUpgradeReview()
	if err != nil || u.MaintenancePending != 5 || slices.Contains(ids(u.Tasks), edited[0].ID) {
		t.Fatalf("a withdrawn article is not counted and not handed out: %+v %v", u, err)
	}
	for _, task := range u.Tasks {
		if task.PageID == edited[1].ID {
			reviewNoChange(t, b, task)
		}
	}
	if u, err = b.MemoryUpgradeReview(); err != nil || u.MaintenancePending != 4 || slices.Contains(ids(u.Tasks), edited[1].ID) {
		t.Fatalf("a reviewed article is not counted again: %+v %v", u, err)
	}
	dir, err := b.directory(false, "pages")
	if err != nil {
		t.Fatal(err)
	}
	c, err := readMemoryUpgrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	c.Blocked = map[string]memoryUpgradeBlock{edited[2].ID: {Revision: edited[2].Revision, Reason: "its original evidence cannot be read"}}
	if err := saveMemoryUpgrade(dir, c); err != nil {
		t.Fatal(err)
	}
	if u, err = b.MemoryUpgradeReview(); err != nil || u.MaintenancePending != 3 || slices.Contains(ids(u.Tasks), edited[2].ID) {
		t.Fatalf("an article declared blocked at its revision is neither counted nor handed out: %+v %v", u, err)
	}
	c.Blocked = map[string]memoryUpgradeBlock{edited[2].ID: {Revision: "0000000000000000", Reason: "an earlier revision"}}
	if err := saveMemoryUpgrade(dir, c); err != nil {
		t.Fatal(err)
	}
	if u, err = b.MemoryUpgradeReview(); err != nil || u.MaintenancePending != 4 || !slices.Contains(ids(u.Tasks), edited[2].ID) {
		t.Fatalf("a mark for another revision does not keep the article out: %+v %v", u, err)
	}
}

// The 30 days: an article reviewed 31 days ago waits again (the test moves the time of its recorded review), one reviewed 29 days ago does not,
// and the review made now settles it.
func TestAnArticleReviewedThirtyDaysAgoWaitsForTheUsualMaintenanceOnce(t *testing.T) {
	b, _, testing14, _ := completedUpgradeWiki(t)
	ageReview(t, b, testing14[0].ID, 31)
	ageReview(t, b, testing14[1].ID, 29)
	u, err := b.MemoryUpgradeReview()
	if err != nil || u.MaintenancePending != 1 || len(u.Tasks) != 1 || u.Tasks[0].PageID != testing14[0].ID || !slices.Contains(u.Tasks[0].Reasons, "periodic") {
		t.Fatalf("only the article reviewed 31 days ago waits, as a periodic review: %+v %v", u, err)
	}
	reviewNoChange(t, b, u.Tasks[0])
	if u, err = b.MemoryUpgradeReview(); err != nil || u.MaintenancePending != 0 || len(u.Tasks) != 0 {
		t.Fatalf("the review made now settles it: %+v %v", u, err)
	}
}

// Negative: while the upgrade is still open its batch holds its own articles and nothing else, and the number is not given: the articles
// that wait for the usual maintenance come after it is complete.
func TestAnOpenUpgradeKeepsItsBatchAndDoesNotCountTheUsualMaintenance(t *testing.T) {
	b, src, testing14, _ := completedUpgradeWiki(t)
	ageReview(t, b, testing14[5].ID, 31) // reviewed for the upgrade, and waiting for the usual maintenance
	structureArticle(t, b, src, "Newcomer", "rule", "when testing")
	if err := b.RefreshMemoryUpgrade(); err != nil {
		t.Fatal(err)
	}
	u, err := b.MemoryUpgradeReview()
	if err != nil || u.Status != "upgrading" || u.MaintenancePending != 0 || len(u.Tasks) != 1 || u.Tasks[0].Title != "Newcomer" {
		t.Fatalf("the open upgrade hands out its own article alone and counts no maintenance: %+v %v", u, err)
	}
	reviewNoChange(t, b, u.Tasks[0])
	u, err = b.MemoryUpgradeReview()
	if err != nil || u.Status != "complete" || u.MaintenancePending != 1 || len(u.Tasks) != 1 || u.Tasks[0].PageID != testing14[5].ID {
		t.Fatalf("once the upgrade is complete the article that waits for the usual maintenance comes: %+v %v", u, err)
	}
}

// The next notice reopens a completed upgrade and only what changed since comes back for review. An article that changed, waited for the
// usual maintenance and was reviewed then is reviewed for the upgrade too: it is not handed out a second time, and one that changes
// after its review is.
func TestAnArticleReviewedAfterTheUpgradeWasCompleteDoesNotComeBackWhenTheUpgradeIsReopened(t *testing.T) {
	b, src, testing14, _ := completedUpgradeWiki(t)
	touch(t, b, src, testing14[0])
	touched := touch(t, b, src, testing14[1])
	u, err := b.MemoryUpgradeReview()
	if err != nil || u.MaintenancePending != 2 {
		t.Fatalf("two wait: %+v %v", u, err)
	}
	for _, task := range u.Tasks {
		reviewNoChange(t, b, task)
	}
	if err := b.RefreshMemoryUpgrade(); err != nil {
		t.Fatal(err)
	}
	if u, err = b.MemoryUpgradeReview(); err != nil || u.Status != "complete" || u.Reviewed != 16 || len(u.Tasks) != 0 || u.MaintenancePending != 0 {
		t.Fatalf("both were reviewed since they changed, and the reopened upgrade asks for neither: %+v %v", u, err)
	}
	// negative: an article that changes after its review comes back for the upgrade
	if _, err := b.Patch(Patch{ID: touched.ID, Revision: touched.Revision, Sources: []string{src}, ChangeReason: "Change it again.", Edits: []TextEdit{{Field: "body", Before: "Checked background", After: "Rechecked background"}}}); err != nil {
		t.Fatal(err)
	}
	if err := b.RefreshMemoryUpgrade(); err != nil {
		t.Fatal(err)
	}
	if u, err = b.MemoryUpgradeReview(); err != nil || u.Status != "upgrading" || len(u.Tasks) != 1 || u.Tasks[0].PageID != touched.ID {
		t.Fatalf("the article changed after its review comes back for the upgrade: %+v %v", u, err)
	}
}
