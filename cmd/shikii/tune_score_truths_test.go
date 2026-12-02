package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hayaenfj/shikii/internal/store"
)

// The truth of a score spec is the level's number ("0".."n-1"): spec.TruthKeys, HasTruthKey, store.LabelFor, import and calibrate all say so.
// truthKnown compared it with the level's text instead, so tune (and the wiki's variant evidence) skipped every truth a score spec has
// ("their answer no longer exists in the spec") and stopped at "0 truths < eval.min_n", while calibrate used the same file.
func TestTruthBankKeepsTheLevelNumbersOfAScoreSpec(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "sev.yaml")
	src := `id: sev
version: 1
type: score
question: How severe is it?
levels:
  - Low impact
  - Medium impact
  - High impact
state:
  template: "{{ msg }}"
  required: [msg]
policy:
  send_to: [local]
  pii: false
thresholds:
  act: 0.75
  ask: 0.60
eval:
  min_n: 2
`
	if err := os.WriteFile(specPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	labeledPath := filepath.Join(dir, "truths.json")
	rows := `[
 {"inputs":{"msg":"a"},"truth":"0"},
 {"inputs":{"msg":"b"},"truth":"2"},
 {"inputs":{"msg":"c"},"truth":"!1"},
 {"inputs":{"msg":"d"},"truth":"3"},
 {"inputs":{"msg":"e"},"truth":"Medium impact"}
]`
	if err := os.WriteFile(labeledPath, []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	sp := mustLoad(t, specPath)
	bank, skipped, err := truthBank(sp, store.Store{Dir: filepath.Join(dir, ".shikii")}, labeledPath)
	if err != nil {
		t.Fatal(err)
	}
	// 0, 2 and the partial label !1 are the spec's; level 3 does not exist (3 levels) and the level's text is not a truth key
	if len(bank) != 3 || skipped != 2 {
		t.Fatalf("a score spec keeps its level numbers and skips what is not one: kept %d, skipped %d (%+v)", len(bank), skipped, bank)
	}
	got := map[string]bool{}
	for _, r := range bank {
		got[r.truth] = true
	}
	if !got["0"] || !got["2"] || !got["!1"] {
		t.Fatalf("kept truths: %v", got)
	}
}
