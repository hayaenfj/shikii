package main

import (
	"os"
	"strings"
	"testing"
)

// The pages that explain the memory nap and the memory upgrade say what is in the range of the nap now: the articles the ordinary review
// waits for are counted in memory_upgrade.maintenance_pending (the nap shows the count, the preparation hands them out after the structural
// ones), an article that cannot be checked is declared blocked, the two-at-a-time ordinary review is as it was, and a fix made with wiki
// patch or wiki classify is recorded with the maintenance_ref of its reply, which a receipt takes for an article it handed out.
func TestTheDocsSayWhatTheNapCountsAndHandsOutOfTheUsualMaintenance(t *testing.T) {
	for _, c := range []struct {
		path  string
		wants []string
	}{
		{"../../docs/guide.md", []string{
			"`memory_upgrade.structure_pending` and `memory_upgrade.maintenance_pending` count the articles that still wait",
			"the second for the ordinary review (never reviewed, changed since their review, new delivery evidence, or reviewed 30 days ago or more); an article is counted in one of the two only",
			"`shikii nap` shows these counts and nothing more: the agent receives the articles from the preparation (`work prepare` with `query: memory-upgrade`), which hands them out ten at a time, the structural ones first, in the same form and recorded the same way, until both are gone",
			"declared blocked in the record (`maintenance:[{ref,reason,blocked:true}]`): it leaves the counts and the batch until it changes",
			"the two-at-a-time ordinary review that `shikii wiki query` without words lists is unchanged",
			"the reply of `wiki patch` and `wiki classify` carries `maintenance_ref`",
			"`memory_upgrade.declared_blocked` counts the ones that wait declared blocked",
		}},
		{"../../skills/shikii/references/recording.md", []string{
			"`memory_upgrade.structure_pending` or `memory_upgrade.maintenance_pending` above 0",
			"first the pages that wait for a structural reason and then the pages the ordinary review",
			"the `maintenance:[{ref,reason}]` of a work record",
			"this receipt did not hand out, and once a page the article links to or its evidence",
			"also after the upgrade is complete (the page leaves the",
			"keep\n   preparing and reviewing them until both fields are gone",
			"recorded with the `maintenance_ref` in the reply of that call",
			"`memory_upgrade.declared_blocked` counts the pages declared blocked that still wait",
			"`procedure_reviews`: read the pages again, and those refs record them",
		}},
		{"../../skills/shikii/references/wiki.md", []string{
			"carries `maintenance_ref` when the saved article has a review to record",
			"names the revision before your fix and is refused after it",
			"The record takes the ref of a patch only for an article its receipt handed out, and only while nothing but the article itself changed since",
			"and not for an article with more evidence than a work keeps (32 keys)",
		}},
		{"../../docs/guide.ja.md", []string{
			"`memory_upgrade.maintenance_pending`",
			"1\u3064\u306e\u8a18\u4e8b\u306f\u3001\u3069\u3061\u3089\u304b\u4e00\u65b9\u306b\u3060\u3051\u6570\u3048\u307e\u3059",
			"10\u4ef6\u305a\u3064\u540c\u3058\u5f62\u3067\u5c4a\u3051\u307e\u3059",
			"\u8a9e\u3092\u4ed8\u3051\u305a\u306b\u6d41\u3057\u305f`shikii wiki query`\u304c\u51fa\u3059\u3001\u3075\u3060\u3093\u306e\u898b\u76f4\u3057(2\u4ef6\u305a\u3064)\u3082\u3001\u4eca\u307e\u3067\u3069\u304a\u308a\u3067\u3059",
			"`shikii nap`\u304c\u51fa\u3059\u306e\u306f\u3001\u3053\u306e\u6570\u3060\u3051\u3067\u3059", "\u8a18\u4e8b\u305d\u306e\u3082\u306e\u3092\u30a8\u30fc\u30b8\u30a7\u30f3\u30c8\u306b\u5c4a\u3051\u308b\u306e\u306f\u3001\u6e96\u5099(`work prepare`\u306e`query: memory-upgrade`)\u3067\u3059",
			"\u5f8c\u8005\u306f\u3001\u3075\u3060\u3093\u306e\u898b\u76f4\u3057\u3092\u5f85\u3063\u3066\u3044\u308b\u8a18\u4e8b\u306e\u6570\u3067\u3059",
			"`maintenance:[{ref,reason,blocked:true}]`\u3068\u7533\u544a\u3067\u304d\u307e\u3059", "\u7533\u544a\u3059\u308b\u3068\u3001\u305d\u306e\u8a18\u4e8b\u306f\u3001\u5909\u308f\u308b\u307e\u3067\u6570\u3068\u675f\u304b\u3089\u5916\u308c\u307e\u3059",
			"`wiki patch`\u3068`wiki classify`\u306e\u8fd4\u4e8b\u306b\u3042\u308b`maintenance_ref`\u306f\u3001\u4fdd\u5b58\u3057\u305f\u8a18\u4e8b\u306e\u898b\u76f4\u3057\u3092\u8a18\u9332\u3059\u308b\u305f\u3081\u306eref\u3067\u3059",
			"\u5916\u308c\u305f\u8a18\u4e8b\u306e\u3046\u3061\u3001\u5f85\u3063\u3066\u3044\u308b\u3082\u306e\u306f`memory_upgrade.declared_blocked`\u304c\u6570\u3048\u307e\u3059",
		}},
		// only a page none of whose evidence can be read is declared blocked; a part that can be read makes it a review
		{"../../docs/guide.md", []string{"Only an article none of whose original evidence can be read (when part of it can be read, the agent records a review and names in the reason what it could not check)"}},
		{"../../docs/guide.ja.md", []string{"\u539f\u8cc7\u6599\u304c\u307e\u3063\u305f\u304f\u8aad\u3081\u306a\u3044\u8a18\u4e8b\u3060\u3051\u306f", "\u78ba\u304b\u3081\u3089\u308c\u306a\u304b\u3063\u305f\u6240\u3092\u7406\u7531\u306b\u66f8\u3044\u3066\u3001\u898b\u76f4\u3057\u3068\u3057\u3066\u8a18\u9332\u3057\u307e\u3059"}},
		{"../../skills/shikii/references/recording.md", []string{"Declare a page blocked only when none of its original evidence can be read", "When part of the evidence can be read, that is a\n   review, not blocked"}},
		{"nap.go", []string{"only an article with no readable original evidence is declared blocked"}},
		{"work_upgrade.go", []string{"Only an article with no readable evidence is sent as {ref,reason,blocked:true}", "Only blocked pages remain: none of their original evidence can be read."}},
		{"work_schema.go", []string{"none of its evidence can be read (else review it)."}},
		{"json_input.go", []string{"send blocked: true with the reason only when none of the page's original evidence can be read"}},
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
