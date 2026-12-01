package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// rereadListMax is how many pages one reply names to read again; the others are counted. A record takes at most a batch of reviews, so
// a reply names the pages of one record.
const rereadListMax = notebook.MemoryUpgradeBatch

// rereadNext is how next_action opens while pages are left to read again.
func rereadNext(left int) string {
	return fmt.Sprintf("%d left: read each procedure_reviews[] article (article_query when its text is not there) again and record maintenance:[{ref,reason}] with the ref listed there; the old refs are refused.", left)
}

// failedMaintenance names the pages whose review the record's reflection refused, and whether the reflection ran at all (a record that
// stopped before it says nothing about its reviews).
func failedMaintenance(reflection any) (map[string]bool, bool) {
	var r *reflectResult
	switch v := reflection.(type) {
	case reflectResult:
		r = &v
	case *reflectResult:
		r = v
	}
	if r == nil {
		return nil, false
	}
	failed := map[string]bool{}
	for _, m := range r.Maintenance {
		if m.Error != "" {
			failed[m.PageID] = true
		}
	}
	return failed, true
}

// workMaintenanceRef is what a work keeps of a maintenance ref it handed out: the page, revision and key the ref stands for, and the
// surroundings of the page as the work handed it out (what its key holds besides its own revision). A work saved before the surroundings
// were kept has none.
type workMaintenanceRef struct {
	notebook.MaintenanceReview
	Seen *notebook.Surroundings `json:"seen,omitempty"`
}

// handedOut is the ref entry of a task a work hands out now.
func handedOut(task notebook.MaintenanceTask) workMaintenanceRef {
	seen := task.Surroundings().Kept()
	return workMaintenanceRef{MaintenanceReview: notebook.MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key}, Seen: &seen}
}

// maintenanceBinding is the page, revision and key a maintenance ref of a record stands for: a ref this work prepared (a batch's maintenance_ref,
// or the new ref a refused record handed back), or the maintenance_ref that a wiki patch or a wiki classify gave for the article it saved
// (review:<id>@<revision>:<key>). The second is for an article this work handed out (see reviewRefRefusal): Maintain refuses it when the
// article, a page it links to, or its evidence is not at the revision and key any more.
func maintenanceBinding(w *workState, ref string) (notebook.MaintenanceReview, bool) {
	if entry, ok := w.Maintenance[ref]; ok {
		return entry.MaintenanceReview, true
	}
	return notebook.ParseReviewRef(ref)
}

// What the record says of the ref of a patch or a classify reply that it does not take: the work never handed the article out, or
// something besides the article itself changed after the work handed it out (or the work cannot tell, for the article has more evidence
// than it keeps: Surroundings.Kept). Both name where the way on is.
const (
	reviewRefNotHanded = "the maintenance_ref of a wiki patch or wiki classify reply records only an article this work was handed for review, and this work was not handed that article: read it, and record its review with the maintenance_ref that procedure_reviews of this reply lists for it (it lists none when no review is left for it)"
	reviewRefChanged   = "a page linked with this article (one it links to, or one that links to it), its evidence or its watched files changed after this work handed the article out, not only the article itself, or the article has more evidence than a work keeps to compare, so this ref cannot show that nothing else changed: read the article and what changed again, and record its review with the new maintenance_ref in procedure_reviews of this reply"
)

// filingJudge is what filedReview and reviewRefRefusal ask whether pages linked with an article were only filed again: a notebook.Book (each
// question reads the wiki) or the notebook.FilingJudge of a record (the wiki is read once for all its questions).
type filingJudge interface {
	OnlyFiledSince(seen notebook.Surroundings, now notebook.MaintenanceTask) bool
	AllowsFiled(seen notebook.Surroundings, now notebook.MaintenanceTask) bool
}

// filedReview is the review at the key its article has now, when the review names the article's revision as it is now, the key differs, and
// the only change since this work handed the article out (seens, the surroundings it kept with each hand-out; one of them is enough) is that
// pages linked with it were filed again (their scene, kind, links, reason of the change or sources: see Book.OnlyFiledSince). A save of
// that kind leaves a recorded review of a linked article in force (the 0.46.1 carry), so it must not make a review that is not recorded
// yet stale. It is for a ref of the batch (its revision and key are the ones handed out), and for the maintenance_ref of a patch or a
// classify reply once the article it names is the one this work handed out (reviewRefRefusal): the key of such a ref covers the pages
// linked with the article as they were when the reply was made, and the agent files the next article of the batch after it.
// OnlyFiledSince is the judgement for both, not Surroundings.Allows: Allows leaves out what the article's own save may change (the pages
// that only it links to, whose revisions a ref made after that save holds, and evidence that went away), so it cannot show that no change
// came between the ref and now, and it holds for a key that differs for no reason it names. Whatever it cannot show (another revision, a
// page read differently, other evidence or files, a link of the article's own that changed, a work that kept no surroundings) leaves
// the review as it was, and the record refuses it as before.
func filedReview(judge filingJudge, review notebook.MaintenanceReview, seens []notebook.Surroundings, keys map[string]notebook.MaintenanceTask) notebook.MaintenanceReview {
	now, live := keys[review.PageID]
	if !live || now.Revision != review.Revision || now.Key == review.Key {
		return review
	}
	for _, seen := range seens {
		if judge.OnlyFiledSince(seen, now) {
			review.Key = now.Key
			break
		}
	}
	return review
}

// handedSurroundings are the surroundings this work kept with each hand-out of the page (a work saved before they were kept has none).
func handedSurroundings(w *workState, pageID string) []notebook.Surroundings {
	handed := []notebook.Surroundings{}
	for _, entry := range w.Maintenance {
		if entry.PageID == pageID && entry.Seen != nil {
			handed = append(handed, *entry.Seen)
		}
	}
	return handed
}

// reviewRefRefusal tells whether a ref of a patch or a classify reply (review:<id>@<revision>:<key>) is not taken, and the reply that the
// article is to be read again (the second result). Its key covers the pages the article links to and its evidence as they are when the ref
// is made, so it cannot tell a change that came after the agent read the article from one that did not. This work can: it keeps, with each
// ref it hands out, the surroundings of the page then. The ref is taken when the work handed out that page, and the page's surroundings
// now hold nothing but the article's own change (Surroundings.Allows) against what any of those hand-outs held. Pages linked with the
// article that were only filed again since (the saves that leave a recorded review in force, Book.AllowsFiled) are no change of the
// surroundings either, the same as for a ref of the batch (filedReview). A ref of another revision than the page has now is left to
// Maintain, which refuses it, and so is a ref of another key unless filedReview shows that only such filing came between; the record
// hands the article back as for any stale ref.
func reviewRefRefusal(judge filingJudge, w *workState, review notebook.MaintenanceReview, keys map[string]notebook.MaintenanceTask) (refusal string, reread bool) {
	handed := handedSurroundings(w, review.PageID)
	if len(handed) == 0 {
		return reviewRefNotHanded, false
	}
	now, live := keys[review.PageID]
	if !live || now.Revision != review.Revision || now.Key != review.Key {
		return "", false
	}
	around := now.Surroundings()
	for _, seen := range handed {
		if seen.Allows(around) {
			return "", false
		}
	}
	for _, seen := range handed {
		if judge.AllowsFiled(seen, now) {
			return "", false
		}
	}
	return reviewRefChanged, true
}

// maintenanceRef is the ref this work already gave the page's current review, or a new one.
func maintenanceRef(w *workState, task notebook.MaintenanceTask) string {
	for ref, old := range w.Maintenance {
		if old.PageID == task.PageID && old.Revision == task.Revision && old.Key == task.Key {
			return ref
		}
	}
	ref := "maintenance" + strconv.Itoa(len(w.Maintenance)+1)
	w.Maintenance[ref] = handedOut(task)
	return ref
}

// maintenanceKeysOfRecord reads the current task (revision and key) of every live page for the reviews of one record. It is a variable so
// that a test can count how many times a record reads them, and make the read fail.
var maintenanceKeysOfRecord = func(book notebook.Book) (map[string]notebook.MaintenanceTask, error) {
	return book.MaintenanceKeys()
}

// maintenanceOfPages asks the maintenance of now which of the pages have a review to record, all of them in one working out. It is a
// variable so that a test can count how many times the maintenance is worked out.
var maintenanceOfPages = func(book notebook.Book, ids []string) ([]notebook.MaintenanceTask, error) {
	return book.PendingForPages(ids)
}

// pendingReview tells which of the pages still have a review to record, by asking the maintenance of now once. (A maintenance call
// names two tasks; asking for the rest again until it named none worked the whole maintenance out once for every two pages.)
func (b *workRecordBatch) pendingReview(ids []string) (map[string]bool, error) {
	pending := map[string]bool{}
	tasks, err := maintenanceOfPages(b.book, ids)
	if err != nil {
		return nil, err
	}
	for _, task := range tasks {
		pending[task.PageID] = true
	}
	return pending, nil
}

// trackReread keeps w.Reread, the pages whose review a record refused because they changed after the agent read them (an edit of a page
// they link to is enough). It does not trust what it remembered: every record asks again, from the state of now, which of these pages
// still have a review to record, so a page leaves the list when its review was recorded (by any ref, in any record), when it no longer
// has a reason for one, when it is no longer live, or when it is declared blocked.
// The reviews of the record that name such a page are given back for every page in it, not two at a time, and the number left goes into
// next_action: before, the reply named two, and a record of those two came back complete while the others still had to be read.
// It returns the current task of each page left, or nil when none is.
func (b *workRecordBatch) trackReread() (map[string]notebook.MaintenanceTask, error) {
	w := b.w
	failed, _ := failedMaintenance(b.result.Reflection)
	if len(failed) == 0 && len(w.Reread) == 0 {
		return nil, nil
	}
	keys, err := b.book.MaintenanceKeys()
	if err != nil {
		return nil, err
	}
	left := map[string]bool{}
	for _, id := range w.Reread {
		left[id] = true
	}
	for _, m := range b.req.Maintenance {
		old, known := maintenanceBinding(w, m.Ref)
		if !known {
			continue
		}
		if now, live := keys[old.PageID]; failed[old.PageID] && live && (now.Revision != old.Revision || now.Key != old.Key) {
			left[old.PageID] = true // refused because the page changed since it was read
		}
	}
	candidates := []string{}
	for id := range left {
		if now, live := keys[id]; live && !b.book.MemoryUpgradeBlocked(id, now.Revision) {
			candidates = append(candidates, id)
		}
	}
	pending, err := b.pendingReview(candidates)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, id := range candidates {
		if pending[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	w.Reread = ids
	return keys, nil
}

// listReread adds to the reply the pages left to read again that its reviews do not hold yet: each with its new ref and the query that
// reads it (no article text; the ones the reviews hold already carry theirs). It returns how many pages are left.
func (b *workRecordBatch) listReread(keys map[string]notebook.MaintenanceTask) int {
	w, result := b.w, b.result
	listed := map[string]bool{}
	for _, review := range result.ProcedureReviews {
		listed[review.PageID] = true
	}
	added := 0
	for _, id := range w.Reread {
		if listed[id] || added >= rereadListMax {
			continue
		}
		now := keys[id]
		head := notebook.MaintenanceTask{PageID: now.PageID, Revision: now.Revision, Key: now.Key, Title: now.Title, Reasons: []string{"page-or-related-changed"}}
		result.ProcedureReviews = append(result.ProcedureReviews, workProcedureReview{MaintenanceTask: head, Ref: maintenanceRef(w, now), ArticleQuery: map[string]string{"operation": "query", "query": "lesson:" + id + "@" + now.Revision}})
		added++
	}
	return len(w.Reread)
}
