package notebook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// structureArticle saves one article through Ingest (the way an agent does) and returns it as saved.
func structureArticle(t *testing.T, b Book, source, title, kind, scene string, related ...string) Page {
	t.Helper()
	d := draft(source, title)
	d.Kind, d.Scene, d.Related = kind, scene, related
	r, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	return *r.Page
}

// structureWiki is a wiki with two topics: "when testing" (3 articles) and "when releasing" (2).
func structureWiki(t *testing.T) (b Book, source string) {
	t.Helper()
	return structureWikiAt(t, "/work/project")
}

// structureWikiAt is structureWiki for a project at scope (a folder that exists, when an article watches a file in it).
func structureWikiAt(t *testing.T, scope string) (b Book, source string) {
	t.Helper()
	b = Book{Root: t.TempDir(), Scope: scope}
	source = seed(t, b, 1)
	for i := 1; i <= 3; i++ {
		structureArticle(t, b, source, fmt.Sprintf("Testing rule %d", i), "rule", "when testing")
	}
	for i := 1; i <= 2; i++ {
		structureArticle(t, b, source, fmt.Sprintf("Release step %d", i), "howto", "when releasing")
	}
	return b, source
}

// taskOf is the task the preparation shows for one article (MaintenanceForPages), and whether it shows one.
func taskOf(t *testing.T, b Book, p Page) (MaintenanceTask, bool) {
	t.Helper()
	tasks, err := b.MaintenanceForPages([]string{p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) == 0 {
		return MaintenanceTask{}, false
	}
	return tasks[0], true
}

// reviewNoChange records the review of the article's current task: nothing changed.
func reviewNoChange(t *testing.T, b Book, task MaintenanceTask) {
	t.Helper()
	if _, err := b.Maintain(MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Read the article and its links; nothing to change."}); err != nil {
		t.Fatal(err)
	}
}

// settle reviews, with no change, every task the wiki offers until it offers none.
func settle(t *testing.T, b Book) {
	t.Helper()
	for round := 0; round < 40; round++ {
		tasks, err := b.Maintenance()
		if err != nil {
			t.Fatal(err)
		}
		if len(tasks) == 0 {
			return
		}
		for _, task := range tasks {
			reviewNoChange(t, b, task)
		}
	}
	t.Fatal("the reviews never settle")
}

func replace(t *testing.T, b Book, source string, old Page, scene string) Page {
	t.Helper()
	d := draft(source, "Replacement of "+old.Title)
	d.Scene, d.Replaces = scene, []string{old.ID}
	r, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	return *r.Page
}

func withdraw(t *testing.T, b Book, source string, p Page) {
	t.Helper()
	if _, _, err := b.Withdraw(Withdrawal{ID: p.ID, Revision: p.Revision, Sources: []string{source}, Reason: "the request was deleted"}); err != nil {
		t.Fatal(err)
	}
}

func TestMaintenanceNamesTheStructureOfAnArticleAndWhatFixesIt(t *testing.T) {
	b, src := structureWiki(t)
	lonely := structureArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	unfiled := structureArticle(t, b, src, "Unfiled rule", "rule", "when filing")
	if err := b.RewriteWithoutKindScene(unfiled.ID); err != nil {
		t.Fatal(err)
	}
	gone := structureArticle(t, b, src, "Old way", "rule", "when testing")
	linked := structureArticle(t, b, src, "Linked rule", "rule", "when testing", gone.ID)
	replace(t, b, src, gone, "when testing")
	topics := []SceneCount{{Scene: "when testing", Count: 5}, {Scene: "when releasing", Count: 2}} // the three, the linked article and the replacement of the old one

	task, ok := taskOf(t, b, lonely)
	if !ok || !slices.Contains(task.Reasons, "scene-alone") || slices.Contains(task.Reasons, "unclassified") || slices.Contains(task.Reasons, "related-gone") {
		t.Fatalf("an article alone in its scene is named scene-alone: %+v", task)
	}
	if !slices.Equal(task.Reasons, []string{"unreviewed", "scene-alone", "unlinked", "summary-only"}) {
		t.Fatalf("the structural reason follows the reason the article is here for and comes before unlinked: %v", task.Reasons)
	}
	if !slices.Equal(task.Scenes, topics) || task.RelatedGone != nil {
		t.Fatalf("it carries the topics, most articles first, and no links: %+v", task)
	}

	task, ok = taskOf(t, b, unfiled)
	if !ok || !slices.Contains(task.Reasons, "unclassified") || slices.Contains(task.Reasons, "scene-alone") || !slices.Equal(task.Scenes, topics) {
		t.Fatalf("an article without a kind or a scene is named unclassified, with the topics: %+v", task)
	}

	task, ok = taskOf(t, b, linked)
	if !ok || !slices.Contains(task.Reasons, "related-gone") || !slices.Equal(goneIDs(task), []string{gone.ID}) || task.Scenes != nil {
		t.Fatalf("a link to a replaced article is named related-gone, with the id, and no topics are offered: %+v", task)
	}

	live, err := b.Live()
	if err != nil || len(live) == 0 {
		t.Fatal(live, err)
	}
	for _, p := range live {
		if p.ID == lonely.ID || p.ID == unfiled.ID || p.ID == linked.ID {
			continue
		}
		if task, ok := taskOf(t, b, p); !ok || len(task.structure) != 0 || task.Scenes != nil || task.RelatedGone != nil || slices.ContainsFunc(task.Reasons, func(r string) bool { return r == "scene-alone" || r == "unclassified" || r == "related-gone" }) {
			t.Fatalf("an article that shares its scene, has a kind and a scene and links to live articles gets no structural reason: %+v", task)
		}
	}
	if _, ok := taskOf(t, b, gone); ok {
		t.Fatal("a replaced article is not reviewed, so it carries no reason")
	}
}

func TestMaintenanceTaskShowsTheStructureAsJSON(t *testing.T) {
	b, src := structureWiki(t)
	lonely := structureArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	old := structureArticle(t, b, src, "Old way", "rule", "when testing")
	linked := structureArticle(t, b, src, "Linked rule", "rule", "when testing", old.ID)
	replace(t, b, src, old, "when testing")
	asMap := func(p Page) map[string]any {
		task, ok := taskOf(t, b, p)
		if !ok {
			t.Fatalf("%s is offered", p.Title)
		}
		data, err := json.Marshal(task)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := asMap(lonely)
	scenes, _ := m["scenes"].([]any)
	first, _ := scenes[0].(map[string]any)
	if len(scenes) != 2 || first["scene"] != "when testing" || first["count"] != float64(5) || m["related_gone"] != nil {
		t.Fatalf("scenes is a list of {scene,count} in lower case, and related_gone is not there when no link is gone: %v", m)
	}
	m = asMap(linked)
	gone, _ := m["related_gone"].([]any)
	link, _ := gone[0].(map[string]any)
	if len(gone) != 1 || link["id"] != old.ID || link["status"] != "replaced" || link["title"] != old.Title || link["replaced_by"] == nil || m["scenes"] != nil {
		t.Fatalf("related_gone lists {id,status,title,replaced_by} of the links that lead nowhere, and scenes is not there: %v", m)
	}
}

func TestSceneAloneNeedsATopicInTheWiki(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	a := structureArticle(t, b, src, "First", "rule", "when a")
	structureArticle(t, b, src, "Second", "rule", "when b")
	unfiled := structureArticle(t, b, src, "Third", "rule", "when c")
	if err := b.RewriteWithoutKindScene(unfiled.ID); err != nil {
		t.Fatal(err)
	}
	if task, ok := taskOf(t, b, a); !ok || slices.Contains(task.Reasons, "scene-alone") || task.Scenes != nil {
		t.Fatalf("with no scene that two articles share, no article is called alone: %+v", task)
	}
	if task, ok := taskOf(t, b, unfiled); !ok || !slices.Contains(task.Reasons, "unclassified") || task.Scenes != nil {
		t.Fatalf("unclassified does not wait for a topic, and there are no topics to offer: %+v", task)
	}
	structureArticle(t, b, src, "Fourth", "howto", "when b")
	if task, ok := taskOf(t, b, a); !ok || !slices.Contains(task.Reasons, "scene-alone") || !slices.Equal(task.Scenes, []SceneCount{{Scene: "when b", Count: 2}}) {
		t.Fatalf("once two articles share a scene, the article that is alone is named: %+v", task)
	}
}

func TestMaintenanceStructureCountsOnlyLiveArticles(t *testing.T) {
	t.Run("a companion that is withdrawn or replaced does not count", func(t *testing.T) {
		b, src := structureWiki(t)
		withdrawnPair := structureArticle(t, b, src, "Pair A", "rule", "when withdrawn")
		withdrawnCompanion := structureArticle(t, b, src, "Pair B", "rule", "when withdrawn")
		replacedPair := structureArticle(t, b, src, "Pair C", "rule", "when replaced")
		replacedCompanion := structureArticle(t, b, src, "Pair D", "rule", "when replaced")
		for _, p := range []Page{withdrawnPair, replacedPair} {
			if task, ok := taskOf(t, b, p); !ok || slices.Contains(task.Reasons, "scene-alone") {
				t.Fatalf("an article with a live companion is not alone: %+v", task)
			}
		}
		withdraw(t, b, src, withdrawnCompanion)
		replace(t, b, src, replacedCompanion, "when testing")
		for name, p := range map[string]Page{"withdrawn": withdrawnPair, "replaced": replacedPair} {
			if task, ok := taskOf(t, b, p); !ok || !slices.Contains(task.Reasons, "scene-alone") {
				t.Fatalf("the only live article of its scene is alone when its companion is %s: %+v", name, task)
			}
		}
	})
	t.Run("a companion whose source is gone does not count", func(t *testing.T) {
		b, src := structureWiki(t)
		lostSource := seed(t, b, 2)
		pair := structureArticle(t, b, src, "Pair E", "rule", "when broken")
		structureArticle(t, b, lostSource, "Pair F", "rule", "when broken")
		settle(t, b)
		removeSource(t, b, lostSource)
		tasks, err := b.Maintenance()
		if err != nil || len(tasks) != 1 || tasks[0].PageID != pair.ID || tasks[0].Reasons[0] != "scene-alone" {
			t.Fatalf("the article of the pair that is still live is alone: %+v %v", tasks, err)
		}
	})
	t.Run("a link to an article that is withdrawn or replaced is gone, a link to a live article is not", func(t *testing.T) {
		b, src := structureWiki(t)
		toWithdrawn := structureArticle(t, b, src, "Link target withdrawn", "rule", "when testing")
		toReplaced := structureArticle(t, b, src, "Link target replaced", "rule", "when testing")
		toLive := structureArticle(t, b, src, "Link target live", "rule", "when testing")
		fromLive := structureArticle(t, b, src, "Links to live", "rule", "when testing", toLive.ID)
		fromWithdrawn := structureArticle(t, b, src, "Links to withdrawn", "rule", "when testing", toWithdrawn.ID)
		fromReplaced := structureArticle(t, b, src, "Links to replaced", "rule", "when testing", toReplaced.ID)
		fromSome := structureArticle(t, b, src, "Links to some", "rule", "when testing", toLive.ID, toWithdrawn.ID, toReplaced.ID)
		withdraw(t, b, src, toWithdrawn)
		replace(t, b, src, toReplaced, "when testing")
		if task, ok := taskOf(t, b, fromLive); !ok || slices.Contains(task.Reasons, "related-gone") || task.RelatedGone != nil {
			t.Fatalf("links to live articles only: no related-gone: %+v", task)
		}
		for name, c := range map[string]struct {
			from Page
			gone []string
		}{"withdrawn": {fromWithdrawn, []string{toWithdrawn.ID}}, "replaced": {fromReplaced, []string{toReplaced.ID}}, "some": {fromSome, []string{toWithdrawn.ID, toReplaced.ID}}} {
			task, ok := taskOf(t, b, c.from)
			got := goneIDs(task)
			slices.Sort(got)
			slices.Sort(c.gone)
			if !ok || !slices.Contains(task.Reasons, "related-gone") || !slices.Equal(got, c.gone) {
				t.Fatalf("a link to an article that is %s is gone (%v): %+v", name, c.gone, task)
			}
		}
		if _, ok := taskOf(t, b, toWithdrawn); ok {
			t.Fatal("an article that is withdrawn is not reviewed, so it carries no structural reason")
		}
	})
	t.Run("a link to an article whose source is only broken is not gone", func(t *testing.T) {
		// The article is not withdrawn, deleted or replaced: restoring its source brings it back, and until then the review of the
		// article that links to it is refused for the source (MaintenanceForPages). Naming the link gone would send the agent to
		// remove a link that is fine, and to a review that cannot be recorded.
		b, src := structureWiki(t)
		lostSource := seed(t, b, 2)
		target := structureArticle(t, b, lostSource, "Link target lost", "rule", "when testing")
		linking := structureArticle(t, b, src, "Links to lost", "rule", "when testing", target.ID)
		settle(t, b)
		removeSource(t, b, lostSource)
		tasks, err := b.Maintenance()
		if err != nil || len(tasks) != 1 || tasks[0].PageID != linking.ID || slices.Contains(tasks[0].Reasons, "related-gone") || tasks[0].RelatedGone != nil {
			t.Fatalf("the link to an article whose source is broken is not related-gone: %+v %v", tasks, err)
		}
		if _, err := b.MaintenanceForPages([]string{linking.ID}); err == nil || !strings.Contains(err.Error(), "sources") {
			t.Fatalf("the review is still refused, for the source the agent has to restore: %v", err)
		}
	})
	t.Run("a link to an article that is missing from the wiki is gone, and removing the link makes the review recordable", func(t *testing.T) {
		b, src := structureWiki(t)
		target := structureArticle(t, b, src, "Link target missing", "rule", "when testing")
		linking := structureArticle(t, b, src, "Links to missing", "rule", "when testing", target.ID)
		settle(t, b)
		dir, err := b.directory(false, "pages")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(dir, target.ID+".md")); err != nil {
			t.Fatal(err)
		}
		tasks, err := b.Maintenance()
		if err != nil || len(tasks) != 1 || tasks[0].PageID != linking.ID || !slices.Contains(tasks[0].Reasons, "related-gone") || !slices.Equal(goneIDs(tasks[0]), []string{target.ID}) {
			t.Fatalf("the link to an article that is not in the wiki is related-gone: %+v %v", tasks, err)
		}
		if _, err := b.MaintenanceForPages([]string{linking.ID}); err == nil || !strings.Contains(err.Error(), "is missing") {
			t.Fatalf("the review is refused while the link leads to a page that is not there: %v", err)
		}
		// the agent removes the link first (wiki patch with related), and then the review can be recorded
		none := []string{}
		if _, err := b.Patch(Patch{ID: linking.ID, Revision: linking.Revision, Sources: []string{src}, ChangeReason: "the linked article is gone", Related: &none}); err != nil {
			t.Fatal(err)
		}
		task, ok := taskOf(t, b, linking)
		if !ok || slices.Contains(task.Reasons, "related-gone") {
			t.Fatalf("after the link is removed the article is offered without related-gone: %+v", task)
		}
		reviewNoChange(t, b, task)
	})
}

// goneIDs are the ids of the links of a task that lead nowhere, in the order the task lists them.
func goneIDs(task MaintenanceTask) []string {
	var ids []string
	for _, g := range task.RelatedGone {
		ids = append(ids, g.ID)
	}
	return ids
}

func removeSource(t *testing.T, b Book, id string) {
	t.Helper()
	sources, err := b.directory(false, "sources")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(sources, id+".json")); err != nil {
		t.Fatal(err)
	}
}

func TestMaintenanceNamesAtMostTwelveTopicsMostArticlesFirst(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := seed(t, b, 1)
	for i := 0; i < 13; i++ {
		for j := 0; j < 2; j++ {
			structureArticle(t, b, src, fmt.Sprintf("Topic %02d article %d", i, j), "rule", fmt.Sprintf("when topic %02d", i))
		}
	}
	structureArticle(t, b, src, "Topic 13 extra", "rule", "when topic 05")
	lonely := structureArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	task, ok := taskOf(t, b, lonely)
	if !ok || len(task.Scenes) != 12 || task.Scenes[0] != (SceneCount{Scene: "when topic 05", Count: 3}) || task.Scenes[1] != (SceneCount{Scene: "when topic 00", Count: 2}) || task.Scenes[11] != (SceneCount{Scene: "when topic 11", Count: 2}) || slices.ContainsFunc(task.Scenes, func(s SceneCount) bool { return s.Scene == "when topic 12" }) {
		t.Fatalf("the 12 topics with the most articles, the tie by the letters of the scene: %+v", task.Scenes)
	}
}

func TestAReviewedArticleComesBackOnceForANewStructuralReason(t *testing.T) {
	b, src := structureWiki(t)
	target := structureArticle(t, b, src, "Link target", "rule", "when testing")
	pairA := structureArticle(t, b, src, "Pair A", "rule", "when paired", target.ID)
	pairB := structureArticle(t, b, src, "Pair B", "rule", "when paired")
	settle(t, b)
	if task, ok := taskOf(t, b, pairA); ok {
		t.Fatalf("a reviewed article with nothing structural stays reviewed: %+v", task)
	}
	keys, err := b.MaintenanceKeys()
	if err != nil {
		t.Fatal(err)
	}
	reviewedKey := keys[pairA.ID].Key

	// its link target is replaced: nothing the key covers changed, but the link leads to an article that is not live
	replace(t, b, src, target, "when testing")
	task, ok := taskOf(t, b, pairA)
	if !ok || task.Reasons[0] != "related-gone" || task.Key != reviewedKey {
		t.Fatalf("a reviewed article whose link target was replaced comes back, for that reason first, with the key it was reviewed with: %+v", task)
	}
	reviewNoChange(t, b, task)
	if again, ok := taskOf(t, b, pairA); ok {
		t.Fatalf("a review that changed nothing settles the reason: %+v", again)
	}

	// its companion moves to another scene: another new reason, and the key is still the same
	d := draft(src, pairB.Title)
	d.ID, d.Scene = pairB.ID, "when moved"
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	task, ok = taskOf(t, b, pairA)
	if !ok || task.Reasons[0] != "scene-alone" || !slices.Contains(task.Reasons, "related-gone") || task.Key != reviewedKey {
		t.Fatalf("a reason that is new comes back once more, though another one was settled: %+v", task)
	}
	reviewNoChange(t, b, task)
	if again, ok := taskOf(t, b, pairA); ok {
		t.Fatalf("both are settled: %+v", again)
	}
	tasks, err := b.Maintenance()
	if err != nil || len(tasks) != 2 || tasks[0].PageID == pairA.ID || tasks[1].PageID == pairA.ID {
		t.Fatalf("the articles that were edited or are new wait, the settled one does not: %+v %v", tasks, err)
	}
}

func TestAWithdrawnLinkTargetBringsTheLinkingArticleBackOnceWithTheReason(t *testing.T) {
	b, src := structureWiki(t)
	target := structureArticle(t, b, src, "Link target", "rule", "when testing")
	linked := structureArticle(t, b, src, "Linked rule", "rule", "when testing", target.ID)
	settle(t, b)
	withdraw(t, b, src, target)
	task, ok := taskOf(t, b, linked)
	if !ok || task.Reasons[0] != "page-or-related-changed" || !slices.Contains(task.Reasons, "related-gone") || !slices.Equal(goneIDs(task), []string{target.ID}) {
		t.Fatalf("it is here because its related article changed, and the reason that its link is gone is added: %+v", task)
	}
	reviewNoChange(t, b, task)
	if again, ok := taskOf(t, b, linked); ok {
		t.Fatalf("settled: %+v", again)
	}
	if _, ok := taskOf(t, b, target); ok {
		t.Fatal("the withdrawn article itself is not in the batch")
	}
}

// A record from before the structural reasons existed has no field for them, and reads as "remembers nothing": an article that has a
// structural reason comes back once, an article that has none stays reviewed. The old fields of the record are kept as they were.
func TestARecordFromBeforeTheStructuralReasonsReadsAsRemembersNothing(t *testing.T) {
	b, src := structureWiki(t)
	lonely := structureArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	settle(t, b)
	dir, err := b.directory(false, "pages")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".maintenance.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]map[string]any
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stringsOf(records[lonely.ID]["structure"]), []string{"scene-alone"}) {
		t.Fatalf("a review remembers the structural reasons it was made with: %v", records[lonely.ID])
	}
	for _, field := range []string{"page_id", "revision", "key", "reason", "at", "content_key", "basis_key"} {
		if _, ok := records[lonely.ID][field]; !ok {
			t.Fatalf("the fields of the record from before are kept: %s missing in %v", field, records[lonely.ID])
		}
	}
	for _, record := range records {
		delete(record, "structure")
	}
	data, _ = json.Marshal(records)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	tasks, err := b.Maintenance()
	if err != nil || len(tasks) != 1 || tasks[0].PageID != lonely.ID || tasks[0].Reasons[0] != "scene-alone" {
		t.Fatalf("the article with a structural reason comes back once, and no other article does: %+v %v", tasks, err)
	}
	reviewNoChange(t, b, tasks[0])
	if tasks, err := b.Maintenance(); err != nil || len(tasks) != 0 {
		t.Fatalf("it is remembered now: %+v %v", tasks, err)
	}
}

func stringsOf(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

// The structural reasons are not part of the key: a review that was recorded before them is the review of the same key afterwards.
func TestStructuralReasonsAreNotPartOfTheKey(t *testing.T) {
	b, src := structureWiki(t)
	lonely := structureArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	plain := structureArticle(t, b, src, "Another testing rule", "rule", "when testing")
	for _, p := range []Page{lonely, plain} {
		task, ok := taskOf(t, b, p)
		if !ok {
			t.Fatal("unreviewed articles are offered")
		}
		raw, _ := json.Marshal(struct {
			Revision     string
			Dependencies map[string]string
		}{task.Revision, task.Dependencies})
		if want := digest(raw)[:16]; task.Key != want {
			t.Fatalf("%s: the key is still made of the revision and the revisions of the related articles alone: %s, want %s (reasons %v)", p.Title, task.Key, want, task.Reasons)
		}
	}
	// a review recorded for an article that has no structural reason stays the review of the article, with no field for the reasons
	settle(t, b)
	dir, _ := b.directory(false, "pages")
	data, _ := os.ReadFile(filepath.Join(dir, ".maintenance.json"))
	var records map[string]map[string]any
	_ = json.Unmarshal(data, &records)
	if _, has := records[plain.ID]["structure"]; has {
		t.Fatalf("no reason to remember: no field: %v", records[plain.ID])
	}
	if tasks, err := b.Maintenance(); err != nil || len(tasks) != 0 {
		t.Fatalf("an article with no structural reason and a review of its key stays reviewed: %+v %v", tasks, err)
	}
}

// The batch stays at two and the order stays: an article that is only here for a structural reason comes after the ones that are
// changed or unreviewed, however many of them there are.
func TestStructuralReturnsWaitBehindTheOtherReasonsAndKeepTheLimitOfTwo(t *testing.T) {
	b, src := structureWiki(t)
	pairA := structureArticle(t, b, src, "Pair A", "rule", "when paired")
	pairB := structureArticle(t, b, src, "Pair B", "rule", "when paired")
	changing := structureArticle(t, b, src, "Changing rule", "rule", "when testing")
	settle(t, b)
	d := draft(src, pairB.Title)
	d.ID, d.Scene = pairB.ID, "when moved" // pair B changed, and pair A is alone now
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	d = draft(src, changing.Title)
	d.ID, d.Lesson, d.ChangeReason = changing.ID, d.Lesson+" Checked again.", "The inspected result changes applicability."
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	fresh := structureArticle(t, b, src, "Fresh rule", "rule", "when testing")
	idsOf := func(tasks []MaintenanceTask) []string {
		ids := []string{}
		for _, task := range tasks {
			ids = append(ids, task.PageID)
		}
		slices.Sort(ids)
		return ids
	}
	tasks, err := b.Maintenance()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{pairB.ID, changing.ID}
	slices.Sort(want)
	if !slices.Equal(idsOf(tasks), want) || tasks[0].Reasons[0] != "page-or-related-changed" || tasks[1].Reasons[0] != "page-or-related-changed" {
		t.Fatalf("the two changed articles come first, and the batch stays at two: %+v", tasks)
	}
	for _, task := range tasks {
		reviewNoChange(t, b, task)
	}
	tasks, err = b.Maintenance()
	if err != nil || len(tasks) != 2 || tasks[0].PageID != fresh.ID || tasks[1].PageID != pairA.ID || tasks[1].Reasons[0] != "scene-alone" {
		t.Fatalf("then the unreviewed article, then the one that is here for being alone: %+v %v", tasks, err)
	}
	for _, task := range tasks {
		reviewNoChange(t, b, task)
	}
	if tasks, err = b.Maintenance(); err != nil || len(tasks) != 0 {
		t.Fatalf("nothing is left: %+v %v", tasks, err)
	}
}

// A review of the same key with the same reason text is a retry and writes nothing, unless it has a structural reason to remember.
func TestARetryOfTheSameReviewStillRemembersAStructuralReason(t *testing.T) {
	b, src := structureWiki(t)
	pairA := structureArticle(t, b, src, "Pair A", "rule", "when paired")
	pairB := structureArticle(t, b, src, "Pair B", "rule", "when paired")
	settle(t, b)
	d := draft(src, pairB.Title)
	d.ID, d.Scene = pairB.ID, "when moved"
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	task, ok := taskOf(t, b, pairA)
	if !ok {
		t.Fatal("it comes back for being alone")
	}
	reviewNoChange(t, b, task) // the same reason text as the review in settle
	if again, ok := taskOf(t, b, pairA); ok {
		t.Fatalf("the review is recorded, though it has the key and the text of the review before: %+v", again)
	}
	if !strings.Contains(task.Reasons[0], "scene-alone") {
		t.Fatal(task.Reasons)
	}
}

// The memory upgrade (shikii nap) carries the same task of each article, so it names the structure of an article too.
func TestMemoryUpgradeTasksCarryTheStructureOfTheArticle(t *testing.T) {
	b, src := structureWiki(t)
	lonely := structureArticle(t, b, src, "Lonely rule", "rule", "when lonely")
	u, err := b.MemoryUpgrade()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, task := range u.Tasks {
		if task.PageID != lonely.ID {
			if slices.Contains(task.Reasons, "scene-alone") || task.Scenes != nil {
				t.Fatalf("an article that shares its scene is not named: %+v", task)
			}
			continue
		}
		found = true
		if !slices.Equal(task.Reasons, []string{"memory-upgrade", "scene-alone", "unlinked", "summary-only"}) || !slices.Equal(task.Scenes, []SceneCount{{Scene: "when testing", Count: 3}, {Scene: "when releasing", Count: 2}}) {
			t.Fatalf("the upgrade names the structure of the article and offers the topics: %+v", task)
		}
	}
	if !found {
		t.Fatalf("the article is in the batch: %+v", u.Tasks)
	}
}
