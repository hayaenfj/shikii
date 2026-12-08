package notebook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// articleSaying saves an article with its own body and lesson through Ingest, the way an agent does.
func articleSaying(t *testing.T, b Book, source, title, lesson, body string, related ...string) Page {
	t.Helper()
	d := draft(source, title)
	d.Kind, d.Scene, d.Related, d.Lesson, d.Body = "rule", "when testing", related, lesson, &body
	r, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	return *r.Page
}

// relatedGoneOf is what the wiki says of the one article that links to a target that was changed after everything was reviewed.
func relatedGoneOf(t *testing.T, b Book, linking Page) []GoneLink {
	t.Helper()
	tasks, err := b.Maintenance()
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		if task.PageID == linking.ID {
			return task.RelatedGone
		}
	}
	t.Fatalf("the article that links to the changed article is offered: %+v", tasks)
	return nil
}

// A link that leads nowhere is listed with what the other end is now, so a reviewer need not query it to know whether to follow a
// replacement or to drop the link.
func TestRelatedGoneSaysWhatEachLinkIsNow(t *testing.T) {
	cases := map[string]func(t *testing.T, b Book, src string, target Page) GoneLink{
		"withdrawn": func(t *testing.T, b Book, src string, target Page) GoneLink {
			withdraw(t, b, src, target)
			return GoneLink{ID: target.ID, Status: "withdrawn", Title: target.Title}
		},
		"deleted": func(t *testing.T, b Book, src string, target Page) GoneLink {
			if _, _, err := b.Manage(Change{ID: target.ID, Revision: target.Revision, Action: "delete"}); err != nil {
				t.Fatal(err)
			}
			return GoneLink{ID: target.ID, Status: "deleted", Title: target.Title}
		},
		"replaced": func(t *testing.T, b Book, src string, target Page) GoneLink {
			replacement := replace(t, b, src, target, "when testing")
			return GoneLink{ID: target.ID, Status: "replaced", Title: target.Title, ReplacedBy: replacement.ID}
		},
		"missing": func(t *testing.T, b Book, src string, target Page) GoneLink {
			dir, err := b.directory(false, "pages")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(dir, target.ID+".md")); err != nil {
				t.Fatal(err)
			}
			return GoneLink{ID: target.ID, Status: "missing"}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			b, src := structureWiki(t)
			target := structureArticle(t, b, src, "Link target", "rule", "when testing")
			linking := structureArticle(t, b, src, "Links to the target", "rule", "when testing", target.ID)
			settle(t, b)
			want := change(t, b, src, target)
			got := relatedGoneOf(t, b, linking)
			if len(got) != 1 || got[0] != want {
				t.Fatalf("the link says what its other end is now: %+v, want %+v", got, want)
			}
			task := MaintenanceTask{RelatedGone: got}
			data, _ := json.Marshal(task)
			var shown struct {
				Gone []map[string]any `json:"related_gone"`
			}
			if err := json.Unmarshal(data, &shown); err != nil || len(shown.Gone) != 1 {
				t.Fatalf("related_gone is a list of objects: %s", data)
			}
			for _, field := range []string{"title", "replaced_by"} {
				_, has := shown.Gone[0][field]
				wantField := field == "title" && want.Title != "" || field == "replaced_by" && want.ReplacedBy != ""
				if has != wantField {
					t.Fatalf("%s is shown only when it is known: %s", field, data)
				}
			}
			if shown.Gone[0]["id"] != target.ID || shown.Gone[0]["status"] != want.Status {
				t.Fatalf("id and status are always shown: %s", data)
			}
		})
	}
}

// replaced_by is where the link can point now: the live article that replaced the other end, or the live article that replaced that
// one in turn. When no live article took its place there is none, and the link has to go: naming an article that is itself withdrawn or
// replaced would send the review to link a dead end again.
func TestRelatedGoneNamesTheLiveArticleThatTookThePlaceOrNone(t *testing.T) {
	cases := map[string]struct {
		change func(t *testing.T, b Book, src string, target Page) (replacedBy string)
	}{
		"the replacement was withdrawn": {func(t *testing.T, b Book, src string, target Page) string {
			withdraw(t, b, src, replace(t, b, src, target, "when testing"))
			return ""
		}},
		"the replacement was replaced in turn": {func(t *testing.T, b Book, src string, target Page) string {
			second := replace(t, b, src, replace(t, b, src, target, "when testing"), "when testing")
			return second.ID
		}},
		"the replacement was replaced twice": {func(t *testing.T, b Book, src string, target Page) string {
			third := replace(t, b, src, replace(t, b, src, replace(t, b, src, target, "when testing"), "when testing"), "when testing")
			return third.ID
		}},
		"the last replacement was withdrawn": {func(t *testing.T, b Book, src string, target Page) string {
			withdraw(t, b, src, replace(t, b, src, replace(t, b, src, target, "when testing"), "when testing"))
			return ""
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			b, src := structureWiki(t)
			target := structureArticle(t, b, src, "Link target", "rule", "when testing")
			linking := structureArticle(t, b, src, "Links to the target", "rule", "when testing", target.ID)
			settle(t, b)
			want := c.change(t, b, src, target)
			got := relatedGoneOf(t, b, linking)
			if len(got) != 1 || got[0] != (GoneLink{ID: target.ID, Status: "replaced", Title: target.Title, ReplacedBy: want}) {
				t.Fatalf("the link is to an article that was replaced, and replaced_by is %q: %+v", want, got)
			}
		})
	}
}

// Replacements that go round in a circle (a wiki written by hand can hold them; a save refuses them) end the search, and name none.
func TestGoneLinkOfStopsWhenReplacementsGoRoundInACircle(t *testing.T) {
	a, bb, c := "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "cccccccccccccccc"
	stored := map[string]Page{a: {ID: a, Replaces: []string{c}}, bb: {ID: bb, Replaces: []string{a}}, c: {ID: c, Replaces: []string{bb}}}
	retired := map[string]bool{a: true, bb: true, c: true}
	link, gone := goneLinkOf(a, stored, map[string]Page{}, retired)
	if !gone || link.Status != "replaced" || link.ReplacedBy != "" {
		t.Fatalf("no live article in the circle: %+v", link)
	}
	live := "dddddddddddddddd"
	stored[live] = Page{ID: live, Replaces: []string{c}}
	link, _ = goneLinkOf(a, stored, map[string]Page{live: stored[live]}, retired)
	if link.ReplacedBy != live {
		t.Fatalf("the live article that took the place of the circle is found: %+v", link)
	}
}

func TestAnArticleThatNamesAnotherIsAskedToLinkIt(t *testing.T) {
	named := func(t *testing.T, b Book, src string) (Page, Page) {
		target := structureArticle(t, b, src, "Moved section", "rule", "when testing")
		return target, articleSaying(t, b, src, "Short article", "Check it.", "The rest of this moved to lesson:"+target.ID+" and reads better there.")
	}
	t.Run("the text names an article that its related does not hold", func(t *testing.T) {
		b, src := structureWiki(t)
		target, short := named(t, b, src)
		task, ok := taskOf(t, b, short)
		if !ok || !slices.Equal(task.Reasons, []string{"unreviewed", "related-missing", "unlinked"}) {
			t.Fatalf("the article is asked to link what it names: %+v", task)
		}
		if !slices.Equal(task.RelatedMissing, []MentionedArticle{{ID: target.ID, Title: target.Title}}) || task.Scenes != nil || task.RelatedGone != nil {
			t.Fatalf("the task lists the article it names, with its title: %+v", task)
		}
		data, _ := json.Marshal(task)
		if !strings.Contains(string(data), `"related_missing":[{"id":"`+target.ID+`","title":"Moved section"}]`) {
			t.Fatalf("related_missing is a list of {id,title}: %s", data)
		}
		// the same reason in the memory upgrade, which hands out the same task of the article
		u, err := b.MemoryUpgrade()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, up := range u.Tasks {
			if up.PageID == short.ID {
				found = true
				if !slices.Contains(up.Reasons, "related-missing") || len(up.RelatedMissing) != 1 {
					t.Fatalf("the upgrade names it too: %+v", up)
				}
			}
		}
		if !found {
			t.Fatal("the article is in the upgrade's batch")
		}
	})
	t.Run("a link to it settles the reason, and a review of the reason settles it once", func(t *testing.T) {
		b, src := structureWiki(t)
		target, short := named(t, b, src)
		related := []string{target.ID}
		if _, err := b.Patch(Patch{ID: short.ID, Revision: short.Revision, Sources: []string{src}, ChangeReason: "links the article it names", Related: &related}); err != nil {
			t.Fatal(err)
		}
		task, ok := taskOf(t, b, currentOf(t, b, short.ID))
		if !ok || slices.Contains(task.Reasons, "related-missing") || task.RelatedMissing != nil {
			t.Fatalf("an article that links what it names has no such reason: %+v", task)
		}
		b2, src2 := structureWiki(t)
		_, short2 := named(t, b2, src2)
		settle(t, b2)
		extra := structureArticle(t, b2, src2, "Another moved section", "rule", "when testing")
		body := "More moved to lesson:" + extra.ID + "."
		if _, err := b2.Patch(Patch{ID: short2.ID, Revision: currentOf(t, b2, short2.ID).Revision, Sources: []string{src2}, ChangeReason: "names one more", Edits: []TextEdit{{Field: "body", Before: "reads better there.", After: "reads better there. " + body}}}); err != nil {
			t.Fatal(err)
		}
		task, ok = taskOf(t, b2, currentOf(t, b2, short2.ID))
		if !ok || !slices.Contains(task.Reasons, "page-or-related-changed") {
			t.Fatalf("it is here for its edit: %+v", task)
		}
		reviewNoChange(t, b2, task)
		if again, ok := taskOf(t, b2, currentOf(t, b2, short2.ID)); ok {
			t.Fatalf("a review settles the reason, though the text names one more article: %+v", again)
		}
	})
	t.Run("an article whose review from before this reason existed comes back once", func(t *testing.T) {
		b, src := structureWiki(t)
		_, short := named(t, b, src)
		settle(t, b)
		dir, _ := b.directory(false, "pages")
		path := filepath.Join(dir, ".maintenance.json")
		data, _ := os.ReadFile(path)
		var records map[string]map[string]any
		_ = json.Unmarshal(data, &records)
		structure := stringsOf(records[short.ID]["structure"])
		if !slices.Contains(structure, "related-missing") {
			t.Fatalf("a review remembers the reason it settled: %v", records[short.ID])
		}
		records[short.ID]["structure"] = []string{}
		data, _ = json.Marshal(records)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		task, ok := taskOf(t, b, short)
		if !ok || task.Reasons[0] != "related-missing" {
			t.Fatalf("a review that lacks the reason is asked again for it: %+v", task)
		}
	})
}

// What counts as naming an article: lesson:<id> of a live article in the body or the lesson, with or without @revision, once.
func TestWhatCountsAsNamingAnArticle(t *testing.T) {
	b, src := structureWiki(t)
	live := structureArticle(t, b, src, "Live target", "rule", "when testing")
	other := structureArticle(t, b, src, "Other live target", "rule", "when testing")
	withdrawnTarget := structureArticle(t, b, src, "Withdrawn target", "rule", "when testing")
	deletedTarget := structureArticle(t, b, src, "Deleted target", "rule", "when testing")
	replacedTarget := structureArticle(t, b, src, "Replaced target", "rule", "when testing")
	replace(t, b, src, replacedTarget, "when testing")
	withdraw(t, b, src, withdrawnTarget)
	if _, _, err := b.Manage(Change{ID: deletedTarget.ID, Revision: deletedTarget.Revision, Action: "delete"}); err != nil {
		t.Fatal(err)
	}
	asks := func(title, lesson, body string, related ...string) []string {
		p := articleSaying(t, b, src, title, lesson, body, related...)
		task, ok := taskOf(t, b, p)
		if !ok {
			t.Fatalf("%s is offered", title)
		}
		ids := []string{}
		for _, m := range task.RelatedMissing {
			ids = append(ids, m.ID)
		}
		if slices.Contains(task.Reasons, "related-missing") != (len(ids) > 0) {
			t.Fatalf("%s: the reason is there exactly when an article is listed: %+v", title, task)
		}
		return ids
	}
	if got := asks("Names with a revision", "Check it.", "See lesson:"+live.ID+"@"+live.Revision+"."); !slices.Equal(got, []string{live.ID}) {
		t.Fatalf("lesson:<id>@<revision> names the article: %v", got)
	}
	if got := asks("Names in the lesson", "Read lesson:"+live.ID+" first.", "Nothing here."); !slices.Equal(got, []string{live.ID}) {
		t.Fatalf("the lesson names it too: %v", got)
	}
	if got := asks("Names twice and two", "Check it.", "lesson:"+live.ID+" and lesson:"+other.ID+" and lesson:"+live.ID+" again."); !slices.Equal(got, []string{live.ID, other.ID}) {
		t.Fatalf("each article once, in the order of the text: %v", got)
	}
	if got := asks("Links what it names", "Check it.", "See lesson:"+live.ID+".", live.ID); got != nil && len(got) != 0 {
		t.Fatalf("an article whose related holds it is not asked: %v", got)
	}
	if got := asks("Names what is not live", "Check it.", strings.Join([]string{"lesson:" + withdrawnTarget.ID, "lesson:" + deletedTarget.ID, "lesson:" + replacedTarget.ID, "lesson:0123456789abcdef"}, " ")); len(got) != 0 {
		t.Fatalf("a withdrawn, deleted, replaced or unknown article is not asked for: %v", got)
	}
	if got := asks("Names what is not an id", "Check it.", "Read lesson:<id>, lesson:"+live.ID+"0 and lesson:"+live.ID[:15]+" instead."); len(got) != 0 {
		t.Fatalf("a placeholder, a run of 17 hexadecimal digits and 15 of them are not an article: %v", got)
	}
	self := articleSaying(t, b, src, "Names itself", "Check it.", "")
	if _, err := b.Patch(Patch{ID: self.ID, Revision: self.Revision, Sources: []string{src}, ChangeReason: "names itself", Edits: []TextEdit{{Field: "body", After: "This is lesson:" + self.ID + "."}}}); err != nil {
		t.Fatal(err)
	}
	if task, ok := taskOf(t, b, currentOf(t, b, self.ID)); !ok || len(task.RelatedMissing) != 0 || slices.Contains(task.Reasons, "related-missing") {
		t.Fatalf("an article that names itself is not asked to link itself: %+v", task)
	}
}
