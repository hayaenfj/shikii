package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A run of ForgetDecisions that stops between its two rewrites must leave something a second run finds: the caller finds the
// decisions to forget through the records (RecordTraces), so the records must not go before the machine labels.
func TestForgetDecisionsStoppedBetweenRewritesLeavesNoOrphanLabels(t *testing.T) {
	s, f := forgetStore(t)
	records, labels := s.RecordsFile("q"), s.LabelsFile("q")
	writeForgetFile(t, records, `{"trace_id":"aaaaaaaaaaaaaaaa","spec_id":"q","at":"2026-01-01T00:00:00Z"}`+"\n")
	writeForgetFile(t, labels, `{"trace_id":"aaaaaaaaaaaaaaaa","spec_id":"q","source":"outcome","truth":"yes"}`+"\n")
	writeForgetFile(t, records+".lock", "")
	writeForgetFile(t, labels+".lock", "")
	want := map[string]bool{"aaaaaaaaaaaaaaaa": true}

	// the second rewrite fails (here: the labels folder cannot take the new copy; a kill between the renames does the same)
	if err := os.Chmod(filepath.Dir(labels), 0o500); err != nil {
		t.Fatal(err)
	}
	_, err := s.ForgetDecisions("q", want, f, true)
	os.Chmod(filepath.Dir(labels), 0o700)
	if err == nil {
		t.Fatal("the labels rewrite was expected to fail")
	}

	// the run is done again, the way stepDecisions finds the questions: through the records
	traces, _, err := s.RecordTraces()
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range traces["aaaaaaaaaaaaaaaa"] {
		if _, err := s.ForgetDecisions(spec, want, f, true); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(labels)
	if strings.Contains(string(data), "aaaaaaaaaaaaaaaa") {
		t.Fatalf("a machine label of a forgotten decision is left after the run was done again (records: %v): %s", traces, data)
	}
}
