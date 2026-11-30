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

// maintenanceBinding is the page, revision and key a maintenance ref of a record stands for: a ref this work prepared (a batch's maintenance_ref,
// or the new ref a refused record handed back), or the maintenance_ref that a wiki patch or a wiki classify gave for the article it saved
// (review:<id>@<revision>:<key>). The second needs nothing of the receipt: it names the revision and key of the saved article, and
// Maintain refuses it when the article, a page it links to, or its evidence is not at them any more.
func maintenanceBinding(w *workState, ref string) (notebook.MaintenanceReview, bool) {
	if review, ok := w.Maintenance[ref]; ok {
		return review, true
	}
	return notebook.ParseReviewRef(ref)
}

// maintenanceRef is the ref this work already gave the page's current review, or a new one.
func maintenanceRef(w *workState, task notebook.MaintenanceTask) string {
	for ref, old := range w.Maintenance {
		if old.PageID == task.PageID && old.Revision == task.Revision && old.Key == task.Key {
			return ref
		}
	}
	ref := "maintenance" + strconv.Itoa(len(w.Maintenance)+1)
	w.Maintenance[ref] = notebook.MaintenanceReview{PageID: task.PageID, Revision: task.Revision, Key: task.Key}
	return ref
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
