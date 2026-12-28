package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

func claimScores(sp *spec.Spec) ([]candidate, []candScore) {
	f, tr := make([]bool, 8), []bool{true, true, true, true, true, true, true, true}
	w := []float64{1, 1, 1, 1, 1, 1, 1, 1}
	return []candidate{{"current", sp}, {"c1", sp}}, []candScore{{name: "current", model: "m", correct: f, weights: w, acc: 0}, {name: "c1", model: "m", correct: tr, weights: w, acc: 1}}
}

// A draft a person is in the middle of rewriting is not written over by the next tune.
func TestTuneKeepsADraftAPersonIsEditing(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"front matter that cannot be read": func(s string) string {
			i := strings.Index(s, "claim: ")
			j := i + strings.Index(s[i:], "\n")
			return s[:i] + "claim: choice questions: the shorter wording is right" + s[j:]
		},
		"retest taken out": func(s string) string {
			i := strings.Index(s, "retest:")
			j := i + strings.Index(s[i:], "\n---\n")
			return s[:i] + s[j+1:]
		},
	} {
		t.Run(name, func(t *testing.T) {
			proj := t.TempDir()
			t.Chdir(proj)
			os.MkdirAll(filepath.Join(proj, ".shikii", "decisions"), 0o755)
			cands, sc := claimScores(mustLoad(t, writeSpec(t, filepath.Join(proj, ".shikii", "decisions"), "false")))
			wiki := filepath.Join(proj, ".shikii", "wiki")
			if n, _, err := updateClaims(wiki, cands[0].sp, cands, sc, "run1", 8); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			draft := filepath.Join(wiki, "patterns", "drafts", "intent-c1.md")
			b, _ := os.ReadFile(draft)
			edited := edit(string(b)) + "\nwritten by a person\n"
			os.WriteFile(draft, []byte(edited), 0o644)
			n, _, err := updateClaims(wiki, cands[0].sp, cands, sc, "run2", 8)
			after, _ := os.ReadFile(draft)
			if !strings.Contains(string(after), "written by a person") || !strings.Contains(string(after), "run: run1") {
				t.Fatalf("the person's text and the evidence of run1 are gone (drafted=%d err=%v):\n%s", n, err, after)
			}
		})
	}
}

func TestProposalsFollowedByBracketsAreRead(t *testing.T) {
	p, err := parseProposals("```json\n[{\"name\":\"short\",\"question\":\"What is asked?\"}]\n```\nThese keep every option [question, change_request] as it is.")
	if err != nil || len(p) != 1 {
		t.Fatalf("%v %v", p, err)
	}
}

// The proposer reads the newest lessons.
func TestTheProposerSeesTheNewestLesson(t *testing.T) {
	dir := t.TempDir()
	sp := mustLoad(t, writeSpec(t, dir, "false"))
	wiki := filepath.Join(dir, "wiki")
	cands, sc := claimScores(sp)
	for i := 0; i < 12; i++ {
		lesson := "older wording did not help on this data, the options were confused in the same way as before"
		if i == 11 {
			lesson = "NEWEST-LESSON"
		}
		if _, err := writeRunPage(wiki, sp, "m", cands, sc, 0, false, "kept current", lesson, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := wikiContext(wiki, sp, "m"); !strings.Contains(got, "NEWEST-LESSON") {
		t.Fatalf("the newest lesson is not passed on:\n%s", got)
	}
}

// A claim page saved with CRLF is read as a claim.
func TestAClaimPageSavedWithCRLFIsAClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.md")
	src := "---\nclaim: c\nstatus: confirmed\nretest:\n  spec: decisions/intent.yaml\n  better: plain\n  than: current\n---\n# title\n"
	os.WriteFile(path, []byte(strings.ReplaceAll(src, "\n", "\r\n")), 0o644)
	pg, _, err := readClaimPage(path)
	if err != nil || pg.Status != "confirmed" || pg.Retest == nil {
		t.Fatalf("status=%q retest=%v err=%v", pg.Status, pg.Retest, err)
	}
}

// A draft that cannot be read stops only itself: the draft of the next candidate is written, and the error names the one left as it was.
func TestTuneDraftsTheOtherCandidatesBesideADraftItCannotRead(t *testing.T) {
	proj := t.TempDir()
	t.Chdir(proj)
	if err := os.MkdirAll(filepath.Join(proj, ".shikii", "decisions"), 0o755); err != nil {
		t.Fatal(err)
	}
	cands, sc := claimScores(mustLoad(t, writeSpec(t, filepath.Join(proj, ".shikii", "decisions"), "false")))
	c2 := sc[1]
	c2.name = "c2"
	cands, sc = append(cands, candidate{"c2", cands[0].sp}), append(sc, c2)
	wiki := filepath.Join(proj, ".shikii", "wiki")
	drafts := filepath.Join(wiki, "patterns", "drafts")
	if err := os.MkdirAll(drafts, 0o755); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(drafts, "intent-c1.md")
	if err := os.WriteFile(mine, []byte("notes of my own\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, _, err := updateClaims(wiki, cands[0].sp, cands, sc, "run1", 8)
	if n != 1 || err == nil || !strings.Contains(err.Error(), "intent-c1.md") {
		t.Errorf("drafted=%d err=%v, want 1 and an error that names intent-c1.md", n, err)
	}
	if b, _ := os.ReadFile(mine); string(b) != "notes of my own\n" {
		t.Errorf("the person's file was changed: %s", b)
	}
	if !fileExists(filepath.Join(drafts, "intent-c2.md")) {
		t.Error("the draft of c2 was not written")
	}
}

// An empty array in the preamble is not the proposals (it is passed over, as any other [ is).
func TestProposalsAfterAnEmptyArrayAreRead(t *testing.T) {
	p, err := parseProposals(`Checked variants: []. [{"name":"short","question":"What is asked?"}]`)
	if err != nil || len(p) != 1 {
		t.Fatalf("%v %v", p, err)
	}
}

// A person may write a section of their own after the runs: a new run is still added to the runs, not under that section.
func TestANewRunIsAddedToTheRunsOfThePage(t *testing.T) {
	dir := t.TempDir()
	sp := mustLoad(t, writeSpec(t, dir, "false"))
	wiki := filepath.Join(dir, "wiki")
	cands, sc := claimScores(sp)
	run := func(lesson string) {
		t.Helper()
		if _, err := writeRunPage(wiki, sp, "m", cands, sc, 0, false, "kept current", lesson, nil); err != nil {
			t.Fatal(err)
		}
	}
	run("FIRST")
	page := filepath.Join(wiki, "specs", "intent.md")
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, append(b, "\n## Notes\nwritten by a person\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	run("SECOND")
	b, _ = os.ReadFile(page)
	first, second, notes := strings.Index(string(b), "FIRST"), strings.Index(string(b), "SECOND"), strings.Index(string(b), "\n## Notes\nwritten by a person\n")
	if !(0 < first && first < second && second < notes) {
		t.Errorf("the runs, then the person's section:\n%s", b)
	}
}

// A decision's page saved with Windows line endings is read and written like any other, and keeps them.
func TestADecisionPageSavedWithCRLF(t *testing.T) {
	dir := t.TempDir()
	sp := mustLoad(t, writeSpec(t, dir, "false"))
	wiki := filepath.Join(dir, "wiki")
	c, s := claimScores(sp)
	run := func(l string) {
		if _, err := writeRunPage(wiki, sp, "m", c, s, 0, false, "kept current", l, nil); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 11; i++ {
		run("older wording did not help on this data, the options were confused in the same way as before")
	}
	run("NEWEST-LESSON")
	page := filepath.Join(wiki, "specs", "intent.md")
	b, _ := os.ReadFile(page)
	os.WriteFile(page, []byte(strings.ReplaceAll(string(b), "\n", "\r\n")), 0o644)
	if got := wikiContext(wiki, sp, "m"); !strings.Contains(got, "NEWEST-LESSON") {
		t.Errorf("CRLF page: newest lesson not passed")
	}
	os.WriteFile(page, []byte(strings.ReplaceAll(string(b)+"\n## Notes\nmine\n", "\n", "\r\n")), 0o644)
	run("SECOND")
	b, _ = os.ReadFile(page)
	if strings.Index(string(b), "SECOND") > strings.Index(string(b), "## Notes") {
		t.Errorf("CRLF page: new run after the person's section: %q", string(b)[strings.Index(string(b), "## Notes"):])
	}
	if strings.Count(string(b), "\n") != strings.Count(string(b), "\r\n") {
		t.Errorf("the page's line endings were not kept: %q", b)
	}
}

// The rules a person wrote above a long list of runs are passed whole, as far as the page's own limit goes.
func TestTheRulesAboveManyRunsArePassed(t *testing.T) {
	dir := t.TempDir()
	sp := mustLoad(t, writeSpec(t, dir, "false"))
	wiki := filepath.Join(dir, "wiki")
	os.MkdirAll(filepath.Join(wiki, "specs"), 0o755)
	rules := strings.Repeat("- keep the meaning of every option as it is\n", 30) + "- LAST-RULE\n"
	os.WriteFile(filepath.Join(wiki, "specs", "intent.md"), []byte("# intent\n\n## Rules\n"+rules+"\n## Runs\n"+strings.Repeat("- [d](../runs/x) — kept current. Lesson: none of the candidates beat the current wording\n", 20)), 0o644)
	if got := wikiContext(wiki, sp, "m"); !strings.Contains(got, "LAST-RULE") {
		t.Errorf("a person's rule (%d characters of rules) is not passed", len(rules))
	}
}

// An array in the preamble that is no list of proposals, or only shows the form of one, does not hide the proposals.
func TestProposalsAfterAnotherArrayAreRead(t *testing.T) {
	for _, pre := range []string{
		`The options are [{"id":"question"},{"id":"other"}]. Proposals: `,
		`I will answer in the form [{"name":"...","question":"..."}]. `,
	} {
		p, err := parseProposals(pre + `[{"name":"short","question":"What is asked?"}]`)
		if err != nil || len(p) != 1 || p[0].Name != "short" {
			t.Errorf("%s: got %+v %v", pre, p, err)
		}
	}
}
