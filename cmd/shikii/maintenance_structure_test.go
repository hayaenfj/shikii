package main

import (
	"fmt"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// The reflection query offers an article that does not fit the wiki's topics with the reasons and what fixes them (the topics and the
// links that lead nowhere); a submit that records a review with no change settles those reasons, so the next query does not offer it.
func TestReflectQueryOffersTheStructureOfAnArticleAndASubmitSettlesIt(t *testing.T) {
	st, scope, h, lonely, _ := memoryEffectFixture(t)
	book := notebook.Book{Root: st.Dir, Scope: scope}
	topicPages := []string{}
	for i := 1; i <= 2; i++ {
		d := lonely
		d.ID, d.Title, d.Scene = "", fmt.Sprintf("Release step %d", i), "when releasing"
		r, err := book.Ingest(d)
		if err != nil {
			t.Fatal(err)
		}
		topicPages = append(topicPages, r.Page.ID)
	}
	for _, id := range topicPages { // the two articles that share a scene are reviewed, so the lonely one is what the query offers
		tasks, err := book.MaintenanceForPages([]string{id})
		if err != nil || len(tasks) != 1 {
			t.Fatal(tasks, err)
		}
		if _, err := book.Maintain(notebook.MaintenanceReview{PageID: id, Revision: tasks[0].Revision, Key: tasks[0].Key, Reason: "Read it; nothing to change."}); err != nil {
			t.Fatal(err)
		}
	}
	offered := func() map[string]any {
		q := reflectCall(t, h, map[string]any{"operation": "query"})
		tasks, _ := q["maintenance"].([]any)
		for _, x := range tasks {
			if m := x.(map[string]any); m["page_id"] == lonely.ID {
				return m
			}
		}
		return nil
	}
	task := offered()
	if task == nil {
		t.Fatal("the article alone in its scene is offered for review")
	}
	reasons, _ := task["reasons"].([]any)
	scenes, _ := task["scenes"].([]any)
	if len(reasons) < 2 || reasons[0] != "unreviewed" || reasons[1] != "scene-alone" || len(scenes) != 1 || fmt.Sprint(scenes[0]) != "map[count:2 scene:when releasing]" {
		t.Fatalf("it names scene-alone and the topic to file it under: %v", task)
	}
	result := reflectCall(t, h, map[string]any{"operation": "submit", "maintenance": []map[string]any{{"page_id": lonely.ID, "revision": task["revision"], "key": task["key"], "reason": "Read it; no topic says the same thing, so it stays."}}})
	receipts, _ := result["maintenance"].([]any)
	if len(receipts) != 1 || receipts[0].(map[string]any)["error"] != nil {
		t.Fatalf("the review is recorded: %v", result)
	}
	if again := offered(); again != nil {
		t.Fatalf("a review that changed nothing settles the reason: %v", again)
	}
}
