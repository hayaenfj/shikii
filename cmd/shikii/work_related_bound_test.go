package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// linkedHookArticle saves a "howto" article of the hook fixture's wiki that links to related.
func linkedHookArticle(t *testing.T, b notebook.Book, title, body string, related []string) notebook.Page {
	t.Helper()
	source, err := b.CaptureObserved(notebook.Observation{Kind: "test", Title: title + " evidence", Content: "A bounded synthetic condition.", Reference: "synthetic", Version: "interim", ObservedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.Ingest(notebook.Draft{Title: title, Lesson: title, Body: &body, AppliesTo: title, Kind: "howto", Scene: "synthetic review", Sources: []string{source.ID}, Related: related})
	if err != nil {
		t.Fatal(err)
	}
	return *r.Page
}

// hookTexts says, for each filler, how many entries of the hook's prepared work still carry the text of their article (the hook writes
// it as text), how many name their links, and whether the preparation was delivered at all. -1 texts is a refused preparation.
func hookTexts(t *testing.T, f *hookTailFixture, fillers []int) (texts, links []int) {
	t.Helper()
	for _, filler := range fillers {
		context, prepared := f.prepare(filler)
		if prepared == nil {
			texts, links = append(texts, -1), append(links, 0)
			continue
		}
		if n := hookContextLength(context); n > hookContextMax {
			t.Fatalf("filler %d: the context is %d characters, over %d", filler, n, hookContextMax)
		}
		withText, withLinks := 0, 0
		entries, _ := prepared["knowledge"].([]any)
		for _, raw := range entries {
			e := loopObject(t, raw)
			if e["article"] != nil || e["text"] != nil {
				withText++
			}
			if e["related_articles"] != nil {
				withLinks++
			}
		}
		texts, links = append(texts, withText), append(links, withLinks)
	}
	return texts, links
}

// hookLinkSweep makes the wiki of the hook fixture (four notes with long titles, and two articles on the CSV export that link to the
// notes when linked, and name no link when not) and prepares the request under each filler.
func hookLinkSweep(t *testing.T, linked bool, fillers []int) (texts, links []int) {
	t.Helper()
	f := newHookTailFixture(t)
	ids := []string{}
	for i := 1; i <= 4; i++ {
		ids = append(ids, linkedHookArticle(t, f.book, fmt.Sprintf("Quartz parser note %d %s", i, strings.Repeat("q", 150)), "The parser note body.", nil).ID)
	}
	if !linked {
		ids = nil
	}
	for i := 1; i <= 2; i++ {
		linkedHookArticle(t, f.book, fmt.Sprintf("CSV export filters and totals %d", i), strings.Repeat("The export filters stay on until the totals are checked.\n\n", 4), ids)
	}
	f.ask(hookTailRequest)
	return hookTexts(t, f, fillers)
}

// An article that links to others keeps as much of its text under the hook's bound as the same article without links does. Output
// names the links that went (a sentence of its own), and before, that sentence was what the last 250 characters of room paid for: the
// reply that held both articles whole as it was written lost the text of both once the links were out and output was in. The control is
// the same wiki with the two articles linking to nothing (the notes stay in it, and none is named). The bound is the hook's own: the
// filler stands in for what the hook wrote before the prepared work.
func TestHookPreparationWithLinksKeepsTheTextTheSameArticlesWithoutLinksKeep(t *testing.T) {
	fillers := []int{}
	for filler := 0; filler <= 3200; filler += 5 {
		fillers = append(fillers, filler)
	}
	var linkedTexts, linkedLinks, controlTexts, controlLinks []int
	t.Run("with links", func(t *testing.T) { linkedTexts, linkedLinks = hookLinkSweep(t, true, fillers) })
	t.Run("control", func(t *testing.T) { controlTexts, controlLinks = hookLinkSweep(t, false, fillers) })
	worse, first, linksOnly, linksAndText := 0, -1, 0, 0
	for i, filler := range fillers {
		if controlLinks[i] != 0 {
			t.Fatalf("filler %d: the control names no link: %d", filler, controlLinks[i])
		}
		if controlTexts[i] > linkedTexts[i] {
			if worse++; first < 0 {
				first = i
			}
		}
		if linkedTexts[i] == 2 && linkedLinks[i] == 2 {
			linksAndText++
		}
		if linkedTexts[i] == 2 && linkedLinks[i] < 2 {
			linksOnly++
		}
	}
	if worse > 0 {
		t.Errorf("at %d of %d fillers the same articles without links keep more text than with links; the first, filler %d: %d entries with their text without links, %d with links (links named on %d): the text comes before the notice that links went", worse, len(fillers), fillers[first], controlTexts[first], linkedTexts[first], linkedLinks[first])
	}
	if linksAndText == 0 || linksOnly == 0 {
		t.Errorf("the sweep never meets a reply with links and text (%d) and one that left its links out and kept the text (%d): it does not see the bound the links go at", linksAndText, linksOnly)
	}
}

// The same under the bound a caller of prepare gives (max_bytes), which the CLI and the MCP tool take: the reply of the wiki whose
// rules link to four notes, without the links it names, is what the same rules would write without links (the page of each rule keeps its
// related ids either way). Wherever the bound holds that reply (with a few bytes to spare), both rules keep their text, and the links
// are what goes.
func TestPreparationUnderABoundThatHoldsTheReplyWithoutItsLinksKeepsTheText(t *testing.T) {
	b, _ := linkedLedger(t)
	reply, err := workCall(t, b, "prepare", map[string]any{"request": "Check the ledger approval.", "query": "Ledger approval rule", "max_bytes": 64 << 10})
	if err != nil {
		t.Fatal(err)
	}
	fullRaw, _ := json.Marshal(reply)
	entries, _ := reply["knowledge"].([]any)
	for _, raw := range entries {
		delete(raw.(map[string]any), "related_articles")
	}
	withoutRaw, _ := json.Marshal(reply)
	full, without := len(fullRaw), len(withoutRaw)
	if len(entries) != 2 || full-without < 1500 {
		t.Fatalf("precondition: two entries whose links weigh more than 1500 bytes: %d entries, %d bytes (%d, %d)", len(entries), full-without, full, without)
	}
	const spare = 16 // the encoders of the reply and of this measure count a few bytes alike
	bounds := 0
	for bound := full - 1; bound >= without+spare; bound -= 4 {
		bounds++
		size, articles, withLinks, output := ledgerSize(t, b, bound)
		if articles != 2 || withLinks == 2 || size > bound {
			t.Fatalf("bound %d holds the reply without its links (%d bytes): both rules keep their text, the links go, and the reply fits; got %d of 2 with their article page, links on %d, %d bytes, output %s", bound, without, articles, withLinks, size, output)
		}
	}
	if bounds < 100 {
		t.Fatalf("the sweep is too short to see the bound the links go at: %d bounds", bounds)
	}
}
