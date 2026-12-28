package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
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

// The same ref sent again with other edits, or into another place, is another resolution: nothing of it is saved, so the reply says so.
func TestAnotherResolutionOfASavedNoteIsNotCalledSaved(t *testing.T) {
	b, receipt, waiting, _, candidate, _ := waitingNote(t)
	edit := func(before, after string) map[string]any {
		return waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": waiting, "target": candidate, "edits": []any{map[string]any{"field": "lesson", "before": before, "after": after}}}}})
	}
	edit("goes to accounting", "goes to accounting and legal")
	r2 := edit("accounting and legal", "accounting, legal and audit")
	pages, _ := b.Live()
	found := false
	for _, p := range pages {
		found = found || strings.Contains(p.Lesson, "legal and audit")
	}
	if !found && r2["errors"] == nil {
		t.Error("the second, different edits were dropped and the reply says saved, no error")
	}
}

func TestTargetNewAfterAMergeIsNotCalledSaved(t *testing.T) {
	b, receipt, waiting, _, candidate, _ := waitingNote(t)
	waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": waiting, "target": candidate, "edits": []any{map[string]any{"field": "lesson", "before": "goes to accounting", "after": "goes to accounting and legal"}}}}})
	r2 := waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": waiting, "target": "new"}}})
	pages, _ := b.Live()
	if r2["errors"] == nil && len(pages) == 1 {
		t.Error("target new was asked, no article was made, and the reply says saved")
	}
}

// Two notes of one content share an obligation. When one draft is published, the other still waits, and pending_notes names it.
func TestTwoWaitingDraftsOfOneContentBothStayNamed(t *testing.T) {
	for _, how := range []string{"required", "second", "first"} {
		t.Run(how, func(t *testing.T) {
			b, receipt, w0, _, _, _ := waitingNote(t)
			waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": w0, "target": "new"}}})
			r := waitingRecord(t, b, receipt, map[string]any{"observations": []any{map[string]any{"kind": "test", "title": "m1", "content": "m1"}, map[string]any{"kind": "test", "title": "m2", "content": "m2"}},
				"notes": []any{routingNote("Invoice routing archive goes to storage", "new1"), routingNote("Invoice routing archive goes to storage", "new2")}})
			pend := r["pending"].([]any)
			notes := loopObject(t, r["reasoning"])["pending_notes"]
			if len(pend) != 2 {
				t.Fatalf("setup: two drafts must wait: %v", pend)
			}
			ref := loopObject(t, pend[0])["ref"].(string)
			if how == "second" {
				ref = loopObject(t, pend[1])["ref"].(string)
			}
			if how == "required" {
				for k := range loopObject(t, notes) {
					ref = k
				}
			}
			r = waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": ref, "target": "new"}}})
			r = waitingRecord(t, b, receipt, map[string]any{"result": map[string]any{"changed": "end", "evidence": []string{"observed1"}}})
			re := loopObject(t, r["reasoning"])
			if re["complete"] != true && re["pending_notes"] == nil {
				t.Error("stays open and names nothing to resolve")
			}
			// an article of that content exists now, so the draft goes into it
			prep, err := workCall(t, b, "prepare", map[string]any{"query": "Invoice routing archive goes to storage", "receipt": receipt})
			if err != nil {
				t.Fatal(err)
			}
			target := ""
			for _, k := range prep["knowledge"].([]any) {
				if a := loopObject(t, k); a["article"] != nil && loopObject(t, a["article"])["title"] == "Invoice routing archive goes to storage" {
					target = a["ref"].(string)
				}
			}
			for ref := range loopObject(t, re["pending_notes"]) {
				r = waitingRecord(t, b, prep["receipt"], map[string]any{"notes": []any{map[string]any{"ref": ref, "target": target, "edits": []any{map[string]any{"field": "lesson", "before": "goes to storage", "after": "goes to cold storage"}}}}})
				if r["errors"] != nil {
					t.Errorf("the draft that is named cannot be resolved: %v", r["errors"])
				}
			}
			receipt = prep["receipt"]
			waitingDone(t, waitingFinish(t, b, receipt, r))
		})
	}
}

// 0.48.1 left the draft of a published note behind, and the work never closed. The next record drops it; a draft that says anything the
// article does not hold is kept and named.
func TestADraftLeftBehindByAPublishedNoteIsDropped(t *testing.T) {
	b, receipt, waiting, _, _, _ := waitingNote(t)
	waitingRecord(t, b, receipt, map[string]any{"notes": []any{map[string]any{"ref": waiting, "target": "new"}}})
	pages, err := b.Live()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(pages, func(p notebook.Page) bool { return strings.Contains(p.Title, "legal") })
	if i < 0 {
		t.Fatalf("setup: %v", pages)
	}
	page := pages[i]
	left := notebook.Draft{Title: page.Title, Lesson: page.Lesson, Body: &page.Body, AppliesTo: page.AppliesTo, Kind: page.Kind, Scene: page.Scene, Sources: []string{page.Sources[0].ID}}
	corrected := left
	corrected.Correction = &store.Correction{}
	for name, draft := range map[string]notebook.Draft{"published": left, "says more": corrected} {
		w := &workState{Nonce: "n", Reasoning: &reasoningProgress{}, Pending: map[string]notebook.Draft{"note9": draft}, PendingOrigins: map[string]string{"note9": "k"}, PendingKeys: map[string]string{"k": "note9"}}
		commit := func(do func() error) error { return do() }
		if err := requireWaitingDrafts(b, w, func() error { return nil }, commit); err != nil {
			t.Fatal(name, err)
		}
		if kept := len(w.Pending) == 1 && len(w.Reasoning.RequiredNotes) == 1; kept != (name == "says more") {
			t.Errorf("%s: pending %v, required %v", name, w.Pending, w.Reasoning.RequiredNotes)
		}
	}
}
