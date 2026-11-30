package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// completeTheUpgrade reviews, with no change, every batch the memory upgrade hands out until it is complete.
func completeTheUpgrade(t *testing.T, book notebook.Book) {
	t.Helper()
	u, err := book.MemoryUpgrade()
	for rounds := 0; err == nil && u.Status != "complete" && rounds < 10; rounds++ {
		for _, task := range u.Tasks {
			if _, err := book.Maintain(notebook.MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Read the article; nothing to change."}); err != nil {
				t.Fatal(err)
			}
		}
		u, err = book.MemoryUpgrade()
	}
	if err != nil || u.Status != "complete" {
		t.Fatalf("the upgrade completes: %+v %v", u, err)
	}
}

// pairTheFirstTwo files the first article under the scene of the second: the wiki has a topic from then on, and every article that has a
// scene of its own is alone in it, though none of them changed.
func pairTheFirstTwo(t *testing.T, book notebook.Book, pages []notebook.Page) {
	t.Helper()
	if _, err := book.Classify(pages[0].ID, pages[0].Kind, pages[1].Scene); err != nil {
		t.Fatal(err)
	}
}

// After the upgrade says complete, the nap says how many articles still wait for a structural reason, and the agent prepares again until the
// number is 0 (the field is not there then).
func TestNapSaysHowManyArticlesWaitForAStructuralReasonAfterTheUpgradeIsComplete(t *testing.T) {
	st, scope, _, draft, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	pages := []notebook.Page{}
	for i := 0; i < 12; i++ {
		d := napDraft(draft, fmt.Sprintf("Rule number %02d", i), "0000000000000001")
		d.Scene = fmt.Sprintf("when handling case %02d", i)
		pages = append(pages, *saveNapArticle(t, book, d))
	}
	completeTheUpgrade(t, book)
	if r, out := decodeNapOutput(t); r.MemoryUpgrade.Status != "complete" || r.MemoryUpgrade.StructurePending != 0 || hasPendingField(t, out) {
		t.Fatalf("nothing waits while no article has a reason it lacks, and the field is not printed: %+v", r.MemoryUpgrade)
	}
	pairTheFirstTwo(t, book, pages)
	r, out := decodeNapOutput(t)
	if r.MemoryUpgrade.Status != "complete" || r.MemoryUpgrade.StructurePending != 11 || !hasPendingField(t, out) {
		t.Fatalf("the eleven that are alone now wait, more than one batch, and the upgrade stays complete: %+v", r.MemoryUpgrade)
	}
	if !strings.Contains(r.NextAction, "structure_pending") || !strings.Contains(r.NextAction, "until") {
		t.Fatalf("the next action says to prepare again until that number is 0: %q", r.NextAction)
	}
	u, err := book.MemoryUpgradeReview()
	if err != nil || len(u.Tasks) != notebook.MemoryUpgradeBatch {
		t.Fatalf("a batch of ten: %+v %v", u, err)
	}
	for _, task := range u.Tasks {
		if _, err := book.Maintain(notebook.MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Read the article; its scene stays."}); err != nil {
			t.Fatal(err)
		}
	}
	if r = decodeNap(t); r.MemoryUpgrade.StructurePending != 1 {
		t.Fatalf("one is left: %+v", r.MemoryUpgrade)
	}
	u, _ = book.MemoryUpgradeReview()
	for _, task := range u.Tasks {
		if _, err := book.Maintain(notebook.MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Read the article; its scene stays."}); err != nil {
			t.Fatal(err)
		}
	}
	if r, out = decodeNapOutput(t); r.MemoryUpgrade.StructurePending != 0 || hasPendingField(t, out) {
		t.Fatalf("none is left, and the field is left out when it is 0: %s", out)
	}
}

// hasPendingField says whether the printed report has structure_pending in its memory_upgrade (the next action names the field too, so the
// text is not searched).
func hasPendingField(t *testing.T, out string) bool {
	t.Helper()
	var shown struct {
		MemoryUpgrade map[string]any `json:"memory_upgrade"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	_, has := shown.MemoryUpgrade["structure_pending"]
	return has
}

// The reply to the preparation with query memory-upgrade carries the same number in memory_upgrade, and the preparation without it (the one the
// hook's start-of-work summary is made from) does not count.
func TestThePreparationOfTheUpgradeSaysHowManyArticlesWaitForAStructuralReason(t *testing.T) {
	repo, root, _ := planningFixture(t)
	b := notebook.Book{Root: root, Scope: feedbackScope(repo)}
	s, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: "Original rule", Content: "Keep existing evidence and current preferences.", Reference: "synthetic", Version: "1", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	pages := []notebook.Page{}
	for i := 0; i < 13; i++ {
		pages = append(pages, loopPage(t, b, s.ID, map[string]any{"title": fmt.Sprintf("Upgrade rule %02d", i), "scene": fmt.Sprintf("when handling case %02d", i)}))
	}
	completeTheUpgrade(t, b)
	pairTheFirstTwo(t, b, pages)
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "upgrade", "cwd": repo, "prompt": "Check the routing implementation."})
	v, err := workCall(t, b, "prepare", map[string]any{"session_id": "upgrade", "turn_id": loadSession(root, "upgrade").TurnID, "query": "memory-upgrade"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := v["memory_upgrade"].(map[string]any)
	if got, _ := u["pages"].([]any); u["status"] != "complete" || u["structure_pending"] != float64(11) || len(got) != notebook.MemoryUpgradeBatch {
		t.Fatalf("a batch of ten, and how many wait in all: %v", u)
	}
}
