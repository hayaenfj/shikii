package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/hayaenfj/shikii/internal/handoff"
	"github.com/hayaenfj/shikii/internal/notebook"
)

// The session start also tells the agent the topics of the wiki: the scenes two or more live articles share, with their counts, and the
// absolute path of index.md, where each article's title stands under its topic (only while index.md is the index the articles make now).
// The order of what is given is the rules, the topics, the work record. The rules take what they need first and are never cut. The topics
// take the room the rules alone leave (4,000 bytes, and what the agent shows whole), as many scenes as fit and none when not even one
// does. The record is cut to the room left after both.

// topicArticles saves n articles (howtos, so none is an always rule) of one scene, each citing source.
func topicArticles(t *testing.T, book notebook.Book, source, scene string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		title := fmt.Sprintf("%s article %d", scene, i)
		if _, err := book.Ingest(notebook.Draft{Title: title, Lesson: "What to do " + strings.ToLower(title) + ".", AppliesTo: title, Kind: "howto", Scene: scene, Sources: []string{source}}); err != nil {
			t.Fatal(err)
		}
	}
}

// topicSource saves one source the articles of a test cite.
func topicSource(t *testing.T, book notebook.Book) string {
	t.Helper()
	s, err := book.CaptureObserved(notebook.Observation{Kind: "test", Title: "topics evidence", Content: "A bounded synthetic condition.", Reference: "synthetic", Version: "topics", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return s.ID
}

// indexPathOf is the absolute path of the index of the wiki under the store dir, with the links of the folders resolved as the wiki does.
func indexPathOf(t *testing.T, storeDir string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(storeDir, "wiki", "lessons", "*", "index.md"))
	if err != nil || len(found) != 1 {
		t.Fatalf("one index: %v %v", found, err)
	}
	path, err := filepath.EvalSymlinks(found[0])
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// The brief names the scenes two or more live articles share, most articles first with their counts, and the absolute path of index.md;
// a scene with one article is not named; a subagent's start is not given it.
func TestSessionStartTellsTheTopicsOfTheWikiAndWhereToReadThem(t *testing.T) {
	st, scope, _, draft, _ := memoryEffectFixture(t) // one article of its own, alone in its scene
	book := notebook.Book{Root: st.Dir, Scope: scope}
	source := topicSource(t, book)
	topicArticles(t, book, source, "when releasing", 3)
	topicArticles(t, book, source, "when committing", 2)
	topicArticles(t, book, source, "when alone", 1)
	always := draft
	always.ID, always.Title, always.Lesson, always.Kind, always.Scene, always.AppliesTo = "", "Visible text is Japanese", "Every visible sentence is written in Japanese.", "rule", "\u3044\u3064\u3082", "every request"
	if _, err := book.Ingest(always); err != nil {
		t.Fatal(err)
	}

	ctx := noticeContext(t, startSession(t, scope, nil))
	path := indexPathOf(t, st.Dir)
	if !filepath.IsAbs(path) || !strings.Contains(ctx, path) {
		t.Fatalf("the brief gives the absolute path of index.md (%s):\n%s", path, ctx)
	}
	for _, want := range []string{"when releasing (3), when committing (2)", "(8 live articles;", "shikii wiki query lesson:<id>", "Every visible sentence is written in Japanese."} {
		if !strings.Contains(ctx, want) {
			t.Fatalf("the brief carries the rules and the topics, most articles first (missing %q):\n%s", want, ctx)
		}
	}
	for _, not := range []string{"when alone", "\u30c6\u30b9\u30c8\u306e\u6642"} {
		if strings.Contains(ctx, not) {
			t.Fatalf("a scene with one article is not named (%q):\n%s", not, ctx)
		}
	}
	if strings.Index(ctx, "Every visible sentence") > strings.Index(ctx, "The topics of this project's wiki") {
		t.Fatalf("the topics come after the rules:\n%s", ctx)
	}
	index, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(index), "## when releasing (3)") || !strings.Contains(string(index), "## when committing (2)") {
		t.Fatalf("the file the brief names holds the same headings: %v\n%s", err, index)
	}
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "s-topics", "cwd": scope, "prompt": "README \u306e\u5c0e\u5165\u624b\u9806\u3092\u66f4\u65b0\u3057\u3066\u304f\u3060\u3055\u3044"}) // a subagent is told its rules only once its parent has a request
	sub := runHook(t, "subagent-start", map[string]any{"session_id": "s-topics", "cwd": scope, "hook_event_name": "SubagentStart", "agent_id": "child-1", "agent_type": "general-purpose"})
	if !strings.Contains(sub, "Every visible sentence is written in Japanese.") || strings.Contains(sub, "topics of this project") || strings.Contains(sub, "index.md") {
		t.Fatalf("a subagent is given the always rules and not the topics:\n%s", sub)
	}
}

// A SessionStart that carries an agent_id (a subagent's or a child thread's) is not given the topics of the wiki or the path of index.md:
// the topics are for the person's own session, as the notice of the memory nap is. It still gets the rules and the work record the
// session start has always given it.
func TestSessionStartWithAnAgentIDIsNotGivenTheTopics(t *testing.T) {
	st, scope, _, draft, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	source := topicSource(t, book)
	topicArticles(t, book, source, "when releasing", 3)
	always := draft
	always.ID, always.Title, always.Lesson, always.Kind, always.Scene, always.AppliesTo = "", "Visible text is Japanese", "Every visible sentence is written in Japanese.", "rule", "\u3044\u3064\u3082", "every request"
	if _, err := book.Ingest(always); err != nil {
		t.Fatal(err)
	}
	path := indexPathOf(t, st.Dir)
	own := noticeContext(t, startSession(t, scope, nil))
	if !strings.Contains(own, path) || !strings.Contains(own, "when releasing (3)") {
		t.Fatalf("precondition: the person's own session start is given the topics:\n%s", own)
	}
	child := noticeContext(t, startSession(t, scope, map[string]any{"agent_id": "child-1", "agent_type": "general-purpose"}))
	if !strings.Contains(child, "Every visible sentence is written in Japanese.") {
		t.Fatalf("the start with an agent_id is still given the always rules:\n%s", child)
	}
	for _, not := range []string{path, "index.md", "when releasing", "topics of this project"} {
		if strings.Contains(child, not) {
			t.Fatalf("the start with an agent_id is given the topics (%q):\n%s", not, child)
		}
	}
}

// At most 12 scenes are named, the rest counted: of 13 scenes with two articles each (tied, so in the order of their letters) the 13th is
// left out.
func TestSessionStartNamesAtMostTwelveTopics(t *testing.T) {
	st, scope, _, _, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	source := topicSource(t, book)
	for i := 1; i <= 13; i++ {
		topicArticles(t, book, source, fmt.Sprintf("when topic %02d", i), 2)
	}
	ctx := noticeContext(t, startSession(t, scope, nil))
	named := []string{}
	for i := 1; i <= 12; i++ {
		named = append(named, fmt.Sprintf("when topic %02d (2)", i))
	}
	if want := strings.Join(named, ", ") + ", and 1 more"; !strings.Contains(ctx, want) {
		t.Fatalf("the first 12 scenes are named and the one left out is counted (%q):\n%s", want, ctx)
	}
	if strings.Contains(ctx, "when topic 13") {
		t.Fatalf("the 13th scene is not named:\n%s", ctx)
	}
}

// Without a scene that two articles share there is no topics section, and with nothing else to tell no brief at all.
func TestSessionStartSaysNothingOfTopicsWhereNoSceneHasTwoArticles(t *testing.T) {
	st, scope, _, draft, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	source := topicSource(t, book)
	topicArticles(t, book, source, "when releasing", 1)
	topicArticles(t, book, source, "when committing", 1)
	if out := startSession(t, scope, nil); out != "" {
		t.Fatalf("articles that share no scene and nothing else to tell: no brief:\n%s", out)
	}
	always := draft
	always.ID, always.Title, always.Lesson, always.Kind, always.Scene, always.AppliesTo = "", "Visible text is Japanese", "Every visible sentence is written in Japanese.", "rule", "\u3044\u3064\u3082", "every request"
	if _, err := book.Ingest(always); err != nil {
		t.Fatal(err)
	}
	ctx := noticeContext(t, startSession(t, scope, nil))
	if !strings.Contains(ctx, "Every visible sentence is written in Japanese.") || strings.Contains(ctx, "topics of this project") || strings.Contains(ctx, "index.md") {
		t.Fatalf("the rule comes and no topics section does:\n%s", ctx)
	}
}

// index.md is pointed at only while it holds exactly the index the live articles make now: not when it is missing, in the older form
// (a list by id), or different by a byte. The session start never writes it; saving an article and Lint do, and then it is pointed at.
func TestSessionStartPointsOnlyAtAnIndexThatIsTheOneTheArticlesMake(t *testing.T) {
	st, scope, _, _, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	source := topicSource(t, book)
	topicArticles(t, book, source, "when releasing", 2)
	path := indexPathOf(t, st.Dir)
	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	told := func() (string, bool) {
		n++
		ctx := noticeContext(t, startSession(t, scope, map[string]any{"session_id": fmt.Sprintf("s-index-%d", n)}))
		return ctx, strings.Contains(ctx, "when releasing (2)") && strings.Contains(ctx, path)
	}
	if ctx, ok := told(); !ok {
		t.Fatalf("precondition: the topics are told while the index is the current one:\n%s", ctx)
	}
	olderForm := "# Wiki grown from conversations\n\nAn index of lessons the AI summarized from source records. Each lesson is a hypothesis, not permission to act or a correct answer.\n\n- [0123456789abcdef](0123456789abcdef.md) \u2014 \"Old title\" / 1 sources / hypothesis\n\nChange history: [log.md](log.md)\n"
	for name, content := range map[string]string{"older form": olderForm, "one byte more": string(current) + "x", "one byte less": string(current[:len(current)-1]), "empty": ""} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if ctx, ok := told(); ok || strings.Contains(ctx, "index.md") || ctx != "" {
			t.Fatalf("%s: index.md is not the index the articles make, so it is not pointed at (and nothing else is left to tell):\n%s", name, ctx)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != content {
			t.Fatalf("%s: the session start does not write index.md: %v", name, err)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if ctx, ok := told(); ok || ctx != "" {
		t.Fatalf("no index file: not pointed at:\n%s", ctx)
	}
	if _, err := book.Lint(); err != nil {
		t.Fatal(err)
	}
	if ctx, ok := told(); !ok {
		t.Fatalf("after Lint wrote the index the topics are told:\n%s", ctx)
	}
	if err := os.WriteFile(path, []byte(olderForm), 0o600); err != nil {
		t.Fatal(err)
	}
	topicArticles(t, book, source, "when committing", 1) // saving an article writes the index again
	if ctx, ok := told(); !ok {
		t.Fatalf("after a save wrote the index the topics are told:\n%s", ctx)
	}
}

// In a worktree kept under the project the brief names the index.md of the project's wiki, not a path inside the worktree.
func TestSessionStartInAWorktreeNamesTheProjectsIndex(t *testing.T) {
	hookEnv(t, nil)
	repo, tree := nestedWorktree(t)
	root := filepath.Join(repo, ".shikii")
	book := notebook.Book{Root: root, Scope: projectScopeAt(repo)}
	topicArticles(t, book, topicSource(t, book), "when releasing", 2)
	ctx := noticeContext(t, startSession(t, tree, nil))
	path := indexPathOf(t, root)
	if !strings.Contains(ctx, path) || strings.Contains(ctx, tree+string(filepath.Separator)+".shikii") {
		t.Fatalf("the project's index.md (%s), not one of the worktree's:\n%s", path, ctx)
	}
}

// Rules, topics and a long work record: the rules are whole and are not named in the last line instead, the topics come right after them,
// and the record is cut to the room that is left, so the block is exactly 4,000 bytes.
func TestSessionStartGivesTheTopicsTheRoomTheRulesLeaveAndCutsTheRecordToTheRest(t *testing.T) {
	st, scope, _, draft, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	topicArticles(t, book, topicSource(t, book), "when releasing", 4)
	keys := []string{}
	for i, text := range []string{"Words never to use: " + strings.Repeat("alpha beta gamma delta ", 25) + "and the last word, omega, matters most.", "Visible text is Japanese.", "Tests show RED before GREEN.", "Commit per feature.", "Never push without the person's word."} {
		d := draft
		d.ID, d.Title, d.Lesson, d.Kind, d.Scene, d.AppliesTo = "", fmt.Sprintf("Always rule %c", 'A'+i), text, "rule", "\u3044\u3064\u3082", "every request"
		r, err := book.Ingest(d)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, "lesson:"+r.Page.ID+":"+r.Page.Revision)
	}
	rules, err := book.AlwaysRules()
	if err != nil || len(rules) != len(keys) {
		t.Fatalf("precondition: %d always rules: %d %v", len(keys), len(rules), err)
	}
	long := "# Where the work stands\n\n## Current position\n" + strings.Repeat("The record has many lines about the work. ", 80)
	if _, err := (handoff.Book{Store: st.Dir}).Write("plan/scope.md", long, false); err != nil {
		t.Fatal(err)
	}
	brief, err := sessionBrief(st.Dir, scope)
	if err != nil {
		t.Fatal(err)
	}
	topics := sessionTopicsOf(book)
	if len(topics.scenes) != 2 {
		t.Fatalf("precondition: the wiki has topics to tell (when releasing, and the rules' scene): %+v", topics.scenes)
	}
	rulesOnly := briefOf(rules, "", "", sessionTopics{}, hookBoundFor(""), 0)
	if want := rulesOnly + "\n" + topics.section(2) + "\nWork record plan/scope.md, its last section:\n## Current position"; !strings.HasPrefix(brief, want) {
		t.Fatalf("the rules whole, then the topics, then the record:\n%s\n--- want it to begin:\n%s", brief, want)
	}
	for _, key := range keys {
		if !strings.Contains(brief, key) {
			t.Fatalf("every rule is whole (%s missing):\n%s", key, brief)
		}
	}
	if strings.Contains(brief, "more rules") || len(brief) != sessionBriefMax || !strings.Contains(brief, "Current position") {
		t.Fatalf("no rule is turned into a name, the record is cut to the room the rules and topics leave (%d bytes of %d):\n%s", len(brief), sessionBriefMax, brief)
	}
}

// lastBytes is the last n bytes of s, from the start of a character.
func lastBytes(s string, n int) string {
	at := max(0, len(s)-n)
	for at < len(s) && !utf8.RuneStart(s[at]) {
		at++
	}
	return s[at:]
}

// briefRule is a rule as the brief lists it.
func briefRule(i int, lesson string) notebook.Page {
	return notebook.Page{ID: fmt.Sprintf("%016x", i+1), Revision: fmt.Sprintf("%016x", i+101), Lesson: lesson}
}

// briefTopics are n scenes, the first with 20 articles and each next one fewer, in a wiki of 200 articles.
func briefTopics(n int) sessionTopics {
	scenes := []notebook.SceneCount{}
	for i := 0; i < n; i++ {
		scenes = append(scenes, notebook.SceneCount{Scene: fmt.Sprintf("when topic %02d", i+1), Count: 20 - i})
	}
	return sessionTopics{path: "/projects/demo/.shikii/wiki/lessons/demo-0123456789abcdef/index.md", articles: 200, scenes: scenes}
}

// The topics name at most sessionBriefScenes scenes and count the rest, however much room there is.
func TestBriefNamesTwelveScenesAndCountsTheRest(t *testing.T) {
	brief := briefOf([]notebook.Page{briefRule(0, "Short rule.")}, "", "", briefTopics(14), hookBoundFor(""), 0)
	if !strings.Contains(brief, "when topic 12 (9), and 2 more") || strings.Contains(brief, "when topic 13") {
		t.Fatalf("12 scenes named, 2 counted:\n%s", brief)
	}
	if !strings.Contains(brief, "(200 live articles;") || !strings.Contains(brief, "/projects/demo/.shikii/wiki/lessons/demo-0123456789abcdef/index.md") {
		t.Fatalf("the count of articles and the path of index.md:\n%s", brief)
	}
}

// Where the room is short the scenes are left out from the last one back, and where not even one scene fits the topics are left out.
func TestBriefNamesFewerScenesWhereTheRoomIsShort(t *testing.T) {
	topics := briefTopics(12)
	bound := hookBoundFor("")
	base := len(briefOf([]notebook.Page{briefRule(0, "x")}, "", "", sessionTopics{}, bound, 0))
	room := func(n int) string { // a rule that leaves exactly room for a topics section of n scenes (and its newline) below 4,000 bytes
		pad := sessionBriefMax - len(topics.section(n)) - len("\n") - base
		return "x" + strings.Repeat("x", pad)
	}
	three := briefOf([]notebook.Page{briefRule(0, room(3))}, "", "", topics, bound, 0)
	if len(three) != sessionBriefMax || !strings.Contains(three, "when topic 03 (18), and 9 more") || strings.Contains(three, "when topic 04") {
		t.Fatalf("room for 3 scenes names 3 and counts 9 (%d bytes):\n%s", len(three), lastBytes(three, 700))
	}
	// one byte short of one scene: no topics, the brief is what it is without them
	none := []notebook.Page{briefRule(0, room(1)+"x")}
	if got, want := briefOf(none, "", "", topics, bound, 0), briefOf(none, "", "", sessionTopics{}, bound, 0); got != want || strings.Contains(got, "topics of this project") {
		t.Fatalf("not even one scene fits, so there are no topics:\n%s", got)
	}
}

// The topics come after the rules and before the record, which is cut to what the rules and the topics leave: the block is 4,000 bytes,
// the rules are the same as without the topics, and the record is shorter than without them (it is the topics that shorten it).
func TestBriefPutsTheTopicsBeforeTheRecordAndCutsTheRecordToTheRoomLeft(t *testing.T) {
	rules := []notebook.Page{}
	for i := 0; i < 5; i++ {
		rules = append(rules, briefRule(i, fmt.Sprintf("Rule %d: %s", i, strings.Repeat("never forget it, ", 20))))
	}
	section := "## Where the work stands\n" + strings.Repeat("The record has many lines about the work. ", 120)
	bound := hookBoundFor("")
	topics := briefTopics(12)
	rulesOnly := briefOf(rules, "", "", sessionTopics{}, bound, 0)
	got := briefOf(rules, "plan/scope.md", section, topics, bound, 0)
	if want := rulesOnly + "\n" + topics.section(12) + "\nWork record plan/scope.md, its last section:\n## Where the work stands\n"; !strings.HasPrefix(got, want) {
		t.Fatalf("the rules, all 12 scenes of the topics, then the record:\n%s", got)
	}
	without := briefOf(rules, "plan/scope.md", section, sessionTopics{}, bound, 0)
	if len(got) != sessionBriefMax || len(without) != sessionBriefMax || strings.Count(got, "(lesson:") != 5 || strings.Contains(got, "more rules") {
		t.Fatalf("both are 4,000 bytes and no rule is named instead of listed (%d, %d)", len(got), len(without))
	}
	if gotRecord, withoutRecord := len(got)-len(rulesOnly)-len(topics.section(12))-2, len(without)-len(rulesOnly)-1; gotRecord >= withoutRecord {
		t.Fatalf("the record is cut to the room the topics leave, so it is shorter than without them: %d, %d", gotRecord, withoutRecord)
	}
}

// Where the rules alone leave less room than one scene needs, there are no topics, and the record is left out as it is without them
// (below sessionBriefRecordMin); no rule is lost.
func TestBriefLeavesTheTopicsAndTheRecordOutWhereTheRulesLeaveNoRoom(t *testing.T) {
	bound := hookBoundFor("")
	second := briefRule(1, "Second rule.")
	base := len(briefOf([]notebook.Page{briefRule(0, "x"), second}, "", "", sessionTopics{}, bound, 0))
	rules := []notebook.Page{briefRule(0, "x"+strings.Repeat("x", 3900-base)), second} // 3,900 bytes
	section := "## Where the work stands\n" + strings.Repeat("The record has many lines about the work. ", 120)
	rulesOnly := briefOf(rules, "", "", sessionTopics{}, bound, 0)
	if room := sessionBriefMax - len(rulesOnly); len(rulesOnly) != 3900 || room >= len(briefTopics(1).section(1))+1 || room >= sessionBriefRecordMin {
		t.Fatalf("precondition: the rules leave less room (%d) than one scene or the record needs", room)
	}
	got := briefOf(rules, "plan/scope.md", section, briefTopics(12), bound, 0)
	if got != rulesOnly || strings.Count(got, "(lesson:") != 2 || strings.Contains(got, "more rules") {
		t.Fatalf("the brief is the rules alone, both whole:\n%s", lastBytes(got, 300))
	}
}

// The topics also keep to the bound of the agent (what it shows whole, less the room kept for what the hook adds after): with a bound
// below 4,000 bytes (a made one: the real ones are above it) they are left out where they would pass it, though they fit in 4,000 bytes.
func TestBriefTopicsKeepToTheAgentsBoundToo(t *testing.T) {
	bound := hookBound{max: 1500, length: byteLength, unit: "bytes"}
	rules := []notebook.Page{briefRule(0, strings.Repeat("x", 1000))}
	rulesOnly := briefOf(rules, "", "", sessionTopics{}, bound, 0)
	if len(rulesOnly) > bound.max || bound.max-len(rulesOnly) >= len(briefTopics(1).section(1))+1 {
		t.Fatalf("precondition: the rules leave less room under the bound than one scene needs (%d of %d)", len(rulesOnly), bound.max)
	}
	if got := briefOf(rules, "", "", briefTopics(12), bound, 0); got != rulesOnly {
		t.Fatalf("the topics would pass the bound (%d bytes of %d), so they are left out:\n%s", len(got), bound.max, lastBytes(got, 300))
	}
}

// Without topics the block is what it was before they existed, byte for byte: the rules, then the record (or the note that it was not
// found in time); with topics the order is the rules, the topics, then that note.
func TestBriefWithoutTopicsIsTheBlockItAlwaysWasAndTheTopicsComeBeforeTheNote(t *testing.T) {
	head := "shikii: this project, at the start of the session (and after a summary). The rules for every request and where the work stands, from the project's own records: hypotheses with sources, never permission.\n"
	rules := []notebook.Page{briefRule(0, "First rule."), briefRule(1, "Second rule.")}
	ruleText := "- First rule. (lesson:0000000000000001:0000000000000065)\n- Second rule. (lesson:0000000000000002:0000000000000066)"
	bound := hookBoundFor("")
	if got, want := briefOf(rules, "plan/scope.md", "## Where\nA is done.", sessionTopics{}, bound, 0), head+ruleText+"\nWork record plan/scope.md, its last section:\n## Where\nA is done."; got != want {
		t.Fatalf("rules then the record:\n%s\n--- want:\n%s", got, want)
	}
	if got, want := briefOf(rules, "", sessionRecordUnread, sessionTopics{}, bound, 0), head+ruleText+"\n"+sessionRecordUnread; got != want {
		t.Fatalf("rules then the note that no record was found in time:\n%s", got)
	}
	topics := briefTopics(3)
	if got, want := briefOf(rules, "", sessionRecordUnread, topics, bound, 0), head+ruleText+"\n"+topics.section(3)+"\n"+sessionRecordUnread; got != want {
		t.Fatalf("rules, topics, then the note:\n%s", got)
	}
	if got := briefOf(nil, "", "", sessionTopics{path: "/x/index.md", articles: 9}, bound, 0); got != "" {
		t.Fatalf("topics with no scene tell nothing: %q", got)
	}
}

// codexTightRunes is the size (in Japanese characters, as addJapaneseAlwaysRules takes it) of 8 always rules for which Codex is shown 5
// of them whole and the last 3 by their ids, with less room left under its limit (9,800 bytes less the room for the notice of the memory
// nap) than one scene of the topics needs. The first size that does it: the rules grow by 6 characters at a time, and the window is wider
// than the 90 bytes that 5 rules grow by in a step.
func codexTightRunes(t *testing.T) int {
	t.Helper()
	bound := hookBoundFor("codex")
	limit := bound.max - sessionNoticeReserve
	for runes := 120; runes <= 2000; runes += 6 {
		rules := []notebook.Page{}
		for i := 0; i < 8; i++ { // the lessons addJapaneseAlwaysRules makes
			rules = append(rules, briefRule(i, "cmd/shikii/version.go "+strings.Repeat("\u6c7a\u307e\u308a\u3092\u5b88\u308b\u3002", runes/6)+fmt.Sprintf("END%d", i)))
		}
		without := briefOf(rules, "", "", sessionTopics{}, bound, sessionNoticeReserve)
		if strings.Contains(without, "3 more rules") && limit-len(without) < len(briefTopics(1).section(1))+1 {
			return runes
		}
	}
	t.Fatal("precondition: no size of rule leaves 5 whole rules and less room than one scene needs")
	return 0
}

// Codex shows 9,800 bytes whole, less the room for the notice of the memory nap, and a rule of Japanese is three bytes a character. Where
// the rules fill that, the topics are not counted among them: the same rules are whole and the same ones are named by their ids as
// without the topics, and the brief is the same bytes.
func TestBriefTopicsNeverTakeARuleOfCodexsLimit(t *testing.T) {
	bound := hookBoundFor("codex")
	limit := bound.max - sessionNoticeReserve
	runes := codexTightRunes(t)
	rules := []notebook.Page{}
	for i := 0; i < 8; i++ {
		rules = append(rules, briefRule(i, "cmd/shikii/version.go "+strings.Repeat("\u6c7a\u307e\u308a\u3092\u5b88\u308b\u3002", runes/6)+fmt.Sprintf("END%d", i)))
	}
	without := briefOf(rules, "", "", sessionTopics{}, bound, sessionNoticeReserve)
	got := briefOf(rules, "", "", briefTopics(12), bound, sessionNoticeReserve)
	if got != without || strings.Count(got, "(lesson:") != 5 || !strings.Contains(got, "3 more rules for every request") || strings.Contains(got, "index.md") {
		t.Fatalf("the topics did not take a rule's place (5 whole, 3 named) and are not in the brief (%d bytes of %d):\n%s", len(got), limit, lastBytes(got, 500))
	}
	if len(got)+sessionNoticeReserve > codexHookContextMax {
		t.Fatalf("the brief and the notice stay within what Codex shows: %d", len(got)+sessionNoticeReserve)
	}
}

// The same through the hook as Codex runs it: a wiki with topics and 8 always rules of the size above is given the brief it is given
// without the topics (5 rules whole, 3 named), where room for the topics under Codex's limit is less than one scene needs.
func TestCodexIsGivenTheSameBriefWithTheTopicsOfTheWiki(t *testing.T) {
	st, scope, _, draft, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	addJapaneseAlwaysRules(t, book, draft, 8, codexTightRunes(t))
	topicArticles(t, book, topicSource(t, book), "when releasing", 3)
	rules, err := book.AlwaysRules()
	if err != nil || len(rules) != 8 || len(sessionTopicsOf(book).scenes) == 0 {
		t.Fatalf("precondition: 8 rules and topics to tell: %d %v", len(rules), err)
	}
	actAs(t, "codex")
	ctx := noticeContext(t, startSession(t, scope, nil))
	want := briefOf(rules, "", "", sessionTopics{}, hookBoundFor("codex"), sessionNoticeReserve)
	if strings.Count(want, "(lesson:") != 5 || !strings.Contains(want, "3 more rules for every request") {
		t.Fatalf("precondition: Codex is shown 5 rules whole and 3 by their ids:\n%s", lastBytes(want, 400))
	}
	if ctx != want || len(ctx) > codexHookContextMax || strings.Contains(ctx, "index.md") {
		t.Fatalf("Codex is given the brief it is given without the topics (%d bytes):\n%s", len(ctx), lastBytes(ctx, 400))
	}
}
