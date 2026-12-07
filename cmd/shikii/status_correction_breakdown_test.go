package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/store"
)

// seedCorrections delivers four corrections to the project and assesses three of them in their own request: the agent said helpful
// without recording the behaviour (unknown), said unused without recording it (unknown), said helpful and followed, and one is left
// without an assessment (pending).
func seedCorrections(t *testing.T, st store.Store, scope string) {
	t.Helper()
	rows := []struct{ result, correctionResult string }{{"helpful", ""}, {"unused", ""}, {"helpful", "followed"}, {"", ""}}
	for i, row := range rows {
		id, rev := fmt.Sprintf("%016x", 0x700+i), fmt.Sprintf("%016x", 0x800+i)
		key := "lesson:" + id + ":" + rev
		q := store.MemoryQuote{Key: key, ID: id, Revision: rev, Lesson: "synthetic lesson", AppliesTo: "synthetic scene", Sources: []string{"0000000000000004"},
			Correction: &store.Correction{SourceID: "0000000000000004", Quote: "synthetic quote of the person", Action: "synthetic action to take next"}}
		d := store.MemoryDelivery{ID: fmt.Sprintf("%016x", 0x900+i), Scope: scope, Request: "synthetic request", Quotes: []store.MemoryQuote{q}}
		if err := st.SaveMemoryDelivery(d); err != nil {
			t.Fatal(err)
		}
		if row.result == "" {
			continue
		}
		a := store.MemoryAssessment{SourceID: d.ID, Key: key, Result: row.result, CorrectionResult: row.correctionResult, Decision: "synthetic decision", Evidence: "synthetic evidence", InRequest: true}
		if err := st.SaveMemoryAssessment(scope, a); err != nil {
			t.Fatal(err)
		}
	}
}

// The corrections line of `shikii status`, word for word: the window the counts are over, and the agent's own result beside an
// unknown count only when there is one (an unknown is not a failure the agent saw: it is a behaviour the agent did not record).
func TestCorrectionsLineWording(t *testing.T) {
	c := store.CorrectionStats{Delivered: 112, Followed: 3, Repeated: 2, NotApplicable: 1, Unknown: 100, UnknownHelpful: 90, UnknownUnused: 7, Pending: 6}
	for _, tc := range []struct {
		name   string
		c      store.CorrectionStats
		window int
		want   string
	}{
		{"unknown 0", store.CorrectionStats{Delivered: 6, Followed: 4, Repeated: 1, NotApplicable: 1}, 256,
			"  corrections delivered 6 (last 256 deliveries): followed 4, repeated 1, not applicable 1, unknown 0, pending 0"},
		{"unknown 1 or more", c, 256,
			"  corrections delivered 112 (last 256 deliveries): followed 3, repeated 2, not applicable 1, unknown 100 (agent reports: helpful 90, unused 7), pending 6"},
		{"unknown with no agent result of the two", store.CorrectionStats{Delivered: 2, Unknown: 2}, 256,
			"  corrections delivered 2 (last 256 deliveries): followed 0, repeated 0, not applicable 0, unknown 2 (agent reports: helpful 0, unused 0), pending 0"},
		{"window 0, unknown 0", store.CorrectionStats{Delivered: 6, Followed: 4, Repeated: 1, NotApplicable: 1}, 0,
			"  corrections delivered 6: followed 4, repeated 1, not applicable 1, unknown 0, pending 0"},
		{"window 0, unknown 1 or more", c, 0,
			"  corrections delivered 112: followed 3, repeated 2, not applicable 1, unknown 100 (agent reports: helpful 90, unused 7), pending 6"},
	} {
		if got := correctionsLine(tc.c, tc.window); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// From a real store: `shikii status` prints the line with the window of the report (256 recent deliveries) and the counts of the
// two results, and the same counts reach /v1/status and the reflection's memory_effect as new keys beside the old ones.
func TestStatusCorrectionBreakdownFromTheStore(t *testing.T) {
	st, scope, h, _, _ := memoryEffectFixture(t)
	seedCorrections(t, st, scope)

	var b strings.Builder
	printMemoryEffect(&b, st, scope, time.Now())
	want := "  corrections delivered 4 (last 256 deliveries): followed 1, repeated 0, not applicable 0, unknown 2 (agent reports: helpful 1, unused 1), pending 1\n"
	if !strings.Contains(b.String(), want) {
		t.Errorf("status prints the corrections line:\n%s\nwant a line %q", b.String(), want)
	}

	want4 := map[string]any{"delivered": 4.0, "followed": 1.0, "repeated": 0.0, "not_applicable": 0.0, "unknown": 2.0, "unknown_helpful": 1.0, "unknown_unused": 1.0, "pending": 1.0}
	sameCounts := func(where string, got map[string]any) {
		t.Helper()
		if len(got) != len(want4) {
			t.Errorf("%s: keys of the counts %v, want %v", where, got, want4)
		}
		for k, v := range want4 {
			if got[k] != v {
				t.Errorf("%s: %s = %v, want %v (counts %v)", where, k, got[k], v, got)
			}
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/status", nil))
	var page struct {
		Summary struct {
			Memory struct {
				Corrections map[string]any `json:"corrections"`
				Delivered   float64        `json:"delivered"`
			} `json:"memory"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("status JSON: %v %s", err, rec.Body.String())
	}
	if page.Summary.Memory.Delivered != 4 {
		t.Fatalf("the quotes the page counts are the four seeded: %s", rec.Body.String())
	}
	sameCounts("/v1/status summary.memory.corrections", page.Summary.Memory.Corrections)

	q := reflectCall(t, h, map[string]any{"operation": "query"})
	effect, _ := q["memory_effect"].(map[string]any)
	counts, _ := effect["corrections"].(map[string]any)
	sameCounts("reflect memory_effect.corrections", counts)
	if effect["window"] != 256.0 {
		t.Errorf("reflect memory_effect keeps its window: %v", effect["window"])
	}
}
