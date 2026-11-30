package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// firstPageFixture is a project whose wiki holds n articles that all name the rare word "zephyrquartz" and 3 that do not, and the book to
// read them with. The command line works in the project's folder.
func firstPageFixture(t *testing.T, n int) (notebook.Book, []string) {
	t.Helper()
	repo := gitRepo(t)
	root := hookEnv(t, nil, repo)
	t.Chdir(repo)
	book := notebook.Book{Root: root, Scope: feedbackScope(repo)}
	source, err := book.CaptureObserved(notebook.Observation{Kind: "test", Title: "Search fixture", Content: "Articles for the first page of a word search.", Reference: "fixture", Version: "v1", ObservedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for i := 1; i <= n+3; i++ {
		title, lesson := fmt.Sprintf("Zephyrquartz rule %02d", i), fmt.Sprintf("Zephyrquartz keeps item %02d.", i)
		if i > n {
			title, lesson = fmt.Sprintf("Other rule %02d", i), fmt.Sprintf("Something else %02d.", i)
		}
		body := lesson + " Background of the rule."
		res, err := book.Ingest(notebook.Draft{Sources: []string{source.ID}, Title: title, Lesson: lesson, AppliesTo: "applies to " + title, Kind: "rule", Scene: "when testing", Body: &body})
		if err != nil {
			t.Fatal(err)
		}
		if i <= n {
			ids = append(ids, res.Page.ID)
		}
	}
	return book, ids
}

type wikiSearchReply struct {
	Lessons []struct {
		ID string `json:"id"`
	} `json:"lessons"`
	Search struct {
		Total      int `json:"total"`
		Candidates []struct {
			ID        string `json:"id"`
			Title     string `json:"title"`
			AppliesTo string `json:"applies_to"`
		} `json:"candidates"`
	} `json:"search"`
	NextCursor string `json:"next_cursor"`
}

func wikiSearchViaCLI(t *testing.T, args ...string) wikiSearchReply {
	t.Helper()
	text := capture(t, func() error { return cmdWiki(append([]string{"query"}, args...)) })
	var reply wikiSearchReply
	if err := json.Unmarshal([]byte(text), &reply); err != nil {
		t.Fatalf("a wiki query answers with JSON: %v\n%s", err, text)
	}
	return reply
}

// A word search answers with its first 20 candidates, how many articles it found and the cursor that reads on; the cursor gives the rest
// in order, whole, and the reply of a search with 20 hits or fewer is as it was.
func TestAWordSearchAnswersWithTheFirstCandidatesAndAnAccountOfTheRest(t *testing.T) {
	book, ids := firstPageFixture(t, 50)
	first := wikiSearchViaCLI(t, "zephyrquartz")
	if first.Search.Total != 50 || len(first.Search.Candidates) != 20 {
		t.Fatalf("the first page names 20 of the 50 articles found: total %d, %d candidates", first.Search.Total, len(first.Search.Candidates))
	}
	if first.NextCursor == "" {
		t.Fatal("the first page holds the cursor that reads on")
	}
	if len(first.Lessons) != 2 {
		t.Errorf("the two best articles still come whole: %d", len(first.Lessons))
	}
	got := []string{}
	for _, c := range first.Search.Candidates {
		got = append(got, c.ID)
	}
	rest := wikiSearchViaCLI(t, "zephyrquartz", "continue:"+first.NextCursor)
	if rest.Search.Total != 50 || len(rest.Search.Candidates) != 30 || rest.NextCursor != "" {
		t.Fatalf("the cursor gives the other 30 at once: total %d, %d candidates, next %q", rest.Search.Total, len(rest.Search.Candidates), rest.NextCursor)
	}
	for _, c := range rest.Search.Candidates {
		got = append(got, c.ID)
	}
	seen := map[string]bool{}
	for _, id := range got {
		if seen[id] {
			t.Errorf("an article comes twice: %s", id)
		}
		seen[id] = true
	}
	for _, id := range ids {
		if !seen[id] {
			t.Errorf("article %s is in neither page", id)
		}
	}
	// the same search over MCP and HTTP (the entry they share) answers the same first page
	v, err := improvementCall(t, book, map[string]any{"operation": "query", "query": "zephyrquartz"})
	if err != nil {
		t.Fatal(err)
	}
	if view := loopObject(t, v); len(view["search"].(map[string]any)["candidates"].([]any)) != 20 || view["next_cursor"] == "" {
		t.Errorf("the entry of MCP and HTTP answers the same first page: %v", view["search"])
	}
}

// Negative examples, which hold before and after: a search that finds 20 or fewer, a read of one article, a read of sources and the search
// a preparation makes are not cut.
func TestTheFirstPageCutLeavesEveryOtherReadAsItWas(t *testing.T) {
	book, ids := firstPageFixture(t, 50)
	small := wikiSearchViaCLI(t, "other")
	if small.Search.Total != 3 || len(small.Search.Candidates) != 3 || small.NextCursor != "" {
		t.Errorf("a search with 3 hits answers with all of them and no cursor: %+v", small.Search)
	}
	text := capture(t, func() error { return cmdWiki([]string{"query", "lesson:" + ids[0]}) })
	if strings.Contains(text, `"search"`) || !strings.Contains(text, ids[0]) {
		t.Errorf("a read of one article is as it was: %.200s", text)
	}
	// the preparation's own search keeps its page: as many candidates as the page of the notebook gives
	raw, err := book.QueryPage("zephyrquartz", "")
	if err != nil || len(raw.Search.Candidates) != 50 {
		t.Fatalf("the notebook's page holds all 50 candidates: %v", err)
	}
	prepared, err := workCall(t, book, "prepare", map[string]any{"query": "zephyrquartz", "request": "Check the zephyrquartz rules."})
	if err != nil {
		t.Fatal(err)
	}
	search := prepared["knowledge_context"].(map[string]any)["search"].(map[string]any)
	if search["total"] != float64(50) || len(search["candidates"].([]any)) != 50 {
		t.Errorf("a preparation's search is not cut to 20: total %v, %d candidates", search["total"], len(search["candidates"].([]any)))
	}
}
