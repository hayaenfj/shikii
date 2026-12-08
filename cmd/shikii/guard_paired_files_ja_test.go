package main

import (
	"regexp"
	"strings"
	"testing"
)

// The Japanese of a notice is written without a half-width space between Japanese and letters or digits (the pages and the documents follow
// the same rule). The reason of a paired-files check joins file names to Japanese words at run time, so the files' own tests do not see it.
// It also says which file changed and which did not: the condition of the check.
func TestPairedFilesReasonInJapaneseHasNoSpaceNextToAFileName(t *testing.T) {
	pair := guard{ID: "pair", Kind: guardKindPairedFiles, Title: "t", Pairs: [][]string{{"CHANGELOG.md", "CHANGELOG_ja.md"}}}
	nextToJapanese := regexp.MustCompile("[\\p{Hiragana}\\p{Katakana}\\p{Han}] [A-Za-z0-9]|[A-Za-z0-9] [\\p{Hiragana}\\p{Katakana}\\p{Han}]")
	for _, tc := range []struct{ changed, notChanged string }{{"CHANGELOG.md", "CHANGELOG_ja.md"}, {"CHANGELOG_ja.md", "CHANGELOG.md"}} {
		r := evalGuard(pair, guardInput{Known: true, Changed: []string{tc.changed}})
		if r.Pass || r.ReasonJA == "" {
			t.Fatalf("premise: one file of the pair alone must stop with a Japanese reason: %+v", r)
		}
		if m := nextToJapanese.FindString(r.ReasonJA); m != "" {
			t.Errorf("the Japanese reason has a half-width space next to a file name (%q): %q", m, r.ReasonJA)
		}
		if want := tc.changed + "\u306f\u5909\u308f\u308a\u307e\u3057\u305f\u304c\u3001" + tc.notChanged + "\u306f\u5909\u308f\u3063\u3066\u3044\u307e\u305b\u3093"; !strings.Contains(r.ReasonJA, want) {
			t.Errorf("the reason must say which file changed and which did not (%q): %q", want, r.ReasonJA)
		}
	}
}

// The reason of a forbidden-commands check names the command and the pattern it matched, both in Japanese corner brackets: a half-width space
// does not separate the pattern from the words around it.
func TestForbiddenCommandsReasonInJapaneseHasNoSpaceNextToThePattern(t *testing.T) {
	g := guard{ID: "no-push", Kind: guardKindForbiddenCommands, Title: "t", Patterns: []string{`git\s+push`}}
	r := evalGuard(g, guardInput{Commands: []string{"git push origin main"}, CommandsKnown: true})
	if r.Pass || r.ReasonJA == "" {
		t.Fatalf("premise: a command that matches the pattern must stop with a Japanese reason: %+v", r)
	}
	nextToJapanese := regexp.MustCompile("[\\p{Hiragana}\\p{Katakana}\\p{Han}] [A-Za-z0-9]|[A-Za-z0-9] [\\p{Hiragana}\\p{Katakana}\\p{Han}]")
	if m := nextToJapanese.FindString(r.ReasonJA); m != "" {
		t.Errorf("the Japanese reason has a half-width space next to the pattern (%q): %q", m, r.ReasonJA)
	}
	// the matched text and the pattern, each in corner brackets, then "ni ataru" (matches)
	if want := "\u300cgit push\u300d\u304c\u300cgit\\s+push\u300d\u306b\u5f53\u305f\u308b"; !strings.Contains(r.ReasonJA, want) {
		t.Errorf("the reason must say which text matched which pattern (%q): %q", want, r.ReasonJA)
	}
}
