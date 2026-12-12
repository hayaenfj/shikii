package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/store"
)

// `shikii nap` and `shikii gc` go together: the nap counts what gc would remove (it removes nothing itself) and next_action asks the
// agent to run `shikii gc --apply` once the rest is done, so the records that never got a label do not pile up. The count is the one gc
// gives, and gc removes what the count said.

// napCleanupFixture is the store of the nap tests with what gc would remove already removed (the fixture keeps an old record of its own),
// so a test counts only the records it saves.
func napCleanupFixture(t *testing.T) store.Store {
	t.Helper()
	st, _, _, _, _ := memoryEffectFixture(t)
	if err := cmdGC([]string{"--store", st.Dir, "--apply"}); err != nil {
		t.Fatal(err)
	}
	return st
}

// napCleanupSeed saves records of one question: old without a label (the ones to remove), old with a label, and two without one that
// are not 30 days old (15 days and one hour): the 15 days one is the one a nap that counted with a shorter age than gc would count.
func napCleanupSeed(t *testing.T, st store.Store, oldUnlabeled int) {
	t.Helper()
	old := time.Now().Add(-45 * 24 * time.Hour)
	for i := 0; i < oldUnlabeled; i++ {
		if err := st.AppendRecord(store.Record{TraceID: "old-unlabeled-" + string(rune('a'+i)), SpecID: "synthetic", At: old}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AppendRecord(store.Record{TraceID: "old-labeled", SpecID: "synthetic", At: old}); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendLabel(store.Label{TraceID: "old-labeled", SpecID: "synthetic", SpecHash: "h", Model: "m", Truth: "yes", Source: "human", At: old}); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendRecord(store.Record{TraceID: "fifteen-days-unlabeled", SpecID: "synthetic", At: time.Now().Add(-15 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendRecord(store.Record{TraceID: "recent-unlabeled", SpecID: "synthetic", At: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
}

func napCleanupOfOutput(t *testing.T, out string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("one JSON object: %v\n%s", err, out)
	}
	c, _ := v["cleanup"].(map[string]any)
	return c
}

func TestNapCountsTheRecordsGCWouldRemoveAndRemovesNone(t *testing.T) {
	st := napCleanupFixture(t)
	napCleanupSeed(t, st, 3)
	_, out := decodeNapOutput(t)
	c := napCleanupOfOutput(t, out)
	if c == nil || c["unlabeled_records"] != float64(3) || c["older_than"] != "30d" {
		t.Fatalf("the nap counts the 3 old records with no label, and says how old: %v\n%s", c, out)
	}
	rows, err := st.Records("synthetic", 0)
	if err != nil || len(rows) != 3+3 {
		t.Fatalf("a nap removes nothing: %d rows, %v", len(rows), err)
	}
}

func TestNapLeavesCleanupOutWhenNothingIsOldAndUnlabeled(t *testing.T) {
	st := napCleanupFixture(t)
	napCleanupSeed(t, st, 0)
	_, out := decodeNapOutput(t)
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("one JSON object: %v\n%s", err, out)
	}
	if _, there := v["cleanup"]; there {
		t.Fatalf("no old record without a label: no cleanup key\n%s", out)
	}
}

func TestWhatTheNapCountedIsWhatGCRemoves(t *testing.T) {
	st := napCleanupFixture(t)
	napCleanupSeed(t, st, 4)
	const rowsSaved = 4 + 3
	_, out := decodeNapOutput(t)
	c := napCleanupOfOutput(t, out)
	if c == nil {
		t.Fatalf("premise: the nap lists the records to clean\n%s", out)
	}
	counted := int(c["unlabeled_records"].(float64))
	if err := cmdGC([]string{"--store", st.Dir, "--apply"}); err != nil {
		t.Fatal(err)
	}
	rows, err := st.Records("synthetic", 0)
	if err != nil || len(rows) != rowsSaved-counted {
		t.Fatalf("gc --apply removes what the nap counted (%d): %d rows left, %v", counted, len(rows), err)
	}
	_, out = decodeNapOutput(t)
	if c := napCleanupOfOutput(t, out); c != nil {
		t.Fatalf("after gc there is nothing to clean: %v", c)
	}
}

func TestNapNextActionAsksForGCApplyOnlyAfterTheOtherSteps(t *testing.T) {
	last := strings.LastIndex(napNextAction, "5) ")
	if last < 0 || !strings.Contains(napNextAction[last:], "shikii gc --apply") || !strings.Contains(napNextAction[last:], "cleanup") {
		t.Fatalf("step 5 of next_action asks for `shikii gc --apply` when cleanup is listed")
	}
	if strings.Contains(napNextAction[:last], "gc --apply") {
		t.Fatalf("gc comes after the steps that read and save")
	}
}
