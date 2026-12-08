package notebook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A save whose article is written but whose index cannot be: the reply must not say the save failed (a patch says it was saved, with a warning).
func TestIngestCommittedThenIndexFails(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	d := draft(seed(t, b, 1), "Committed")
	first, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := b.directory(false, "pages")
	os.Remove(filepath.Join(dir, "index.md"))
	if err := os.MkdirAll(filepath.Join(dir, "index.md", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	d.ID = first.Page.ID
	d.Lesson = "A changed lesson."
	res, err := b.Ingest(d)
	data, _ := os.ReadFile(filepath.Join(dir, first.Page.ID+".md"))
	p, _ := parsePage(data)
	saved := p.Lesson == "A changed lesson."
	t.Logf("ingest: err=%v warnings=%v saved=%v", err, res.Warnings, saved)
	if saved && err != nil {
		t.Fatalf("the article was saved at %s but the save replied with an error: %v", p.Revision, err)
	}
	if saved && len(res.Warnings) == 0 {
		t.Fatalf("the article was saved but the broken index, log or review records are not told to the agent: no warning")
	}
	// the same failure through a patch
	pr, perr := b.Patch(Patch{ID: p.ID, Revision: p.Revision, Sources: d.Sources, ChangeReason: "x", Edits: []TextEdit{{Field: "lesson", Before: "changed", After: "patched"}}})
	if perr != nil || len(pr.Warnings) == 0 {
		t.Fatalf("the patch was saved but replied err=%v warnings=%v (want no error and a warning to run wiki lint)", perr, pr.Warnings)
	}
}

// The person's delete of an article whose index cannot be written: the reply must not say the save failed, and it must tell the caller,
// as an ingest and a patch do, that the derived files need wiki lint.
func TestManageCommittedThenIndexFails(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	first, err := b.Ingest(draft(seed(t, b, 1), "Managed"))
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := b.directory(false, "pages")
	os.Remove(filepath.Join(dir, "index.md"))
	if err := os.MkdirAll(filepath.Join(dir, "index.md", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, warnings, err := b.Manage(Change{ID: first.Page.ID, Revision: first.Page.Revision, Action: "delete"})
	data, _ := os.ReadFile(filepath.Join(dir, first.Page.ID+".md"))
	p, _ := parsePage(data)
	if p.Status != "deleted" {
		t.Fatalf("precondition: the delete is saved before the index is written, got status %q (err %v)", p.Status, err)
	}
	if err != nil {
		t.Fatalf("the person's delete was saved (status %s) but replied with an error: %v", p.Status, err)
	}
	if len(warnings) == 0 {
		t.Fatal("the delete was saved but the broken index, log or review records are not told to the caller: no warning")
	}
	if !strings.Contains(warnings[0], "wiki lint") {
		t.Fatalf("the warning must say to run wiki lint: %q", warnings[0])
	}
}

// Withdraw (wiki withdraw) goes through Manage, so the same failure reaches its caller as a warning, not as silence.
func TestWithdrawCommittedThenIndexFailsWarns(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/project"}
	src := workSource(t, b, "agent", 1)
	first, err := b.Ingest(draft(src, "Withdrawn"))
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := b.directory(false, "pages")
	os.Remove(filepath.Join(dir, "index.md"))
	if err := os.MkdirAll(filepath.Join(dir, "index.md", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, warnings, err := b.Withdraw(Withdrawal{ID: first.Page.ID, Revision: first.Page.Revision, Sources: []string{src}, Reason: "the request was deleted"})
	if err != nil || got.Status != StatusWithdrawn {
		t.Fatalf("the withdrawal was saved but replied: %+v %v", got, err)
	}
	if len(warnings) == 0 || !strings.Contains(warnings[0], "wiki lint") {
		t.Fatalf("the withdrawal was saved but the caller is not told to run wiki lint: %v", warnings)
	}
}
