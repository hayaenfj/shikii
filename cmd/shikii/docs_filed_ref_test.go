package main

import (
	"os"
	"strings"
	"testing"
)

// The agent's instructions say what a memory nap on 0.46.2 had to find out by being refused: which saves make the refs of linked pages
// stale and which do not, that one record takes ten reviews whatever their refs are, that the counts are left out at 0, how to write that
// nothing remains, where to look for an article to link, that an edit of an article's text sends the linked articles back to review, and
// what the reasons mean that say only when an article was last reviewed.
func TestTheInstructionsSayWhatAReviewMeetsWhenItsNeighboursAreSaved(t *testing.T) {
	for _, c := range []struct {
		path  string
		wants []string
	}{
		{"../../skills/shikii/references/recording.md", []string{
			"Changing the title, lesson, applies_to or body of a page in the batch makes the refs of\nthe pages linked with it stale",
			"A save that changes only a\npage's scene, kind, links, reason of change or sources leaves those refs valid.",
			"takes at most 10 `maintenance` items, whatever their refs are",
			"are left out of a reply when they are 0",
			"When nothing remains, leave `remaining` out",
		}},
		{"../../skills/shikii/references/wiki.md", []string{
			"the task names no candidate, so look for one among the titles under the article's scene in `index.md`",
			"also send the live articles linked with it (in either direction) back to review",
			"`unreviewed` (no review of it was ever recorded",
			"`periodic` (30 days passed)",
			"`premise-changed` (a file it watches changed)",
			"`memory-upgrade` (the batch of the memory upgrade)",
		}},
	} {
		data, err := os.ReadFile(c.path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, want := range c.wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", c.path, want)
			}
		}
	}
}
