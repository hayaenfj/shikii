package store

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"testing"
)

// breakdownRow is one delivery of one quote: a correction or a plain lesson, and how it was assessed (an empty result is not assessed).
type breakdownRow struct {
	correction       bool
	result           string // the assessment's result: helpful, unused, harmful, unknown
	correctionResult string // the assessment's correction_result; empty is saved as unknown for a correction
}

// breakdownReport saves one delivery per row, assesses the ones that have a result in their own request, and returns the report.
func breakdownReport(t *testing.T, rows []breakdownRow) MemoryReport {
	t.Helper()
	s, d, _ := memoryStoreFixture(t)
	for i, row := range rows {
		id, rev := fmt.Sprintf("%016x", 0x500+i), fmt.Sprintf("%016x", 0x600+i)
		q := MemoryQuote{Key: "lesson:" + id + ":" + rev, ID: id, Revision: rev, Lesson: "synthetic lesson", AppliesTo: "synthetic scene", Sources: []string{"0000000000000004"}}
		if row.correction {
			q.Correction = &Correction{SourceID: "0000000000000004", Quote: "synthetic quote of the person", Action: "synthetic action to take next"}
		}
		d.ID, d.Quotes = fmt.Sprintf("%016x", 0x400+i), []MemoryQuote{q}
		if err := s.SaveMemoryDelivery(d); err != nil {
			t.Fatal(err)
		}
		if row.result == "" {
			continue
		}
		a := MemoryAssessment{SourceID: d.ID, Key: q.Key, Result: row.result, CorrectionResult: row.correctionResult, Decision: "synthetic decision", Evidence: "synthetic evidence", InRequest: true}
		if err := s.SaveMemoryAssessment(d.Scope, a); err != nil {
			t.Fatalf("row %d %+v: %v", i, row, err)
		}
	}
	r, err := s.MemoryReport(d.Scope)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Of the corrections whose behaviour the agent did not record (Unknown), the agent's own result is kept beside the count, so the
// number is not read as "the correction did not work". The classification (followed, repeated, ...) is the same as before.
func TestMemoryReportCorrectionUnknownKeepsTheAgentsResult(t *testing.T) {
	r := breakdownReport(t, []breakdownRow{
		{correction: true, result: "helpful"},                               // no behaviour recorded: Unknown, the agent said helpful
		{correction: true, result: "unused"},                                // Unknown, the agent said unused
		{correction: true, result: "helpful", correctionResult: "followed"}, // Followed
		{correction: true}, // not assessed: Pending
	})
	want := CorrectionStats{Delivered: 4, Followed: 1, Unknown: 2, UnknownHelpful: 1, UnknownUnused: 1, Pending: 1}
	if r.Corrections != want {
		t.Fatalf("corrections counted as %+v, want %+v", r.Corrections, want)
	}
}

// Unknown counts any correction without a recorded behaviour, but only helpful and unused are kept as the agent's result: a result
// of unknown or harmful, and a correction that has its own classification (repeated, not applicable), is in neither of the two.
func TestMemoryReportCorrectionUnknownBreakdownOmitsOtherResults(t *testing.T) {
	r := breakdownReport(t, []breakdownRow{
		{correction: true, result: "unknown"},
		{correction: true, result: "harmful"},
		{correction: true, result: "helpful", correctionResult: "repeated"},
		{correction: true, result: "unused", correctionResult: "not_applicable"},
		{correction: true, result: "helpful", correctionResult: "unknown"}, // the same as an empty one
	})
	want := CorrectionStats{Delivered: 5, Repeated: 1, NotApplicable: 1, Unknown: 3, UnknownHelpful: 1}
	if r.Corrections != want {
		t.Fatalf("corrections counted as %+v, want %+v", r.Corrections, want)
	}
	if c := r.Corrections; c.UnknownHelpful+c.UnknownUnused > c.Unknown {
		t.Fatalf("the two results are a part of Unknown: %+v", c)
	}
}

// A lesson that is not a correction is in none of the correction counts, whatever it was assessed as (as before).
func TestMemoryReportCorrectionBreakdownSkipsPlainLessons(t *testing.T) {
	r := breakdownReport(t, []breakdownRow{
		{result: "helpful"},
		{result: "unused"},
		{result: "unknown", correctionResult: "followed"},
		{result: "harmful"},
		{},
	})
	if r.Corrections != (CorrectionStats{}) {
		t.Fatalf("a lesson that is not a correction is not counted as one: %+v", r.Corrections)
	}
	if r.Stats.Delivered != 5 {
		t.Fatalf("the lessons themselves are still counted: %+v", r.Stats)
	}
}

// The two new keys are in the JSON of the counts (reflect's memory_effect and the page share it) only when they count something: the
// JSON of a count with none is the one it was before them, so a prepared reply grows only when there is something to say. The others
// keep their names.
func TestCorrectionStatsJSONKeys(t *testing.T) {
	keysOf := func(c CorrectionStats) ([]string, map[string]int) {
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]int
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		keys := []string{}
		for k := range got {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return keys, got
	}
	keys, _ := keysOf(CorrectionStats{Unknown: 3})
	if want := []string{"delivered", "followed", "not_applicable", "pending", "repeated", "unknown"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("a count without a breakdown has keys %v, want %v", keys, want)
	}
	keys, got := keysOf(CorrectionStats{Unknown: 3, UnknownHelpful: 2, UnknownUnused: 1})
	if want := []string{"delivered", "followed", "not_applicable", "pending", "repeated", "unknown", "unknown_helpful", "unknown_unused"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("a count with a breakdown has keys %v, want %v", keys, want)
	}
	if got["unknown_helpful"] != 2 || got["unknown_unused"] != 1 {
		t.Fatalf("the breakdown is %v, want helpful 2 and unused 1", got)
	}
}
