package notebook

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// completedUpgradeWiki is a wiki of sixteen articles whose memory upgrade is complete: fourteen in "when testing", two in "when releasing".
func completedUpgradeWiki(t *testing.T) (b Book, src string, testing14, releasing2 []Page) {
	t.Helper()
	b = Book{Root: t.TempDir(), Scope: "/work/project"}
	src = seed(t, b, 1)
	for i := 0; i < 14; i++ {
		testing14 = append(testing14, structureArticle(t, b, src, fmt.Sprintf("Testing rule %02d", i), "rule", "when testing"))
	}
	for i := 0; i < 2; i++ {
		releasing2 = append(releasing2, structureArticle(t, b, src, fmt.Sprintf("Release step %d", i), "howto", "when releasing"))
	}
	u, err := b.MemoryUpgrade()
	for rounds := 0; err == nil && u.Status != "complete" && rounds < 10; rounds++ {
		for _, task := range u.Tasks {
			reviewNoChange(t, b, task)
		}
		u, err = b.MemoryUpgrade()
	}
	if err != nil || u.Status != "complete" {
		t.Fatalf("the upgrade completes: %+v %v", u, err)
	}
	return b, src, testing14, releasing2
}

// A complete upgrade hands back its articles ten at a time for a structural reason, and says how many wait in all, so an agent knows when it is done.
func TestACompleteUpgradeSaysHowManyArticlesWaitForAStructuralReason(t *testing.T) {
	b, _, testing14, _ := completedUpgradeWiki(t)
	for i := 0; i < 12; i++ { // twelve of them are filed under a scene of their own: each is alone in it now
		if _, err := b.Classify(testing14[i].ID, "rule", fmt.Sprintf("when alone %02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	hook, err := b.MemoryUpgrade()
	if err != nil || hook.StructurePending != 0 || len(hook.Tasks) != 0 {
		t.Fatalf("the hook's own ask reads the checkpoint alone and counts nothing: %+v %v", hook, err)
	}
	u, err := b.MemoryUpgradeReview()
	if err != nil || u.Status != "complete" || len(u.Tasks) != MemoryUpgradeBatch || u.StructurePending != 12 {
		t.Fatalf("a batch of ten and the number of all that wait: %+v %v", u, err)
	}
	for _, task := range u.Tasks {
		reviewNoChange(t, b, task)
	}
	if u, err = b.MemoryUpgradeReview(); err != nil || len(u.Tasks) != 2 || u.StructurePending != 2 {
		t.Fatalf("ten were reviewed, two wait: %+v %v", u, err)
	}
	for _, task := range u.Tasks {
		reviewNoChange(t, b, task)
	}
	u, err = b.MemoryUpgradeReview()
	if err != nil || len(u.Tasks) != 0 || u.StructurePending != 0 {
		t.Fatalf("the batch is empty and the number is 0: %+v %v", u, err)
	}
	data, _ := json.Marshal(u)
	if strings.Contains(string(data), "structure_pending") {
		t.Fatalf("the field is left out when it is 0: %s", data)
	}
	u.StructurePending = 3
	if data, _ = json.Marshal(u); !strings.Contains(string(data), `"structure_pending":3`) {
		t.Fatalf("the field is called structure_pending: %s", data)
	}
}

// While the upgrade is still open, the number is the articles it counts as reviewed that wait for a structural reason; the others wait for the upgrade.
func TestAnOpenUpgradeCountsOnlyTheReviewedArticlesThatWaitForAStructuralReason(t *testing.T) {
	b, src, testing14, releasing2 := completedUpgradeWiki(t)
	// one article of the pair of the releasing topic moves away: the other one is alone now, and nothing about it changed (its review stands)
	if _, err := b.Classify(releasing2[0].ID, "howto", "when testing"); err != nil {
		t.Fatal(err)
	}
	structureArticle(t, b, src, "Newcomer", "rule", "when testing")
	if err := b.RefreshMemoryUpgrade(); err != nil {
		t.Fatal(err)
	}
	u, err := b.MemoryUpgradeReview()
	titles := []string{}
	for _, task := range u.Tasks {
		titles = append(titles, task.Title)
	}
	if err != nil || u.Status != "upgrading" || u.StructurePending != 1 || len(testing14) != 14 || len(titles) != 3 || titles[2] != "Release step 1" {
		t.Fatalf("the article that is alone now waits for its structural reason, last in the batch; the moved article and the newcomer wait for the upgrade: %v %+v %v", titles, u.StructurePending, err)
	}
}

// The batch of the upgrade names the reasons of an article as the review of the same article does (a batch of the memory nap and the
// review the record hands back are the same task of the same article).
func TestTheUpgradeBatchNamesTheSameReasonsAsTheReviewOfTheArticle(t *testing.T) {
	b, src := structureWiki(t)
	target := structureArticle(t, b, src, "Link target", "rule", "when testing")
	body := "A body that says something."
	d := draft(src, "Linked article with a body")
	d.Kind, d.Scene, d.Related, d.Body = "rule", "when testing", []string{target.ID}, &body
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	structureArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	u, err := b.MemoryUpgrade()
	if err != nil || len(u.Tasks) == 0 {
		t.Fatalf("the batch: %+v %v", u, err)
	}
	seen := map[string]bool{}
	for _, task := range u.Tasks {
		review, err := b.MaintenanceForPages([]string{task.PageID})
		if err != nil || len(review) != 1 {
			t.Fatalf("the review of %s: %+v %v", task.Title, review, err)
		}
		without := func(reasons []string, base string) []string {
			return slices.DeleteFunc(slices.Clone(reasons), func(r string) bool { return r == base })
		}
		if got, want := without(task.Reasons, "memory-upgrade"), without(review[0].Reasons, "unreviewed"); !slices.Equal(got, want) {
			t.Fatalf("%s: the batch names %v and the review %v", task.Title, got, want)
		}
		for _, r := range task.Reasons {
			seen[r] = true
		}
	}
	for _, r := range []string{"unlinked", "summary-only", "scene-alone"} {
		if !seen[r] {
			t.Fatalf("the batch names %s for an article that has it: %v", r, seen)
		}
	}
}
