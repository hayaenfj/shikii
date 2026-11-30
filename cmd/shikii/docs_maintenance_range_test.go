package main

import (
	"os"
	"strings"
	"testing"
)

// The pages that explain the memory nap and the memory upgrade say what is in the range of the nap now: the articles the usual maintenance
// waits for are counted in memory_upgrade.maintenance_pending, handed out after the structural ones, and the two-at-a-time maintenance of the
// ordinary work is as it was; and a fix made with wiki patch or wiki classify is recorded with the maintenance_ref of its reply.
func TestTheDocsSayWhatTheNapCountsAndHandsOutOfTheUsualMaintenance(t *testing.T) {
	for _, c := range []struct {
		path  string
		wants []string
	}{
		{"../../docs/guide.md", []string{
			"`memory_upgrade.structure_pending` and `memory_upgrade.maintenance_pending` count the articles that still wait",
			"the second for the usual maintenance (never reviewed, changed since their review, new delivery evidence, or reviewed 30 days ago or more); an article is counted in one of the two only",
			"hands them out ten at a time, the structural ones first, in the same form and recorded the same way, until both are gone",
			"the two-at-a-time maintenance that `shikii wiki query` without words lists is unchanged",
			"the reply of `wiki patch` and `wiki classify` carries `maintenance_ref`",
		}},
		{"../../skills/shikii/references/recording.md", []string{
			"`memory_upgrade.structure_pending` or `memory_upgrade.maintenance_pending` above 0",
			"first the pages that wait for a structural reason and then the pages the usual maintenance",
			"keep\n   preparing and reviewing them until both fields are gone",
			"recorded with the `maintenance_ref` in the reply of that call",
		}},
		{"../../skills/shikii/references/wiki.md", []string{
			"carries `maintenance_ref` when the saved article has a review to record",
			"names the revision before your fix and is refused after it",
		}},
		{"../../docs/guide.ja.md", []string{
			"`memory_upgrade.maintenance_pending`",
			"1 \u3064\u306e\u8a18\u4e8b\u306f\u3069\u3061\u3089\u304b\u4e00\u65b9\u306b\u3060\u3051\u6570\u3048\u307e\u3059",
			"10 \u4ef6\u305a\u3064\u540c\u3058\u5f62\u3067\u6e21\u3057",
			"\u8a9e\u306a\u3057\u306e `shikii wiki query` \u304c\u51fa\u3059\u3075\u3060\u3093\u306e\u624b\u5165\u308c(\u5c11\u6570\u305a\u3064)\u306f\u3001\u4eca\u307e\u3067\u3069\u304a\u308a\u3067\u3059",
			"`wiki patch`\u3068`wiki classify`\u306e\u8fd4\u4e8b\u306e`maintenance_ref`\u304c\u3001\u4fdd\u5b58\u3057\u305f\u8a18\u4e8b\u306e\u898b\u76f4\u3057\u3092\u8a18\u9332\u3059\u308b ref \u3067\u3059",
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
