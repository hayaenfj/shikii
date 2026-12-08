package notebook

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// indexArticle saves one article through Ingest and returns it as saved.
func indexArticle(t *testing.T, b Book, source, title, kind, scene string) Page {
	t.Helper()
	d := draft(source, title)
	d.Kind, d.Scene = kind, scene
	r, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	return *r.Page
}

// readIndex is index.md as it lies on disk.
func readIndex(t *testing.T, b Book) string {
	t.Helper()
	dir, err := b.directory(false, "pages")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// indexHeadings are the "## " lines of the index, in order.
func indexHeadings(index string) []string {
	var out []string
	for _, line := range strings.Split(index, "\n") {
		if strings.HasPrefix(line, "## ") {
			out = append(out, line)
		}
	}
	return out
}

// indexLines are the article lines under the heading, in order ("" heading: none found gives nil).
func indexLines(index, heading string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(index, "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			in = line == heading
		case in && strings.HasPrefix(line, "- ["):
			out = append(out, line)
		}
	}
	return out
}

// indexLine is the line the index has for an article under a scene heading.
func indexLine(p Page) string {
	return fmt.Sprintf("- [%s](%s.md) \u2014 %s, lesson:%s", p.Title, p.ID, p.Kind, p.ID)
}

// The index is a table of contents: a heading for each scene that two or more live articles share (most articles first, not in the
// order of the scenes' letters), the articles that are alone in their scene under Other topics, the ones with no kind or scene under
// Unclassified, and in a scene the kinds in the order rule, howto, criteria, fact, history (history last), by id within a kind.
func TestTheIndexGroupsLiveArticlesByScene(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	// "when releasing" sorts before "when testing", so an order by the scenes' letters is not the order by their counts
	testing4 := []Page{
		indexArticle(t, b, src, "Old tests history", "history", "when testing"),
		indexArticle(t, b, src, "Tests rule one", "rule", "when testing"),
		indexArticle(t, b, src, "Tests rule two", "rule", "when testing"),
		indexArticle(t, b, src, "Tests criteria", "criteria", "when testing"),
	}
	releasing3 := []Page{
		indexArticle(t, b, src, "Release fact", "fact", "when releasing"),
		indexArticle(t, b, src, "Release howto", "howto", "when releasing"),
		indexArticle(t, b, src, "Release rule", "rule", "when releasing"),
	}
	aloneA := indexArticle(t, b, src, "Alone howto", "howto", "when alone")
	aloneB := indexArticle(t, b, src, "Alone rule", "rule", "when once")
	legacy := indexArticle(t, b, src, "Legacy article", "rule", "when legacy")
	if err := b.RewriteWithoutKindScene(legacy.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Lint(); err != nil { // the index of the wiki as it is now (a rewrite of a file by hand does not make one)
		t.Fatal(err)
	}
	index := readIndex(t, b)

	want := []string{"## when testing (4)", "## when releasing (3)", "## Other topics (2)", "## Unclassified (1)"}
	if got := indexHeadings(index); !slices.Equal(got, want) {
		t.Fatalf("the scenes come most articles first, then Other topics, then Unclassified:\n got %q\nwant %q\n%s", got, want, index)
	}
	// kind order inside a scene, id order inside a kind
	rules := []Page{testing4[1], testing4[2]}
	if rules[0].ID > rules[1].ID {
		rules[0], rules[1] = rules[1], rules[0]
	}
	wantTesting := []string{indexLine(rules[0]), indexLine(rules[1]), indexLine(testing4[3]), indexLine(testing4[0])}
	if got := indexLines(index, "## when testing (4)"); !slices.Equal(got, wantTesting) {
		t.Fatalf("rule, howto, criteria, fact, history; history last; ids in order within a kind:\n got %q\nwant %q", got, wantTesting)
	}
	wantReleasing := []string{indexLine(releasing3[2]), indexLine(releasing3[1]), indexLine(releasing3[0])}
	if got := indexLines(index, "## when releasing (3)"); !slices.Equal(got, wantReleasing) {
		t.Fatalf("rule, howto, fact:\n got %q\nwant %q", got, wantReleasing)
	}
	// Other topics names the scene on each line, in the order of kind then id
	wantOther := []string{
		fmt.Sprintf("- [Alone rule](%s.md) \u2014 rule, lesson:%s, scene: when once", aloneB.ID, aloneB.ID),
		fmt.Sprintf("- [Alone howto](%s.md) \u2014 howto, lesson:%s, scene: when alone", aloneA.ID, aloneA.ID),
	}
	if got := indexLines(index, "## Other topics (2)"); !slices.Equal(got, wantOther) {
		t.Fatalf("alone in their scene, each with its scene:\n got %q\nwant %q", got, wantOther)
	}
	wantLegacy := []string{fmt.Sprintf("- [Legacy article](%s.md) \u2014 lesson:%s", legacy.ID, legacy.ID)}
	if got := indexLines(index, "## Unclassified (1)"); !slices.Equal(got, wantLegacy) {
		t.Fatalf("an article with no kind or scene:\n got %q\nwant %q", got, wantLegacy)
	}
	for _, want := range []string{"# Wiki grown from conversations\n", "a hypothesis, not permission to act or a correct answer.", "Read an article in full with `shikii wiki query lesson:<id>`.\n"} {
		if !strings.Contains(index, want) {
			t.Fatalf("the top of the index lacks %q:\n%s", want, index)
		}
	}
	if !strings.HasSuffix(index, "\nChange history: [log.md](log.md)\n") {
		t.Fatalf("the link to the change history stays at the end:\n%s", index)
	}
}

// A section with no article is not written: no scene shared by two articles gives no scene heading, and no article alone or without a
// kind gives no Other topics or Unclassified.
func TestTheIndexWritesNoEmptySection(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	indexArticle(t, b, src, "First", "rule", "when a")
	indexArticle(t, b, src, "Second", "rule", "when b")
	if got := indexHeadings(readIndex(t, b)); !slices.Equal(got, []string{"## Other topics (2)"}) {
		t.Fatalf("only Other topics: %q", got)
	}
	indexArticle(t, b, src, "Third", "howto", "when a")
	if got := indexHeadings(readIndex(t, b)); !slices.Equal(got, []string{"## when a (2)", "## Other topics (1)"}) {
		t.Fatalf("a scene of two, one article left over: %q", got)
	}
	empty := Book{Root: t.TempDir(), Scope: "/work/other"}
	indexArticle(t, empty, seed(t, empty, 1), "Only", "rule", "when a")
	if got := indexHeadings(readIndex(t, empty)); len(got) != 1 {
		t.Fatalf("one article is one section: %q", got)
	}
}

// What the index lists is what Live returns: a withdrawn article, an article another one replaces and an article whose source is
// gone are not in it, however they came to be (saving writes the index, and Lint writes it again when it differs from what it should
// be, so a source lost later is dropped by the next Lint).
func TestTheIndexListsExactlyTheLiveArticles(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	keepA := indexArticle(t, b, src, "Keep A", "rule", "when listing")
	keepB := indexArticle(t, b, src, "Keep B", "howto", "when listing")
	old := indexArticle(t, b, src, "Old way", "rule", "when listing")
	d := draft(src, "New way")
	d.Scene = "when listing"
	d.Replaces = []string{old.ID}
	replacement, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	gone := indexArticle(t, b, src, "Withdrawn one", "rule", "when listing")
	if _, _, err := b.Withdraw(Withdrawal{ID: gone.ID, Revision: gone.Revision, Sources: []string{src}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	lostSource := seed(t, b, 2)
	lost := indexArticle(t, b, lostSource, "Lost its source", "rule", "when listing")
	index := readIndex(t, b)
	for _, p := range []Page{keepA, keepB, *replacement.Page, lost} {
		if !strings.Contains(index, "lesson:"+p.ID+"\n") {
			t.Fatalf("a live article (%s) is listed:\n%s", p.Title, index)
		}
	}
	for _, p := range []Page{old, gone} {
		if strings.Contains(index, p.ID) || strings.Contains(index, p.Title) {
			t.Fatalf("an article that is replaced or withdrawn (%s) is not listed:\n%s", p.Title, index)
		}
	}
	// the source of one article is lost afterwards: Lint writes the index again without it, and says it repaired the index
	sources, err := b.directory(false, "sources")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(sources, lostSource+".json")); err != nil {
		t.Fatal(err)
	}
	report, err := b.Lint()
	if err != nil || !slices.Contains(report.Repaired, "index") || !hasIssue(report.Issues, "missing-source") {
		t.Fatalf("Lint finds the lost source and repairs the index: %+v %v", report, err)
	}
	index = readIndex(t, b)
	if strings.Contains(index, lost.ID) || strings.Contains(index, lost.Title) {
		t.Fatalf("an article whose source is gone is not listed:\n%s", index)
	}
	live, err := b.Live()
	if err != nil {
		t.Fatal(err)
	}
	listed := regexp.MustCompile(`lesson:([0-9a-f]{16})`).FindAllStringSubmatch(index, -1)
	ids := []string{}
	for _, m := range listed {
		ids = append(ids, m[1])
	}
	liveIDs := []string{}
	for _, p := range live {
		liveIDs = append(liveIDs, p.ID)
	}
	slices.Sort(ids)
	slices.Sort(liveIDs)
	if !slices.Equal(ids, liveIDs) {
		t.Fatalf("the index lists the articles Live returns, no more and no fewer:\n index %v\n live  %v", ids, liveIDs)
	}
}

// The same articles give the same bytes however they were saved: eight scenes with two articles each are tied on their count, and
// they are written in the order of the scenes' letters, not in the order a map happens to give. Lint finds nothing to repair in it, and
// when the file is lost it writes the same bytes again.
func TestTheIndexIsTheSameBytesForTheSameArticles(t *testing.T) {
	type article struct{ title, kind, scene string }
	var articles []article
	for i := 0; i < 8; i++ {
		scene := fmt.Sprintf("when topic %d", 7-i) // saved from the last to the first
		articles = append(articles, article{fmt.Sprintf("Topic %d rule", i), "rule", scene}, article{fmt.Sprintf("Topic %d howto", i), "howto", scene})
	}
	build := func(order []int) (Book, string) {
		b := Book{Root: t.TempDir(), Scope: "/work/project"}
		src := seed(t, b, 1)
		for _, i := range order {
			a := articles[i]
			indexArticle(t, b, src, a.title, a.kind, a.scene)
		}
		return b, readIndex(t, b)
	}
	forward, reverse := []int{}, []int{}
	for i := range articles {
		forward = append(forward, i)
		reverse = append([]int{i}, reverse...)
	}
	b, first := build(forward)
	_, second := build(reverse)
	if first != second {
		t.Fatalf("the same articles saved in another order give another index:\n%s\n---\n%s", first, second)
	}
	wantHeadings := []string{}
	for i := 0; i < 8; i++ {
		wantHeadings = append(wantHeadings, fmt.Sprintf("## when topic %d (2)", i))
	}
	if got := indexHeadings(first); !slices.Equal(got, wantHeadings) {
		t.Fatalf("scenes with the same count come in the order of their letters:\n got %q\nwant %q", got, wantHeadings)
	}
	report, err := b.Lint()
	if err != nil || len(report.Repaired) != 0 {
		t.Fatalf("an index made by saving is what Lint expects: %+v %v", report, err)
	}
	dir, _ := b.directory(false, "pages")
	if err := os.Remove(filepath.Join(dir, "index.md")); err != nil {
		t.Fatal(err)
	}
	if report, err := b.Lint(); err != nil || !slices.Equal(report.Repaired, []string{"index"}) || readIndex(t, b) != first {
		t.Fatalf("Lint writes the same bytes when the index is lost: %+v %v", report, err)
	}
}

// A title is one line of link text whatever it holds: a line break, a square bracket or a backslash in it neither ends the link text nor
// starts another line.
func TestTheIndexKeepsEveryTitleOnOneLine(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	titles := []string{"Two\nlines\r\nand \u2028 a break", "Closes ] early [and](opens) a link", `A back\slash\]`, "Plain title"}
	for _, title := range titles {
		indexArticle(t, b, src, title, "rule", "when naming")
	}
	index := readIndex(t, b)
	line := regexp.MustCompile(`^- \[(?:[^\]\\]|\\.)+\]\([0-9a-f]{16}\.md\) \x{2014} rule, lesson:[0-9a-f]{16}$`)
	articles := 0
	for _, l := range strings.Split(index, "\n") {
		switch {
		case l == "" || strings.HasPrefix(l, "# ") || strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "An index of") || strings.HasPrefix(l, "Read an article") || strings.HasPrefix(l, "Change history"):
		case line.MatchString(l):
			articles++
		default:
			t.Fatalf("a line that is neither a heading nor one whole article line (a title broke it): %q\n%s", l, index)
		}
	}
	if articles != len(titles) {
		t.Fatalf("one line for each article: %d of %d\n%s", articles, len(titles), index)
	}
	if !strings.Contains(index, `[Closes \] early \[and\](opens) a link]`) || !strings.Contains(index, `[A back\\slash\\\]]`) || !strings.Contains(index, "[Two lines and a break]") {
		t.Fatalf("the brackets and the backslash are escaped and a break is one space:\n%s", index)
	}
}

// A scene is compared as the text between its leading and trailing spaces, and an article with only a kind or only a scene is
// unclassified.
func TestGroupTopicsComparesTheTrimmedSceneAndNeedsKindAndScene(t *testing.T) {
	live := []Page{
		{ID: "0000000000000001", Title: "A", Kind: "rule", Scene: "when x"},
		{ID: "0000000000000002", Title: "B", Kind: "rule", Scene: "  when x\t"},
		{ID: "0000000000000003", Title: "C", Kind: "rule", Scene: "when y"},
		{ID: "0000000000000004", Title: "D", Kind: "", Scene: "when x"},
		{ID: "0000000000000005", Title: "E", Kind: "rule", Scene: " "},
		{ID: "0000000000000006", Title: "F", Kind: "rule", Scene: ""},
	}
	topics, alone, unclassified := groupTopics(live)
	if len(topics) != 1 || topics[0].scene != "when x" || len(topics[0].pages) != 2 {
		t.Fatalf("one scene of two articles, the spaces around a scene not counting: %+v", topics)
	}
	if len(alone) != 1 || alone[0].ID != "0000000000000003" {
		t.Fatalf("the article alone in its scene: %+v", alone)
	}
	ids := []string{}
	for _, p := range unclassified {
		ids = append(ids, p.ID)
	}
	// in index order: a rule before the one with no kind at all, ids in order within a kind
	if !slices.Equal(ids, []string{"0000000000000005", "0000000000000006", "0000000000000004"}) {
		t.Fatalf("no kind, a scene of only spaces and no scene are unclassified: %v", ids)
	}
}

// Topics is the count the headings have, over the live articles only, and the number of live articles in all.
func TestTopicsAreTheScenesTwoLiveArticlesShare(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	for i := 0; i < 3; i++ {
		indexArticle(t, b, src, fmt.Sprintf("Release %d", i), "rule", "when releasing")
	}
	for i := 0; i < 2; i++ {
		indexArticle(t, b, src, fmt.Sprintf("Commit %d", i), "rule", "when committing")
	}
	indexArticle(t, b, src, "Alone", "rule", "when alone")
	gone := indexArticle(t, b, src, "Withdrawn", "rule", "when committing")
	if _, _, err := b.Withdraw(Withdrawal{ID: gone.ID, Revision: gone.Revision, Sources: []string{src}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	got, err := b.Topics()
	want := []SceneCount{{Scene: "when releasing", Count: 3}, {Scene: "when committing", Count: 2}}
	if err != nil || got.Articles != 6 || !slices.Equal(got.Scenes, want) {
		t.Fatalf("scenes of two or more live articles, most first, and the live articles in all (6): %+v %v", got, err)
	}
	if dir, derr := b.directory(false, "pages"); derr != nil || got.IndexPath != filepath.Join(dir, "index.md") {
		t.Fatalf("the index, which leaves a withdrawn article out, is the one the live articles make: %+v %v", got, derr)
	}
}

// Topics gives the path of index.md only while the file holds exactly the index the live articles make now: a missing file, the older
// form (a list by id), a different byte, a link to a file with the right text, all give no path; Lint and saving an article give it back.
// Topics itself never writes the file.
func TestTopicsGiveThePathOfTheIndexOnlyWhileItIsTheIndexTheArticlesMake(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	indexArticle(t, b, src, "Release one", "rule", "when releasing")
	indexArticle(t, b, src, "Release two", "rule", "when releasing")
	dir, err := b.directory(false, "pages")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "index.md")
	current := readIndex(t, b)
	pathNow := func() string {
		got, err := b.Topics()
		if err != nil || len(got.Scenes) != 1 {
			t.Fatalf("one topic whatever the file is: %+v %v", got, err)
		}
		return got.IndexPath
	}
	if got := pathNow(); got != path {
		t.Fatalf("the index the saves wrote is the current one: %q, want %q", got, path)
	}
	olderForm := "# Wiki grown from conversations\n\n- [0123456789abcdef](0123456789abcdef.md) \u2014 \"Old title\" / 1 sources / hypothesis\n\nChange history: [log.md](log.md)\n"
	other := filepath.Join(t.TempDir(), "right-text.md")
	if err := os.WriteFile(other, []byte(current), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func() error{
		"older form":    func() error { return os.WriteFile(path, []byte(olderForm), 0o600) },
		"one byte more": func() error { return os.WriteFile(path, []byte(current+"x"), 0o600) },
		"one byte less": func() error { return os.WriteFile(path, []byte(current[:len(current)-1]), 0o600) },
		"missing":       func() error { return os.Remove(path) },
		"a link":        func() error { _ = os.Remove(path); return os.Symlink(other, path) },
	}
	for name, damage := range cases {
		if err := damage(); err != nil {
			t.Fatal(err)
		}
		if got := pathNow(); got != "" {
			t.Fatalf("%s: not the index the articles make, so no path: %q", name, got)
		}
		if _, err := b.Lint(); err != nil {
			t.Fatal(err)
		}
		if got := pathNow(); got != path || readIndex(t, b) != current {
			t.Fatalf("%s: Lint writes the index again and the path comes back: %q", name, got)
		}
	}
	if err := os.WriteFile(path, []byte(olderForm), 0o600); err != nil {
		t.Fatal(err)
	}
	if pathNow() != "" || func() string { got, _ := os.ReadFile(path); return string(got) }() != olderForm {
		t.Fatal("Topics does not write the file")
	}
	indexArticle(t, b, src, "Release three", "rule", "when releasing")
	if got, err := b.Topics(); err != nil || got.IndexPath != path || got.Scenes[0].Count != 3 {
		t.Fatalf("saving an article writes the index and the path comes back: %+v %v", got, err)
	}
}

// Scenes that differ only in the spaces inside them (two spaces, an ideographic space) are one topic: the index has one heading, the
// session start's counts have one entry, and a maintenance task offers one place to move an article to, all with the same name. The
// scene of a saved article is not rewritten.
func TestScenesThatDifferOnlyInSpaceAreOneTopicInTheIndexTheCountsAndTheMaintenance(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	scenes := []string{"when naming", "when naming", "when  naming", "when  naming", "when\u3000naming"}
	for i, scene := range scenes {
		indexArticle(t, b, src, fmt.Sprintf("Naming rule %d", i), "rule", scene)
	}
	lonely := indexArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	if headings := indexHeadings(readIndex(t, b)); !slices.Equal(headings, []string{"## when naming (5)", "## Other topics (1)"}) {
		t.Fatalf("one heading for the spellings of a scene: %q\n%s", headings, readIndex(t, b))
	}
	got, err := b.Topics()
	if want := []SceneCount{{Scene: "when naming", Count: 5}}; err != nil || !slices.Equal(got.Scenes, want) {
		t.Fatalf("the counts of the session start have one entry: %+v %v", got, err)
	}
	task, ok := taskOf(t, b, lonely)
	if want := []SceneCount{{Scene: "when naming", Count: 5}}; !ok || !slices.Equal(task.Scenes, want) {
		t.Fatalf("a maintenance task offers the one topic: %+v", task)
	}
	stored, err := b.Query("lesson:" + lonely.ID)
	if err != nil || len(stored.Lessons) != 1 {
		t.Fatal(err)
	}
	for _, p := range live(t, b) {
		if strings.HasPrefix(p.Title, "Naming rule") && !slices.Contains(scenes, p.Scene) {
			t.Fatalf("the scene of a saved article is kept as written: %q", p.Scene)
		}
	}
}

func live(t *testing.T, b Book) []Page {
	t.Helper()
	pages, err := b.Live()
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// A scene and a title are text of one line, not Markdown: what could start raw HTML, end the link text, or open a code span that reaches
// from the title over the link to the scene (backslash, square brackets, backtick, a less-than sign) is escaped alike in a heading, in
// the title of a line and in the scene of a line of Other topics. The same articles give the same bytes.
func TestTheIndexEscapesTheSceneAndTheTitleTheSameWay(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	odd := "[x](u) `c` <b>b</b> <!-- h \\"
	indexArticle(t, b, src, "alone `title` <!-- hidden", "fact", odd)
	indexArticle(t, b, src, "Shared one", "rule", odd+" s")
	indexArticle(t, b, src, "Shared two", "rule", odd+" s")
	first := readIndex(t, b)
	want := `\[x\](u) \` + "`c\\` &lt;b>b&lt;/b> &lt;!-- h \\\\"
	if !strings.Contains(first, "## "+want+" s (2)\n") {
		t.Fatalf("the heading of a topic has its scene escaped:\n%s", first)
	}
	if !strings.Contains(first, ", scene: "+want+"\n") || !strings.Contains(first, "[alone \\`title\\` &lt;!-- hidden](") {
		t.Fatalf("the scene and the title of a line of Other topics are escaped the same way:\n%s", first)
	}
	// nothing of the scene or a title is left raw: no unescaped backtick or less-than sign outside the fixed text of the index
	raw := regexp.MustCompile("\\\\.").ReplaceAllString(first, "")
	for _, l := range strings.Split(raw, "\n") {
		if (strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "- [")) && strings.ContainsAny(l, "`<") {
			t.Fatalf("a backtick or a less-than sign is left raw in %q", l)
		}
	}
	if second := string(indexOf(live(t, b))); second != first {
		t.Fatalf("the same articles give the same bytes:\n%s\n%s", first, second)
	}
}

// Two different texts never give one text in the index: a scene or a title that holds the escape of another ("&lt;q" beside "<q")
// is written with its ampersand escaped, so the agent that reads the file as plain text can tell them apart. Before, "<q" and "&lt;q" both
// came out as "&lt;q".
func TestTheIndexWritesTwoDifferentScenesAndTitlesAsTwoDifferentTexts(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	indexArticle(t, b, src, "Angle <q", "fact", "<q")
	indexArticle(t, b, src, "Angle &lt;q", "fact", "&lt;q")
	indexArticle(t, b, src, "Amp &", "fact", "&")
	indexArticle(t, b, src, "Amp &amp;", "fact", "&amp;")
	index := readIndex(t, b)
	for _, want := range []string{
		"[Angle &lt;q](", "[Angle &amp;lt;q](", "[Amp &amp;](", "[Amp &amp;amp;](",
		", scene: &lt;q\n", ", scene: &amp;lt;q\n", ", scene: &amp;\n", ", scene: &amp;amp;\n",
	} {
		if strings.Count(index, want) != 1 {
			t.Fatalf("%q is written %d times, not once:\n%s", want, strings.Count(index, want), index)
		}
	}
}

// Every operation that changes which articles are live writes the index in the same save (publishIngest, under the page lock), so right
// after it index.md is the index of the live articles and the session start can point at it: withdrawing, deleting, restoring and
// editing an article, saving one that replaces another, patching a scene and classifying. A loop that looks at the file only after a later
// save (as an earlier test of this file does) would hide a path that leaves the file as it was.
func TestTheIndexIsTheIndexOfTheLiveArticlesRightAfterEveryOperationThatChangesWhichAreLive(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	check := func(step string) {
		t.Helper()
		if got, want := readIndex(t, b), string(indexOf(live(t, b))); got != want {
			t.Fatalf("%s: index.md is not the index of the live articles:\n%s\nwant\n%s", step, got, want)
		}
		if got, err := b.Topics(); err != nil || got.IndexPath == "" {
			t.Fatalf("%s: the session start has no index to point at: %+v %v", step, got, err)
		}
	}
	var arts []Page
	for i := 0; i < 6; i++ {
		arts = append(arts, indexArticle(t, b, src, fmt.Sprintf("Listing rule %d", i), "rule", "when listing"))
	}
	check("saves")
	if _, _, err := b.Withdraw(Withdrawal{ID: arts[0].ID, Revision: arts[0].Revision, Sources: []string{src}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	check("withdraw")
	if strings.Contains(readIndex(t, b), arts[0].ID) {
		t.Fatal("a withdrawn article is still in the index")
	}
	withdrawn, err := b.Query("lesson:" + arts[0].ID)
	if err != nil || len(withdrawn.Lessons) != 1 {
		t.Fatalf("%v %v", withdrawn, err)
	}
	if _, _, err := b.Manage(Change{ID: arts[0].ID, Revision: withdrawn.Lessons[0].Revision, Action: "restore"}); err != nil {
		t.Fatal(err)
	}
	check("restore")
	if !strings.Contains(readIndex(t, b), arts[0].ID) {
		t.Fatal("a restored article is not in the index")
	}
	if _, _, err := b.Manage(Change{ID: arts[1].ID, Revision: arts[1].Revision, Action: "delete"}); err != nil {
		t.Fatal(err)
	}
	check("delete")
	if strings.Contains(readIndex(t, b), arts[1].ID) {
		t.Fatal("a deleted article is still in the index")
	}
	if _, _, err := b.Manage(Change{ID: arts[2].ID, Revision: arts[2].Revision, Action: "edit", Title: "Listing rule 2 edited", Lesson: arts[2].Lesson, AppliesTo: arts[2].AppliesTo, Body: "", Kind: "howto", Scene: "when editing"}); err != nil {
		t.Fatal(err)
	}
	check("edit")
	d := draft(src, "Listing rule 3 again")
	d.Scene, d.Replaces = "when listing", []string{arts[3].ID}
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	check("save that replaces")
	if strings.Contains(readIndex(t, b), arts[3].ID) {
		t.Fatal("a replaced article is still in the index")
	}
	if _, err := b.Patch(Patch{ID: arts[4].ID, Revision: arts[4].Revision, Sources: []string{src}, ChangeReason: "move the article", Edits: []TextEdit{{Field: "scene", Before: "when listing", After: "when patching"}}}); err != nil {
		t.Fatal(err)
	}
	check("patch")
	if err := b.RewriteWithoutKindScene(arts[5].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Lint(); err != nil { // the file of a legacy article is written by hand in this test; the operation under test comes next
		t.Fatal(err)
	}
	if _, err := b.Classify(arts[5].ID, "rule", "when listing"); err != nil {
		t.Fatal(err)
	}
	check("classify")
}
