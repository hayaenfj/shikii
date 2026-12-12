package main

import (
	"regexp"
	"strings"
	"testing"

	shikii "github.com/hayaenfj/shikii"
)

// The documents that compare shikii with a memory (docs/memory-and-learning.md and its Japanese counterpart) keep a table with one row
// for each version, and a section for it at the end. A version was shipped without its row four times in a row (0.46.4 to 0.46.7), so
// the row of the version in version.go (at the top of the repository) is a check and not a habit.

var versionNumber = regexp.MustCompile(`\d+(?:\.\d+)+`)

// hasVersionRow tells whether a line of a Markdown table names the version in its first cell: alone, or as an end of a range such as
// "0.30.0 to 0.30.4". The same number in another cell or in a sentence does not count, and neither does a longer number (0.46.70).
func hasVersionRow(doc, version string) bool {
	for _, line := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 3 {
			continue
		}
		for _, v := range versionNumber.FindAllString(cells[1], -1) {
			if v == version {
				return true
			}
		}
	}
	return false
}

func TestTheMemoryDocumentsHaveARowForTheCurrentVersion(t *testing.T) {
	for _, file := range []string{"../../docs/memory-and-learning.md", "../../docs/memory-and-learning.ja.md"} {
		if !hasVersionRow(string(mustRead(t, file)), shikii.Version) {
			t.Errorf("%s has no row of its version table for %s: add the row (and the section at the end, which this check does not read)", file, shikii.Version)
		}
	}
}

// A negative case for the check above: a table that stops one version short, a longer number, the number in another cell or in a
// sentence, and a table row that is not the first cell all fail; the version alone and the end of a range pass.
func TestTheVersionRowCheckFailsWhereItMust(t *testing.T) {
	const version = "0.46.7"
	for _, c := range []struct {
		name, doc string
		want      bool
	}{
		{"the row of the version", "| 0.46.3 | b |\n| 0.46.7 | c |", true},
		{"a table that stops one version short", "| 0.46.2 | a |\n| 0.46.3 | b |", false},
		{"a longer number", "| 0.46.70 | a |", false},
		{"the number in another cell", "| 0.46.3 | changes what 0.46.7 did |", false},
		{"the number in a sentence", "Version 0.46.7 is out.\n| 0.46.3 | b |", false},
		{"the end of a range", "| 0.46.5\u301c0.46.7 | a |", true},
		{"a line that is not a table row", "0.46.7 | a |", false},
	} {
		if got := hasVersionRow(c.doc, version); got != c.want {
			t.Errorf("%s: hasVersionRow = %v, want %v", c.name, got, c.want)
		}
	}
}
