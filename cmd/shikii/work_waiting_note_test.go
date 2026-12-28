package main

import (
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

func routingNote(title string, sources ...string) map[string]any {
	return map[string]any{"title": title, "lesson": title + ".", "body": title + " body.", "applies_to": "invoice routing", "kind": "rule", "scene": "routing invoices", "sources": sources}
}

// waitingNote saves one article, then records a result with a note that waits for its placement. It returns the receipt, the
// waiting note's ref, its required ref, the first candidate and the reply.
func waitingNote(t *testing.T) (b notebook.Book, receipt any, waiting, required, candidate string, reply map[string]any) {
	t.Helper()
	repo, root, _ := planningFixture(t)
	b = notebook.Book{Root: root, Scope: feedbackScope(repo)}
	record := func(changed, title string) map[string]any {
		prep, err := workCall(t, b, "prepare", map[string]any{"query": "invoice routing", "request": changed})
		if err != nil {
			t.Fatal(err)
		}
		receipt = prep["receipt"]
		reply, err := workCall(t, b, "record", map[string]any{"receipt": receipt, "observations": []any{map[string]any{"kind": "test", "title": changed, "content": changed}},
			"result": map[string]any{"changed": changed, "evidence": []string{"new1"}}, "notes": []any{routingNote(title, "new1")}})
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	record("first work", "Invoice routing goes to accounting")
	reply = record("second work", "Invoice routing copies go to legal")
	pending := loopObject(t, reply["pending"].([]any)[0])
	waiting = pending["ref"].(string)
	candidate = loopObject(t, pending["candidates"].([]any)[0])["ref"].(string)
	for ref := range loopObject(t, loopObject(t, reply["reasoning"])["pending_notes"]) {
		required = ref
	}
	if waiting == "" || required == "" {
		t.Fatalf("setup: %v", reply)
	}
	return
}

func waitingRecord(t *testing.T, b notebook.Book, receipt any, work map[string]any) map[string]any {
	t.Helper()
	work["receipt"] = receipt
	reply, err := workCall(t, b, "record", work)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func waitingDone(t *testing.T, reply map[string]any) {
	t.Helper()
	reasoning := loopObject(t, reply["reasoning"])
	if reply["complete"] != true || reasoning["complete"] != true || reasoning["wiki_pending"] != false {
		t.Fatalf("the work stays open: errors=%v pending_notes=%v next=%v", reply["errors"], reasoning["pending_notes"], reasoning["next"])
	}
}

// waitingFinish resolves what the reply lists as pending with target new, then reports the result again when the work changed since.
func waitingFinish(t *testing.T, b notebook.Book, receipt any, reply map[string]any) map[string]any {
	t.Helper()
	if pending, _ := reply["pending"].([]any); len(pending) > 0 {
		notes := []any{}
		for _, p := range pending {
			notes = append(notes, map[string]any{"ref": loopObject(t, p)["ref"], "target": "new"})
		}
		reply = waitingRecord(t, b, receipt, map[string]any{"notes": notes})
	}
	if reply["complete"] != true {
		reply = waitingRecord(t, b, receipt, map[string]any{"result": map[string]any{"changed": "the result after the note", "evidence": []string{"observed1"}}})
	}
	return reply
}

func TestRequiredRefOfAWaitingNoteClosesTheWork(t *testing.T) {
	t.Run("target new", func(t *testing.T) {
		b, receipt, _, required, _, _ := waitingNote(t)
		reply := waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": required, "target": "new"}}})
		waitingDone(t, waitingFinish(t, b, receipt, reply))
	})
	t.Run("candidate and edits", func(t *testing.T) {
		b, receipt, _, required, candidate, _ := waitingNote(t)
		reply := waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": required, "target": candidate, "edits": []any{map[string]any{"field": "lesson", "before": "goes to accounting", "after": "goes to accounting and legal"}}}}})
		waitingDone(t, reply)
	})
	t.Run("full corrected note", func(t *testing.T) {
		b, receipt, _, required, _, _ := waitingNote(t)
		note := routingNote("Invoice routing copies go to the legal team", "observed1")
		note["ref"] = required
		reply := waitingRecord(t, b, receipt, map[string]any{"notes": []any{note}})
		waitingDone(t, waitingFinish(t, b, receipt, reply))
	})
	t.Run("same content with other sources", func(t *testing.T) {
		b, receipt, _, _, _, _ := waitingNote(t)
		reply := waitingRecord(t, b, receipt, map[string]any{"observations": []any{map[string]any{"kind": "test", "title": "more", "content": "more"}}, "notes": []any{routingNote("Invoice routing copies go to legal", "observed1", "new1")}})
		waitingDone(t, waitingFinish(t, b, receipt, reply))
	})
}

func TestNextNamesTheWaitingNoteBeforeTheResultRef(t *testing.T) {
	b, receipt, _, _, _, reply := waitingNote(t)
	reasoning := loopObject(t, reply["reasoning"])
	next := reasoning["next"].(string)
	if strings.HasPrefix(next, "Record result:{ref:<result_source>}") {
		followed := waitingRecord(t, b, receipt, map[string]any{"result": map[string]any{"ref": reasoning["result_source"]}})
		t.Fatalf("next = %q\nfollowing it is refused: %v", next, followed["errors"])
	}
	if !strings.Contains(next, "pending_notes") {
		t.Fatalf("next names no waiting note: %q", next)
	}
}

func TestResolvedNoteRefSentAgainIsARetry(t *testing.T) {
	b, receipt, waiting, _, _, _ := waitingNote(t)
	resolve := func() map[string]any {
		return waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": waiting, "target": "new"}}})
	}
	waitingDone(t, resolve())
	waitingDone(t, resolve())
	if pages, err := b.Live(); err != nil || len(pages) != 2 {
		t.Fatalf("pages=%d err=%v", len(pages), err)
	}
}

// A challenged trial that no judgment has cited keeps the work open, and the result's ref alone is refused: next says to cite it.
func TestNextNamesTheUncitedTrialBeforeTheResultRef(t *testing.T) {
	_, _, b, p := reasoningFixture(t)
	saveReasoning(t, b, p["receipt"], reasoningInput("start", "current"), nil)
	ref := trialSavedRef(t, trialRecord(t, b, p["receipt"], map[string]any{"plan": trialPlan("small", "current")}, nil), "trial")
	trialRecord(t, b, p["receipt"], map[string]any{"ref": ref, "result": map[string]any{"assessment": "challenges", "observed": "Another owner remained.", "evidence": []string{"new1"}}}, map[string]any{"observations": []any{trialObservation("Owners A and B.")}})
	reply, err := workCall(t, b, "record", map[string]any{"receipt": p["receipt"], "result": map[string]any{"changed": "tried it", "evidence": []string{"observed1"}}})
	if err != nil {
		t.Fatal(err)
	}
	next, _ := loopObject(t, reply["reasoning"])["next"].(string)
	if reply["complete"] == true || !strings.Contains(next, "unreviewed_trials") {
		t.Fatalf("complete=%v next=%q", reply["complete"], next)
	}
	update := reasoningInput("update", ref)
	update["assessment"], update["next_action"] = "revise", "Repair the owner condition."
	saveReasoning(t, b, p["receipt"], update, nil)
	reply, err = workCall(t, b, "record", map[string]any{"receipt": p["receipt"], "result": map[string]any{"changed": "tried it and judged the trial", "evidence": []string{"observed1"}}})
	if err != nil || reply["complete"] != true {
		t.Fatalf("doing what next says ends the work: %v %v", reply, err)
	}
}
