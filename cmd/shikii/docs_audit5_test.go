package main

import (
	"strings"
	"testing"
)

// The fifth audit of 0.41.0: the documents name the withdraw command (what it takes is in the sixth audit's test), what a subagent the agent
// continued is counted by, that OpenCode tells every turn of a subagent, and when the state of a session is gone. The sentences are found
// by the words they must hold, in English and in Japanese.
func TestTheDocsSayWhatTheFifthAuditChanged(t *testing.T) {
	for _, c := range []struct {
		file, version string // version: only the section of that version of a changelog
		has           []string
	}{
		{"docs/guide.md", "", []string{
			"`shikii wiki withdraw`",
			"an event of the session that carries a subagent's id",
			"every turn of a subagent's session",
			"not the time that hook finished",
			"7 days after its last event",
		}},
		{"CHANGELOG.md", "0.41.0", []string{
			"from its first event that shikii sees",
			"every turn of a subagent's session",
			"7 days after the session's last event",
		}},
		{"docs/guide.ja.md", "", []string{
			"`shikii wiki withdraw`",
			"\u30b5\u30d6\u30a8\u30fc\u30b8\u30a7\u30f3\u30c8\u306eid\u3092\u6301\u3064\u30bb\u30c3\u30b7\u30e7\u30f3\u306e\u51fa\u6765\u4e8b",
			"\u30bf\u30fc\u30f3\u3054\u3068\u306b\u59cb\u307e\u308a\u3068\u7d42\u308f\u308a\u3092\u4f1d\u3048\u307e\u3059",
			"7\u65e5\u305f\u3063\u305f\u72b6\u614b\u306f\u3001shikii\u304c\u6d88\u3057\u307e\u3059",
			"\u59cb\u307e\u3063\u305f\u6642\u523b\u3092\u4f7f\u3044\u307e\u3059\u3002\u305d\u306e\u305f\u3081\u3001\u305d\u306e\u540c\u3058hook\u304c\u59cb\u3081\u305f\u30b5\u30d6\u30a8\u30fc\u30b8\u30a7\u30f3\u30c8\u3082\u6570\u3048\u307e\u3059",
		}},
		{"CHANGELOG_ja.md", "0.41.0", []string{
			"\u3092shikii\u304c\u898b\u305f\u6642\u304b\u3089\u3001\u305d\u306e\u7d42\u308f\u308a\u307e\u3067",
			"\u30bf\u30fc\u30f3\u3054\u3068\u306b\u3001\u30d7\u30e9\u30b0\u30a4\u30f3\u304c\u59cb\u307e\u308a\u3068\u7d42\u308f\u308a\u3092\u4f1d\u3048\u307e\u3059",
			"7\u65e5\u305f\u3063\u3066shikii\u304c\u72b6\u614b\u3092\u6d88\u3057\u305f",
		}},
	} {
		text := readDocT(t, c.file)
		if c.version != "" {
			text = changelogSectionT(t, text, c.version)
		}
		for _, want := range c.has {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q", c.file, want)
			}
		}
	}
}
