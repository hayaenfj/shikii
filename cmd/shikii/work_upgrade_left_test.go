package main

import (
	"strings"
	"testing"
)

// The reply that holds a batch of a complete upgrade used to say, as the reply of an upgrade in progress does, "Review one batch per task ...
// Resume remaining articles on the next task": an agent that read only the batch's reply stopped after one batch (found with a real
// agent on 0.46.1). It now says how many articles are left and what to do about them, and when none is it says there is nothing to do.

const inProgressAdvice = "Review one batch per task"

// While articles wait after the upgrade is complete, the batch's reply names the number left, the batch in hand and the way to go on.
func TestTheBatchOfACompleteUpgradeSaysHowManyAreLeftAndWhatToDo(t *testing.T) {
	repo, root, b, _, _ := structureUpgradeFixture(t, 12)
	reply, bundle, ids, refs := upgradeBundle(t, repo, root, b, "left-1")
	next, _ := bundle["next_action"].(string)
	for _, want := range []string{"complete", "12 articles still wait", "structure_pending 12", "these 10", "maintenance:[{ref,reason}]", "until nothing is left"} {
		if !strings.Contains(next, want) {
			t.Errorf("the next action of the first batch lacks %q: %s", want, next)
		}
	}
	if strings.Contains(next, inProgressAdvice) || strings.Contains(next, "next task") || strings.Contains(next, "maintenance_pending") {
		t.Errorf("the next action is not the advice of an upgrade in progress, and does not name a count that is 0: %s", next)
	}
	if len(next) > 330 {
		t.Errorf("the sentence is short (%d bytes): %s", len(next), next)
	}
	items := []any{}
	for _, id := range ids {
		items = append(items, map[string]any{"ref": refs[id], "reason": "Read the article; its scene stays as it is."})
	}
	if _, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": items}); err != nil {
		t.Fatal(err)
	}
	_, bundle, ids, _ = upgradeBundle(t, repo, root, b, "left-2")
	next, _ = bundle["next_action"].(string)
	if len(ids) != 2 || !strings.Contains(next, "2 articles still wait") || !strings.Contains(next, "these 2") {
		t.Fatalf("two are left, and the next action counts them: %d pages, %s", len(ids), next)
	}
}

// When nothing is left the reply of the preparation says so, in place of saying nothing (which is where an agent stopped or went on to
// look for more).
func TestTheReplyOfACompleteUpgradeWithNothingLeftSaysThereIsNothingToDo(t *testing.T) {
	repo, root, b, _, _ := structureUpgradeFixture(t, 1)
	reply, _, ids, refs := upgradeBundle(t, repo, root, b, "nothing-1")
	if _, err := workCall(t, b, "record", map[string]any{"receipt": reply["receipt"], "maintenance": []any{map[string]any{"ref": refs[ids[0]], "reason": "Read the article; its scene stays as it is."}}}); err != nil {
		t.Fatal(err)
	}
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "nothing-2")
	next, _ := bundle["next_action"].(string)
	if len(ids) != 0 || bundle["status"] != "complete" {
		t.Fatalf("precondition: complete, and no page is left: %v %v", ids, bundle)
	}
	for _, want := range []string{"Nothing is left", "complete", "nothing more"} {
		if !strings.Contains(next, want) {
			t.Errorf("the next action of the empty batch lacks %q: %q", want, next)
		}
	}
	if strings.Contains(next, inProgressAdvice) {
		t.Errorf("the next action is not the advice of an upgrade in progress: %s", next)
	}
}

// Negative: an upgrade in progress keeps its advice, the one that tells the agent to review a batch and go on with the next task.
func TestTheBatchOfAnUpgradeInProgressKeepsItsAdvice(t *testing.T) {
	repo, root, b := upgradeBatchFixture(t, 3)
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "progress-1")
	next, _ := bundle["next_action"].(string)
	if len(ids) != 3 || bundle["status"] == "complete" || next != memoryUpgradeNext || strings.Contains(next, "still wait") {
		t.Fatalf("the upgrade is in progress and its batch keeps the advice it had: %d %v %q", len(ids), bundle["status"], next)
	}
}
