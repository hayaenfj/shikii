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
