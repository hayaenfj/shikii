package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// structuralReasonNames are the names of the reasons of a maintenance task that say how an article stands in the wiki, read out of the code
// that gives them (the constants of maintenance_structure.go, and the two labels that maintenance.go adds last).
func structuralReasonNames(t *testing.T) []string {
	t.Helper()
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	names := []string{}
	for _, m := range regexp.MustCompile(`reason\w+\s*=\s*"([a-z-]+)"`).FindAllStringSubmatch(read("../../internal/notebook/maintenance_structure.go"), -1) {
		names = append(names, m[1])
	}
	labels := read("../../internal/notebook/maintenance.go")
	for _, name := range []string{"unlinked", "summary-only"} {
		if !strings.Contains(labels, `"`+name+`"`) {
			t.Fatalf("maintenance.go no longer gives the reason %s: this test names it", name)
		}
		names = append(names, name)
	}
	if len(names) != 7 {
		t.Fatalf("the code gives seven structural reasons, the scan found %d: %v", len(names), names)
	}
	slices.Sort(names)
	return names
}

// The pages that tell an agent what to do about each structural reason name the reasons the code gives, and they say what to do with the
// three that had no instruction: a task with an empty text (summary-only), one that links to nothing (unlinked) and a scene in another
// language than the topics.
func TestTheDocsNameTheStructuralReasonsAndSayWhatToDoAboutThem(t *testing.T) {
	names := structuralReasonNames(t)
	for _, c := range []struct {
		path string
		// the sentences each page carries, by what they say; a Japanese page says them in Japanese
		wants []string
	}{
		{"../../skills/shikii/references/wiki.md", []string{
			"read the article's original sources and write the background, reasons and open points into its body",
			"record the review with no change",
			"link the article only to a live article on the same topic",
			"a scene written in another language than the topics",
		}},
		{"../../docs/guide.md", []string{
			"write the background, reasons and open points from the article's original sources into its text",
			"link an `unlinked` article only to a live article on the same topic",
			"a scene written in another language than the topics",
		}},
		{"../../docs/guide.ja.md", []string{
			"\u51fa\u5178\u306e\u539f\u8cc7\u6599\u3092\u8aad\u3093\u3067\u80cc\u666f\u30fb\u7406\u7531\u30fb\u672a\u6c7a\u306e\u70b9\u3092\u672c\u6587\u306b\u66f8\u304d",
			"\u540c\u3058\u8a71\u984c\u306e\u751f\u304d\u3066\u3044\u308b\u8a18\u4e8b\u304c\u3042\u308b\u6642\u3060\u3051\u30ea\u30f3\u30af\u3067\u7d50\u3073",
			"wiki \u306e\u30c6\u30fc\u30de\u3068\u9055\u3046\u8a00\u8a9e\u3067\u66f8\u304b\u308c\u305f scene",
		}},
	} {
		data, err := os.ReadFile(c.path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, name := range names {
			if !strings.Contains(text, "`"+name+"`") {
				t.Errorf("%s does not name the reason `%s`", c.path, name)
			}
		}
		for _, want := range c.wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks the instruction %q", c.path, want)
			}
		}
	}
}

// What a save may change without sending the linked articles back to review is what readContentIsSame sets aside (besides the revision
// and its lineage, which the save itself makes): the docs name these five fields. A test that reads the line fails when the code lists
// others, so the docs are read again.
func requireTheFieldsASaveMayChangeAreTheOnesTheDocsName(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile("../../internal/notebook/maintenance_carry.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `p.Scene, p.Kind, p.Related, p.ChangeReason, p.Sources = "", "", nil, "", nil`) {
		t.Fatal("maintenance_carry.go no longer sets aside exactly scene, kind, related, change_reason and sources: the docs name these five, so read them again")
	}
}

// The pages that tell an agent when a saved article sends its neighbours back to review, and when a task asks to move an article to
// another topic or to follow a replacement, say what the code does: the fields a save may change, the half of a topic that scene-split
// counts, and replaced_by as a live article or nothing. The sentences that said it more loosely are gone.
func TestTheDocsSayWhenASaveSendsNeighboursBackAndWhatSceneSplitAndReplacedByCount(t *testing.T) {
	requireTheFieldsASaveMayChangeAreTheOnesTheDocsName(t)
	for _, c := range []struct {
		path      string
		has, gone []string
	}{
		{"../../skills/shikii/references/wiki.md", []string{
			"at most half of the articles in its topic are of its kind",
			"has more than half of its articles of that kind",
			"remove the link when there is no `replaced_by`",
			"`replaced_by` is always a live article",
			"changes only its scene, kind, links, reason of change or sources does not send the articles linked with it, in either direction, back to review",
		}, []string{
			"one of the few",
			"mostly made of",
			"remove the link when nothing replaced it",
		}},
		{"../../docs/guide.md", []string{
			"at most half of the articles in the article's topic are of its kind",
			"has more than half of its articles of that kind",
			"point the link at `replaced_by` (the live article that took the place of the old one; it is left out when none did)",
			"so when a topic names the same situation, the scene is moved to that topic, in that topic's wording",
			"sources different does not send the articles linked with it back to review (the ones that link to it and the ones it links to, one it was just linked to included)",
		}, []string{
			"one of the few",
			"mostly made of",
			"so it is moved to the topic that names the same situation",
			"point the link at the article that replaced the old one",
		}},
		{"../../docs/guide.ja.md", []string{
			"\u305d\u306e\u8a18\u4e8b\u3068\u540c\u3058\u7a2e\u985e\u306e\u8a18\u4e8b\u304c\u3001\u81ea\u5206\u306e\u30c6\u30fc\u30de\u3067\u306f\u534a\u5206\u4ee5\u4e0b\u306a\u306e\u306b\u3001\u540c\u3058\u7269\u3092\u6307\u3059\u5225\u306e\u30c6\u30fc\u30de\u3067\u306f\u534a\u5206\u3092\u8d85\u3048\u3066\u3044\u308b",
			"`replaced_by` \u304c\u7121\u3051\u308c\u3070\u5916\u3057",
			"\u540c\u3058\u5834\u9762\u306e\u30c6\u30fc\u30de\u304c\u3042\u308c\u3070\u305d\u306e\u30c6\u30fc\u30de\u306e\u66f8\u304d\u65b9\u306b\u305d\u308d\u3048\u307e\u3059",
			"\u8a18\u4e8b\u3092 scene\u30fb\u7a2e\u985e\u30fb\u30ea\u30f3\u30af\u30fb\u5909\u66f4\u7406\u7531\u30fb\u51fa\u5178\u3060\u3051\u5909\u3048\u3066\u4fdd\u5b58\u3057\u76f4\u3057\u3066\u3082\u3001\u305d\u306e\u8a18\u4e8b\u3068\u7d50\u3070\u308c\u3066\u3044\u308b\u8a18\u4e8b(\u305d\u306e\u8a18\u4e8b\u306b\u30ea\u30f3\u30af\u3057\u3066\u3044\u308b\u8a18\u4e8b\u3068\u3001\u305d\u306e\u8a18\u4e8b\u304c\u30ea\u30f3\u30af\u3057\u3066\u3044\u308b\u8a18\u4e8b\u3002\u30ea\u30f3\u30af\u3092\u8db3\u3057\u305f\u76f8\u624b\u3082)\u306f\u898b\u76f4\u3057\u306b\u623b\u308a\u307e\u305b\u3093",
		}, []string{
			"\u305d\u306e\u8a18\u4e8b\u306b\u30ea\u30f3\u30af\u3057\u3066\u3044\u308b\u8a18\u4e8b\u306f\u898b\u76f4\u3057\u306b\u623b\u308a\u307e\u305b\u3093",
			"\u7f6e\u304d\u63db\u3048\u305f\u8a18\u4e8b\u306b\u4ed8\u3051\u66ff\u3048\u308b\u304b\u5916\u3057",
		}},
	} {
		data, err := os.ReadFile(c.path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, want := range c.has {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", c.path, want)
			}
		}
		for _, old := range c.gone {
			if strings.Contains(text, old) {
				t.Errorf("%s still says %q", c.path, old)
			}
		}
	}
}
