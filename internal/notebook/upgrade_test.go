package notebook

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMemoryUpgradeReviewsEveryExistingPageAndResumes(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	for i, title := range []string{"Old review rule", "Duplicate procedure", "Valid project knowledge"} {
		if _, err := b.Ingest(draft(seed(t, b, i+1), title)); err != nil {
			t.Fatal(err)
		}
	}
	u, err := b.MemoryUpgrade()
	if err != nil || u.Status != "upgrading" || u.Total != 3 || u.Reviewed != 0 || len(u.Tasks) != 3 {
		t.Fatal("all existing knowledge must enter the upgrade work (three pages fit one batch)", u, err)
	}
	if u.Message != "\u8a18\u61b6\u3092\u66f4\u65b0\u3057\u3066\u3044\u307e\u3059\u2026" {
		t.Fatal("the progress message the person sees must be Japanese", u.Message)
	}
	first := u.Tasks[0]
	if _, err := b.Maintain(MaintenanceReview{first.PageID, first.Revision, first.Key, "Checked current policy and original evidence; retained applicable knowledge."}); err != nil {
		t.Fatal(err)
	}
	resumed := Book{Root: b.Root, Scope: b.Scope}
	u, err = resumed.MemoryUpgrade()
	if err != nil || u.Reviewed != 1 || len(u.Tasks) != 2 {
		t.Fatal("resume from durable progress: the two pages not reviewed remain", u, err)
	}
	for _, task := range u.Tasks {
		if _, err := resumed.Maintain(MaintenanceReview{task.PageID, task.Revision, task.Key, "Reviewed the sources and current policy."}); err != nil {
			t.Fatal(err)
		}
	}
	u, err = resumed.MemoryUpgrade()
	if err != nil || u.Status != "complete" || u.Reviewed != 3 || len(u.Tasks) != 0 {
		t.Fatal("complete only after every target was reviewed", u, err)
	}
	if _, err := b.Ingest(draft(seed(t, b, 9), "New current-version knowledge")); err != nil {
		t.Fatal(err)
	}
	u, err = b.MemoryUpgrade()
	if err != nil || u.Status != "complete" || u.Total != 3 {
		t.Fatal("ordinary future writes must not restart the completed upgrade", u, err)
	}
}

func TestMemoryUpgradeRejectsStaleReviewsAndKeepsOriginalSources(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	source := seed(t, b, 1)
	d := draft(source, "Old review rule")
	p, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	u, err := b.MemoryUpgrade()
	if err != nil || len(u.Tasks) != 1 {
		t.Fatal(u, err)
	}
	old := u.Tasks[0]
	d.ID = p.Page.ID
	d.Lesson += " Updated conditions."
	if _, err = b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Maintain(MaintenanceReview{old.PageID, old.Revision, old.Key, "Old review."}); err == nil {
		t.Fatal("a stale review cannot complete an upgrade")
	}
	u, err = b.MemoryUpgrade()
	if err != nil || u.Reviewed != 0 || u.Tasks[0].Revision == old.Revision {
		t.Fatal("return the current revision", u, err)
	}
	v, err := b.ReadSources([]string{source})
	if err != nil || v == nil {
		t.Fatal("original evidence must remain available", err)
	}
	dir, err := b.directory(false, "pages")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, ".memory-upgrade-"+MemoryUpgradeEpoch+".json")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside.json"), file); err != nil {
		t.Fatal(err)
	}
	if _, err := b.MemoryUpgrade(); err == nil {
		t.Fatal("upgrade metadata must not follow a symlink")
	}
}

func TestMemoryUpgradeRetainsBlockedSourcesAndRechecksDependencies(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	first, err := b.Ingest(draft(seed(t, b, 1), "Current procedure"))
	if err != nil {
		t.Fatal(err)
	}
	d := draft(seed(t, b, 2), "Related conditions")
	d.Related = []string{first.Page.ID}
	second, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	u, err := b.MemoryUpgrade()
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range u.Tasks {
		if task.PageID == first.Page.ID {
			if _, err := b.Maintain(MaintenanceReview{task.PageID, task.Revision, task.Key, "Checked current and related evidence."}); err != nil {
				t.Fatal(err)
			}
		}
	}
	u, err = b.MemoryUpgrade()
	if err != nil || u.Reviewed != 1 {
		t.Fatal(u, err)
	}
	d.ID, d.Lesson = second.Page.ID, d.Lesson+" The prerequisite changed."
	if _, err := b.Ingest(d); err != nil {
		t.Fatal(err)
	}
	u, err = b.MemoryUpgrade()
	if err != nil || u.Reviewed != 0 {
		t.Fatal("changed dependencies invalidate an in-progress review", u, err)
	}
	sources, _ := b.directory(false, "sources")
	path := filepath.Join(sources, first.Page.Sources[0].ID+".json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	u, err = b.MemoryUpgrade()
	if err != nil || u.Status == "complete" || len(u.Blocked) != 1 {
		t.Fatal("an unavailable source cannot be silently discarded", u, err)
	}
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	u, err = b.MemoryUpgrade()
	if err != nil || len(u.Blocked) != 0 || len(u.Tasks) != 2 {
		t.Fatal("recover without changing the original source", u, err)
	}
}

// The completion message is shown to the person, so it is Japanese, with and without deleted targets.
func TestUpgradeCompletionMessageIsJapanese(t *testing.T) {
	if got := upgradeCompletionMessage(MemoryUpgrade{Reviewed: 2}); got != "\u8a18\u61b6\u306e\u66f4\u65b0\u304c\u5b8c\u4e86\u3057\u307e\u3057\u305f\u3002" {
		t.Fatal("completion without deleted targets must be Japanese:", got)
	}
	if got := upgradeCompletionMessage(MemoryUpgrade{Withdrawn: 1, Reviewed: 2}); got != "\u8a18\u61b6\u306e\u66f4\u65b0\u304c\u5b8c\u4e86\u3057\u307e\u3057\u305f\u3002\u524a\u9664\u306e\u5bfe\u8c61\u306b\u306a\u3063\u305f1\u4ef6\u3092\u9664\u304d\u30012\u4ef6\u3092\u898b\u76f4\u3057\u307e\u3057\u305f\u3002" {
		t.Fatal("completion with deleted targets must be Japanese:", got)
	}
}

// While the upgrade is still running, an article that was reviewed for it and has a structural reason its recorded review lacks is
// handed back too, after the articles that wait for the upgrade; the progress does not go back (it still counts as reviewed), and a
// review that is recorded settles the reason.
func TestRunningUpgradeHandsBackAReviewedArticleWithANewStructuralReasonAfterTheWaitingOnes(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	src := seed(t, b, 1)
	a := structureArticle(t, b, src, "Pair a", "rule", "when pairing")
	partner := structureArticle(t, b, src, "Pair b", "rule", "when pairing")
	c1 := structureArticle(t, b, src, "Shared c1", "rule", "when sharing")
	c2 := structureArticle(t, b, src, "Shared c2", "rule", "when sharing")
	u, err := b.MemoryUpgrade()
	if err != nil || u.Total != 4 || len(u.Tasks) != 4 {
		t.Fatalf("four articles wait: %+v %v", u, err)
	}
	for _, task := range u.Tasks {
		if task.PageID == a.ID || task.PageID == partner.ID {
			if _, err := b.Maintain(MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Checked the sources and the current policy."}); err != nil {
				t.Fatal(err)
			}
		}
	}
	withdraw(t, b, src, partner) // the article a is alone in its scene now, with the key it was reviewed with
	u, err = b.MemoryUpgrade()
	if err != nil || u.Status != "upgrading" || u.Total != 4 || u.Reviewed != 1 || u.Withdrawn != 1 {
		t.Fatalf("the progress does not go back: %+v %v", u, err)
	}
	ids := []string{}
	for _, task := range u.Tasks {
		ids = append(ids, task.PageID)
	}
	waiting := []string{c1.ID, c2.ID}
	slices.Sort(waiting)
	if want := append(waiting, a.ID); !slices.Equal(ids, want) {
		t.Fatalf("the two articles that wait come first, then the reviewed one with the new reason:\nwant %v\n got %v", want, ids)
	}
	last := u.Tasks[2]
	if !slices.Equal(last.Reasons, []string{"memory-upgrade", "scene-alone", "unlinked", "summary-only"}) || last.NextAction != MemoryUpgradePolicy {
		t.Fatalf("it carries the upgrade and the structural reason: %+v", last)
	}
	if _, err := b.Maintain(MaintenanceReview{PageID: last.PageID, Revision: last.Revision, Key: last.Key, Reason: "Read the article; its scene stays as it is."}); err != nil {
		t.Fatal(err)
	}
	if u, err = b.MemoryUpgrade(); err != nil || len(u.Tasks) != 2 || u.Reviewed != 1 {
		t.Fatalf("a recorded review settles the reason: %+v %v", u, err)
	}
}

// handEdit appends a line to the file of an article, as a person editing the file by hand does: the wiki reads it as a changed page.
func handEdit(t *testing.T, b Book, p Page) {
	t.Helper()
	dir, err := b.directory(false, "pages")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, p.ID+".md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, "\nA line written by hand.\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, issues, err := b.pages(); err != nil || !hasIssue(issues, "changed-page") {
		t.Fatalf("precondition: the wiki reads the edited file as a changed page: %v %v", issues, err)
	}
}

// A complete upgrade stays complete when a file of the wiki cannot be read: the review the memory nap asks for reads the wiki once more
// to hand back the articles with a new structural reason, and it hands none back (the same reply the plain ask gives) instead of
// refusing, as the upgrade did before it looked. A running upgrade still refuses, as it always did: it cannot say what is left.
func TestACompleteUpgradeStaysCompleteWhenAnArticleFileCannotBeRead(t *testing.T) {
	b, _ := structureWiki(t)
	var edited Page
	for round := 0; ; round++ {
		u, err := b.MemoryUpgrade()
		if err != nil {
			t.Fatal(err)
		}
		if u.Status == "complete" {
			break
		}
		if round > 20 || len(u.Tasks) == 0 {
			t.Fatalf("the upgrade does not settle: %+v", u)
		}
		if round == 0 {
			// while it runs, an unreadable file still stops it (checked on a copy of the wiki: the same wiki must go on to complete)
			running := Book{Root: t.TempDir(), Scope: b.Scope}
			src := seed(t, running, 1)
			handEdit(t, running, structureArticle(t, running, src, "Edited while it runs", "rule", "when running"))
			if _, err := running.MemoryUpgrade(); err == nil || err.Error() != "inspect wiki files before upgrading memory" {
				t.Fatalf("a running upgrade over a file it cannot read refuses as before: %v", err)
			}
		}
		for _, task := range u.Tasks {
			edited = Page{ID: task.PageID}
			if _, err := b.Maintain(MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key, Reason: "Checked the sources and the current policy."}); err != nil {
				t.Fatal(err)
			}
		}
	}
	done, err := b.MemoryUpgrade()
	if err != nil || done.Status != "complete" {
		t.Fatalf("precondition: the upgrade is complete: %+v %v", done, err)
	}
	handEdit(t, b, edited)
	for name, ask := range map[string]func() (MemoryUpgrade, error){"plain ask": b.MemoryUpgrade, "review ask": b.MemoryUpgradeReview} {
		u, err := ask()
		if err != nil {
			t.Fatalf("%s: a complete upgrade does not fail over a file it cannot read: %v", name, err)
		}
		if u.Status != "complete" || u.Total != done.Total || u.Reviewed != done.Reviewed || u.Message != done.Message || len(u.Tasks) != 0 {
			t.Fatalf("%s: it answers as it did before the file was edited: %+v, want %+v", name, u, done)
		}
	}
}
