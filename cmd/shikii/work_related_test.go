package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// relatedLinks is a wiki of one article that links to others: "Ledger approval rule" (the article a search finds) and the articles
// it names in related, in the order the article wrote them. The linked articles share none of its words, so only the link can bring
// them into a preparation. Their kinds differ: the links of every kind are named, history included.
type relatedLinks struct {
	book   notebook.Book
	source string
	main   notebook.Page
	links  []notebook.Page
}

var relatedKinds = []string{"howto", "history", "criteria", "fact", "rule", "howto"}

func newRelatedLinks(t *testing.T, book notebook.Book, source string, count int) relatedLinks {
	t.Helper()
	r := relatedLinks{book: book, source: source}
	ids := []string{}
	for i := 0; i < count; i++ {
		link := loopPage(t, book, source, map[string]any{"title": fmt.Sprintf("Quartz parser note %d", i+1), "lesson": fmt.Sprintf("The quartz parser keeps its checks, number %d.", i+1), "applies_to": fmt.Sprintf("quartz parser %d", i+1), "kind": relatedKinds[i%len(relatedKinds)], "body": "The parser note body."})
		r.links = append(r.links, link)
		ids = append(ids, link.ID)
	}
	r.main = loopPage(t, book, source, map[string]any{"title": "Ledger approval rule", "lesson": "Ask the owner before the ledger is approved.", "applies_to": "when the ledger approval is checked", "kind": "rule", "body": "Owner approval is required.\n\nKeep the exception open.", "related": ids})
	return r
}

func relatedEntry(t *testing.T, reply map[string]any, id string) map[string]any {
	t.Helper()
	entries, _ := reply["knowledge"].([]any)
	for _, raw := range entries {
		if e := loopObject(t, raw); e["id"] == id {
			return e
		}
	}
	t.Fatalf("the preparation has no knowledge entry for %s: %v", id, reply["knowledge"])
	return nil
}

// relatedNames reads related_articles of an entry as "id title" lines, in the order the reply wrote them. A reply without the key is nil.
func relatedNames(t *testing.T, entry map[string]any) []string {
	t.Helper()
	raw, present := entry["related_articles"]
	if !present {
		return nil
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		t.Fatalf("related_articles is a non-empty list when it is there: %v", raw)
	}
	names := []string{}
	for _, item := range list {
		link, _ := item.(map[string]any)
		if len(link) != 2 || link["id"] == nil || link["title"] == nil {
			t.Fatalf("a related article is {id, title} and nothing else: %v", item)
		}
		names = append(names, fmt.Sprint(link["id"], " ", link["title"]))
	}
	return names
}

// relatedWant is what an entry of main names when the pages it is given are the live ones main links to: they come in the order main
// holds its links (the wiki keeps related sorted, whatever order they were written in), the first four of them (four is written out here, not read from the code).
func relatedWant(t *testing.T, book notebook.Book, main notebook.Page, live ...notebook.Page) []string {
	t.Helper()
	stored, err := book.Query("lesson:" + main.ID)
	if err != nil || len(stored.Lessons) != 1 {
		t.Fatal(stored.Lessons, err)
	}
	want := []string{}
	for _, id := range stored.Lessons[0].Related {
		for _, p := range live {
			if p.ID == id && len(want) < 4 {
				want = append(want, p.ID+" "+p.Title)
			}
		}
	}
	return want
}

func newRelatedLoopLinks(t *testing.T, count int) relatedLinks {
	b, source := loopBook(t)
	return newRelatedLinks(t, b, source, count)
}

// The preparation names, beside each article it supplies, the live articles that article links to: their id and title, in the
// order the article wrote them. Every way a preparation supplies an article does it: its whole page (a search of a standalone
// prepare, and a lesson read on a receipt), the text the hook prepared, and a consult.
func TestPreparationNamesTheLiveArticlesAnArticleLinksTo(t *testing.T) {
	t.Run("standalone search", func(t *testing.T) {
		r := newRelatedLoopLinks(t, 3)
		reply, err := workCall(t, r.book, "prepare", map[string]any{"request": "Check the ledger approval.", "query": "Ledger approval rule"})
		if err != nil {
			t.Fatal(err)
		}
		entry := relatedEntry(t, reply, r.main.ID)
		if entry["article"] == nil {
			t.Fatalf("precondition: the entry carries its article page: %v", entry)
		}
		if got, want := relatedNames(t, entry), relatedWant(t, r.book, r.main, r.links...); !slices.Equal(got, want) {
			t.Fatalf("related_articles of the article that links to three live articles:\nwant %q\n got %q", want, got)
		}
	})
	t.Run("lesson read on a receipt", func(t *testing.T) {
		r := newRelatedLoopLinks(t, 2)
		first, err := workCall(t, r.book, "prepare", map[string]any{"request": "Check the ledger approval.", "query": "Quartz parser note 1"})
		if err != nil {
			t.Fatal(err)
		}
		next, err := workCall(t, r.book, "prepare", map[string]any{"receipt": first["receipt"], "query": "lesson:" + r.main.ID + "@" + r.main.Revision})
		if err != nil {
			t.Fatal(err)
		}
		entry := relatedEntry(t, next, r.main.ID)
		if got, want := relatedNames(t, entry), relatedWant(t, r.book, r.main, r.links...); !slices.Equal(got, want) {
			t.Fatalf("related_articles on a receipt:\nwant %q\n got %q", want, got)
		}
	})
	t.Run("consult on a receipt", func(t *testing.T) {
		r := newRelatedLoopLinks(t, 2)
		first, err := workCall(t, r.book, "prepare", map[string]any{"request": "Check the ledger approval.", "query": "Ledger approval rule"})
		if err != nil {
			t.Fatal(err)
		}
		next, err := workCall(t, r.book, "prepare", map[string]any{"receipt": first["receipt"], "proposal": "Ask the owner before the ledger approval is checked."})
		if err != nil {
			t.Fatal(err)
		}
		entry := relatedEntry(t, next, r.main.ID)
		if entry["experience_check"] == nil {
			t.Fatalf("precondition: the entry is a check of the consult: %v", entry)
		}
		if got, want := relatedNames(t, entry), relatedWant(t, r.book, r.main, r.links...); !slices.Equal(got, want) {
			t.Fatalf("related_articles of a consult check:\nwant %q\n got %q", want, got)
		}
	})
	t.Run("hook preparation", func(t *testing.T) {
		f := newHookTailFixture(t)
		source, err := f.book.CaptureObserved(notebook.Observation{Kind: "test", Title: "Hook evidence", Content: "The export filters stay on.", Reference: "synthetic", Version: "1", ObservedAt: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		links := []notebook.Page{}
		ids := []string{}
		for i := 1; i <= 2; i++ {
			link := loopPage(t, f.book, source.ID, map[string]any{"title": fmt.Sprintf("Quartz parser note %d", i), "lesson": fmt.Sprintf("The quartz parser keeps its checks, number %d.", i), "applies_to": fmt.Sprintf("quartz parser %d", i), "kind": "howto"})
			links, ids = append(links, link), append(ids, link.ID)
		}
		main := loopPage(t, f.book, source.ID, map[string]any{"title": "CSV export filters and totals", "lesson": "CSV export filters and totals", "applies_to": "CSV export filters and totals", "kind": "howto", "body": "The export filters stay on until the totals are checked.", "related": []string{ids[1], ids[0]}})
		f.ask(hookTailRequest)
		_, prepared := f.prepare(0)
		if prepared == nil {
			t.Fatal("the hook prepares the work")
		}
		entry := relatedEntry(t, prepared, main.ID)
		if entry["article"] != nil {
			t.Fatalf("precondition: the hook's entry carries the text it prepared, not the article page: %v", entry)
		}
		if got, want := relatedNames(t, entry), relatedWant(t, f.book, main, links...); !slices.Equal(got, want) {
			t.Fatalf("related_articles of the hook's entry (the order the article holds them):\nwant %q\n got %q", want, got)
		}
	})
}

// A link is named only while its article is live: one a work withdrew, a person deleted, or another article replaced, and one whose
// source is gone, is not. Four links are named at the most, the first four live ones in the order the article wrote them (the fifth
// is not named), and an article without a live link has no related_articles key at all.
func TestRelatedArticlesLeaveOutWhatIsNoLongerLiveAndStopAtFour(t *testing.T) {
	b, source := loopBook(t)
	note := func(title string, src string, extra map[string]any) notebook.Page {
		fields := map[string]any{"title": title, "lesson": "The note " + title + " keeps its checks.", "applies_to": strings.ToLower(title), "kind": "howto", "body": "The note body."}
		for k, v := range extra {
			fields[k] = v
		}
		return loopPage(t, b, src, fields)
	}
	lost, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: "Lost evidence", Content: "Evidence that will be lost.", Reference: "synthetic", Version: "2", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	withdrawn, deleted := note("Quartz withdrawn note", source, nil), note("Quartz deleted note", source, nil)
	replaced, unsourced := note("Quartz replaced note", source, nil), note("Quartz unsourced note", lost.ID, nil)
	live := []notebook.Page{note("Quartz live note 1", source, nil), note("Quartz live note 2", source, nil), note("Quartz live note 3", source, nil), note("Quartz live note 4", source, nil), note("Quartz live note 5", source, nil)}
	ids := []string{withdrawn.ID, deleted.ID, replaced.ID, unsourced.ID}
	for _, p := range live {
		ids = append(ids, p.ID)
	}
	main := loopPage(t, b, source, map[string]any{"title": "Ledger approval rule", "lesson": "Ask the owner before the ledger is approved.", "applies_to": "when the ledger approval is checked", "kind": "rule", "body": "Owner approval is required.", "related": ids})
	solo := loopPage(t, b, source, map[string]any{"title": "Solo ledger approval rule", "lesson": "Ask the owner before the solo ledger is approved.", "applies_to": "when the solo ledger approval is checked", "kind": "rule", "body": "The solo rule links to nobody."})
	orphan := loopPage(t, b, source, map[string]any{"title": "Orphan ledger approval rule", "lesson": "Ask the owner before the orphan ledger is approved.", "applies_to": "when the orphan ledger approval is checked", "kind": "rule", "body": "Everything it links to is gone.", "related": []string{withdrawn.ID, deleted.ID}})
	if _, _, err := b.Withdraw(notebook.Withdrawal{ID: withdrawn.ID, Revision: withdrawn.Revision, Sources: []string{source}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Manage(notebook.Change{ID: deleted.ID, Revision: deleted.Revision, Action: "delete"}); err != nil {
		t.Fatal(err)
	}
	note("Quartz structured parser", source, map[string]any{"replaces": []string{replaced.ID}})
	files, err := filepath.Glob(filepath.Join(b.Root, "records", "wiki-sources", "*", lost.ID+".json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("the lost source has one record: %v %v", files, err)
	}
	if err := os.Remove(files[0]); err != nil {
		t.Fatal(err)
	}
	// precondition: the four are out of the live articles, and the five are in
	current, err := b.Live()
	if err != nil {
		t.Fatal(err)
	}
	isLive := map[string]bool{}
	for _, p := range current {
		isLive[p.ID] = true
	}
	for _, gone := range []notebook.Page{withdrawn, deleted, replaced, unsourced} {
		if isLive[gone.ID] {
			t.Fatalf("precondition: %q is not live", gone.Title)
		}
	}
	// a search hands out two articles at the most, so each article is read by its id in a preparation of its own
	entryOf := func(p notebook.Page) map[string]any {
		reply, err := workCall(t, b, "prepare", map[string]any{"request": "Check the ledger approval.", "query": "lesson:" + p.ID})
		if err != nil {
			t.Fatal(err)
		}
		return relatedEntry(t, reply, p.ID)
	}
	if got, want := relatedNames(t, entryOf(main)), relatedWant(t, b, main, live...); !slices.Equal(got, want) {
		t.Fatalf("the four links are the first four live ones in the order the article holds them; the fifth live one is not named:\nwant %q\n got %q", want, got)
	}
	for _, p := range []notebook.Page{solo, orphan} {
		if entry := entryOf(p); entry["related_articles"] != nil {
			t.Errorf("%q has no live link, so its entry has no related_articles key: %v", p.Title, entry["related_articles"])
		}
	}
}

// Under a bound that the reply does not fit, the links go before anything the article says: the last entries first, their
// related_articles, then (a smaller bound) the article page of an entry, which leaves its summary and conditions, and only then
// (a smaller one still) those too. No entry holds its links once any entry has lost its article page, at any bound, and output names
// the links that went. A short form (no article page, only the summary and the conditions) counts as text gone: the text of an
// entry is its article page.
func TestRelatedArticlesGoBeforeTheSummaryAndTheConditionsUnderABound(t *testing.T) {
	b, source := loopBook(t)
	links := []string{}
	for i := 1; i <= 4; i++ {
		links = append(links, loopPage(t, b, source, map[string]any{"title": fmt.Sprintf("Quartz parser note %d", i), "lesson": "The quartz parser keeps its checks.", "applies_to": fmt.Sprintf("quartz parser %d", i), "kind": "howto", "body": "The parser note body."}).ID)
	}
	for i := 1; i <= 2; i++ {
		loopPage(t, b, source, map[string]any{"title": fmt.Sprintf("Ledger approval rule %d", i), "lesson": strings.Repeat(fmt.Sprintf("Ask owner %d before the ledger is approved. ", i), 40), "applies_to": strings.Repeat(fmt.Sprintf("When ledger approval %d is checked. ", i), 27), "rationale": strings.Repeat(fmt.Sprintf("Owner %d approval was skipped once. ", i), 40), "kind": "rule", "body": strings.Repeat("Owner approval is required.\n\n", 200), "related": links})
	}
	fullSize, _, _, _ := ledgerSize(t, b, 64<<10)
	seen := map[string]bool{}
	// the bound that the reply fits as it is, and then the bounds from there down to the smallest, where the reply has to be lightened
	bounds := []int{fullSize + 512}
	for bound := fullSize; bound >= workMinBudget; bound -= 512 {
		bounds = append(bounds, bound)
	}
	for _, bound := range bounds {
		reply, err := workCall(t, b, "prepare", map[string]any{"request": "Check the ledger approval.", "query": "Ledger approval rule", "max_bytes": bound})
		if err != nil {
			t.Fatalf("bound %d: %v", bound, err)
		}
		entries, _ := reply["knowledge"].([]any)
		if len(entries) != 2 {
			t.Fatalf("bound %d: the search supplies its two articles: %d", bound, len(entries))
		}
		withLinks, withoutArticle, withoutSummary := 0, 0, 0
		for _, raw := range entries {
			e := loopObject(t, raw)
			if e["article"] == nil {
				withoutArticle++
				if e["summary"] == nil || e["applies_to"] == nil {
					withoutSummary++
				}
			}
			if e["related_articles"] != nil {
				withLinks++
				if len(relatedNames(t, e)) != 4 {
					t.Fatalf("bound %d: an entry that names its links names the four of them: %v", bound, e["related_articles"])
				}
			}
		}
		if bound == fullSize+512 && withLinks != 2 {
			t.Fatalf("precondition: a reply that fits as it is names the links of both entries: %d", withLinks)
		}
		// no link outlasts a text: when any entry has lost its article page, no entry names its links
		if withoutArticle > 0 && withLinks > 0 {
			t.Fatalf("bound %d: %d entries lost their article page while %d still name their links", bound, withoutArticle, withLinks)
		}
		if withLinks < 2 && !strings.Contains(fmt.Sprint(reply["output"]), "knowledge[].related_articles") {
			t.Fatalf("bound %d: links went and output does not name them: %v", bound, reply["output"])
		}
		t.Logf("bound %d: entries %d, with links %d, without article %d, without summary %d", bound, len(entries), withLinks, withoutArticle, withoutSummary)
		switch {
		case withLinks == 2 && withoutArticle == 0:
			seen["links and text"] = true
		case withLinks < 2 && withoutArticle == 0:
			seen["links gone, text kept"] = true
		case withoutArticle > 0 && withoutSummary == 0:
			seen["article page gone, summary kept"] = true
		case withoutSummary > 0:
			seen["summary gone"] = true
		}
	}
	for _, stage := range []string{"links and text", "links gone, text kept", "article page gone, summary kept", "summary gone"} {
		if !seen[stage] {
			t.Errorf("the sweep of bounds never meets a reply with %s: the test does not see the order the links go in (%v)", stage, seen)
		}
	}
}

// linkedLedger is a wiki of two long "Ledger approval rule" articles that each link to the same four notes (long titles, so the links
// weigh about 1.7 KB of a reply). The notes share none of the rule's words, so only the link brings them into a preparation.
func linkedLedger(t *testing.T) (notebook.Book, []notebook.Page) {
	t.Helper()
	b, source := loopBook(t)
	notes := []notebook.Page{}
	ids := []string{}
	for i := 1; i <= 4; i++ {
		note := loopPage(t, b, source, map[string]any{"title": fmt.Sprintf("Quartz parser note %d %s", i, strings.Repeat("x", 150)), "lesson": "The quartz parser keeps its checks.", "applies_to": fmt.Sprintf("quartz parser %d", i), "kind": "howto", "body": "The parser note body."})
		notes, ids = append(notes, note), append(ids, note.ID)
	}
	for i := 1; i <= 2; i++ {
		loopPage(t, b, source, map[string]any{"title": fmt.Sprintf("Ledger approval rule %d", i), "lesson": "Ask owner before the ledger is approved.", "applies_to": "When ledger approval is checked.", "kind": "rule", "body": strings.Repeat("Owner approval is required.\n\n", 60), "related": ids})
	}
	return b, notes
}

// ledgerSize prepares the search for the two rules under max_bytes and reads how the reply stands: its size, how many entries still
// carry their article page (the text), how many name their links, and what output says was left out.
func ledgerSize(t *testing.T, b notebook.Book, bound int) (size, articles, withLinks int, output string) {
	t.Helper()
	reply, err := workCall(t, b, "prepare", map[string]any{"request": "Check the ledger approval.", "query": "Ledger approval rule", "max_bytes": bound})
	if err != nil {
		t.Fatalf("bound %d: %v", bound, err)
	}
	entries, _ := reply["knowledge"].([]any)
	if len(entries) != 2 {
		t.Fatalf("bound %d: the search supplies its two rules: %d", bound, len(entries))
	}
	for _, raw := range entries {
		e := loopObject(t, raw)
		if e["article"] != nil {
			articles++
		}
		if e["related_articles"] != nil {
			withLinks++
		}
	}
	raw, _ := json.Marshal(reply)
	return len(raw), articles, withLinks, fmt.Sprint(reply["output"])
}

// A reply that is over its bound by less than its links weigh loses its links and keeps the text of every article. The control is the
// same wiki with the notes withdrawn (the rules keep their related ids, but none is live, so no entry names a link): wherever the
// control keeps the text of both rules under a bound, the linked wiki keeps it too, and only its links go. Before, the first thing to go
// was the article page of every entry (down to its summary), and the links stayed beside the short forms.
func TestPreparationOverItsBoundByTheLinksLeavesOutTheLinksAndKeepsTheText(t *testing.T) {
	b, notes := linkedLedger(t)
	fullSize, fullArticles, fullLinks, _ := ledgerSize(t, b, 64<<10)
	if fullArticles != 2 || fullLinks != 2 {
		t.Fatalf("precondition: a reply that fits as it is carries two articles and two sets of links: %d, %d", fullArticles, fullLinks)
	}
	bounds := []int{}
	for bound := fullSize + 200; bound >= fullSize-3000; bound -= 64 {
		bounds = append(bounds, bound)
	}
	type stand struct{ size, articles, withLinks int }
	linked := map[int]stand{}
	for _, bound := range bounds {
		size, articles, withLinks, _ := ledgerSize(t, b, bound)
		linked[bound] = stand{size, articles, withLinks}
	}
	for _, note := range notes {
		if _, _, err := b.Withdraw(notebook.Withdrawal{ID: note.ID, Revision: note.Revision, Sources: []string{note.Sources[0].ID}, Reason: "the control wiki has no live link"}); err != nil {
			t.Fatal(err)
		}
	}
	linksOnly := 0
	for _, bound := range bounds {
		size, controlArticles, controlLinks, _ := ledgerSize(t, b, bound)
		if controlLinks != 0 {
			t.Fatalf("bound %d: the control names no link: %d", bound, controlLinks)
		}
		got := linked[bound]
		if got.size > bound {
			t.Errorf("bound %d: the linked reply is %d bytes, over its bound", bound, got.size)
		}
		if controlArticles == 2 && got.articles != 2 {
			t.Errorf("bound %d: the same rules without links keep their text (%d bytes), but with links %d of 2 kept it (links on %d): the links must go first", bound, size, got.articles, got.withLinks)
		}
		if got.articles == 2 && got.withLinks < 2 {
			linksOnly++
		}
	}
	if linksOnly == 0 {
		t.Errorf("the sweep of bounds never meets a reply that left its links out and kept the text of both articles: %v", linked)
	}
}
