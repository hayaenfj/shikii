package main

import (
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
	if _, err := b.Withdraw(notebook.Withdrawal{ID: withdrawn.ID, Revision: withdrawn.Revision, Sources: []string{source}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Manage(notebook.Change{ID: deleted.ID, Revision: deleted.Revision, Action: "delete"}); err != nil {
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
// related_articles, and only then (a smaller bound) the summary and the conditions with the rest of the text. No entry holds its
// links without its summary and conditions, at any bound, and output names the links that went.
func TestRelatedArticlesGoBeforeTheSummaryAndTheConditionsUnderABound(t *testing.T) {
	b, source := loopBook(t)
	links := []string{}
	for i := 1; i <= 4; i++ {
		links = append(links, loopPage(t, b, source, map[string]any{"title": fmt.Sprintf("Quartz parser note %d", i), "lesson": "The quartz parser keeps its checks.", "applies_to": fmt.Sprintf("quartz parser %d", i), "kind": "howto", "body": "The parser note body."}).ID)
	}
	for i := 1; i <= 2; i++ {
		loopPage(t, b, source, map[string]any{"title": fmt.Sprintf("Ledger approval rule %d", i), "lesson": strings.Repeat(fmt.Sprintf("Ask owner %d before the ledger is approved. ", i), 40), "applies_to": strings.Repeat(fmt.Sprintf("When ledger approval %d is checked. ", i), 27), "rationale": strings.Repeat(fmt.Sprintf("Owner %d approval was skipped once. ", i), 40), "kind": "rule", "body": strings.Repeat("Owner approval is required.\n\n", 200), "related": links})
	}
	seen := map[string]bool{}
	// the bound that the reply fits as it is, and then the bounds from 16 KiB down to the smallest, where the reply has to be lightened
	bounds := []int{40 << 10}
	for bound := 16 << 10; bound >= workMinBudget; bound -= 512 {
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
		withLinks, withoutText := 0, 0
		for _, raw := range entries {
			e := loopObject(t, raw)
			// the text of an entry: its article page, or the summary and the conditions of its shortened form
			if e["article"] == nil && (e["summary"] == nil || e["applies_to"] == nil) {
				withoutText++
			}
			if e["related_articles"] != nil {
				withLinks++
				if len(relatedNames(t, e)) != 4 {
					t.Fatalf("bound %d: an entry that names its links names the four of them: %v", bound, e["related_articles"])
				}
			}
		}
		if bound == 40<<10 && withLinks != 2 {
			t.Fatalf("precondition: a reply that fits as it is names the links of both entries: %d", withLinks)
		}
		// no link outlasts a text: when any entry has lost its summary and conditions, no entry names its links
		if withoutText > 0 && withLinks > 0 {
			t.Fatalf("bound %d: %d entries lost their text while %d still name their links", bound, withoutText, withLinks)
		}
		if withLinks < 2 && !strings.Contains(fmt.Sprint(reply["output"]), "knowledge[].related_articles") {
			t.Fatalf("bound %d: links went and output does not name them: %v", bound, reply["output"])
		}
		t.Logf("bound %d: entries %d, with links %d, without text %d", bound, len(entries), withLinks, withoutText)
		switch {
		case withLinks == 2 && withoutText == 0:
			seen["links and text"] = true
		case withLinks < 2 && withoutText == 0:
			seen["links gone, text kept"] = true
		case withoutText > 0:
			seen["text gone"] = true
		}
	}
	for _, stage := range []string{"links and text", "links gone, text kept", "text gone"} {
		if !seen[stage] {
			t.Errorf("the sweep of bounds never meets a reply with %s: the test does not see the order the links go in (%v)", stage, seen)
		}
	}
}
