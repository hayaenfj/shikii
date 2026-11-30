package main

import (
	"errors"
	"slices"

	"github.com/hayaenfj/shikii/internal/notebook"
)

func (b *workRecordBatch) prepareProcedureReviews() {
	req, w, book, result, save, add := b.req, b.w, b.book, b.result, b.save, b.add
	ids := []string{}
	for _, o := range req.Outcomes {
		if p, ok := w.Articles[o.Ref]; ok {
			ids = append(ids, p.ID)
		}
	}
	// Keep pending saved-article reviews visible on result-only retries too.
	for _, item := range w.Saved {
		if item.Kind == "note" && item.ID != "" {
			ids = append(ids, item.ID)
		}
	}
	for _, review := range req.Maintenance {
		if old, ok := maintenanceBinding(w, review.Ref); ok {
			ids = append(ids, old.PageID)
		}
	}
	before := slices.Clone(w.Reread)
	keys, e := b.trackReread()
	if e != nil {
		notDone := false
		result.ReviewComplete = &notDone
		add(workItem{Ref: "procedure_reviews", Kind: "maintenance", Error: e.Error()})
		return
	}
	if len(ids) == 0 && len(w.Reread) == 0 {
		if !slices.Equal(before, w.Reread) {
			if e = save(); e != nil {
				add(workItem{Ref: "procedure_reviews", Kind: "maintenance", Error: e.Error()})
			}
		}
		return
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	complete := false
	result.ReviewComplete = &complete
	tasks, e := book.MaintenanceForPages(ids)
	if e != nil {
		add(workItem{Ref: "procedure_reviews", Kind: "maintenance", Error: e.Error()})
		return
	}
	pending := 0 // the tasks that are not declared blocked: only these keep the review incomplete
	for _, task := range tasks {
		if book.MemoryUpgradeBlocked(task.PageID, task.Revision) {
			continue // declared blocked by the record: it is not a pending review
		}
		pending++
		view, e := book.Query("lesson:" + task.PageID + "@" + task.Revision)
		if e == nil && len(view.Lessons) != 1 {
			e = errors.New("the saved review article is unavailable; prepare with this receipt and its exact lesson revision")
		}
		if e != nil {
			add(workItem{Ref: "procedure_reviews", Kind: "maintenance", Error: e.Error()})
			continue
		}
		result.ProcedureReviews = append(result.ProcedureReviews, workProcedureReview{MaintenanceTask: task, Ref: maintenanceRef(w, task), Article: &view.Lessons[0]})
	}
	left := b.listReread(keys)
	if len(result.ProcedureReviews) > 0 || left > 0 || !slices.Equal(before, w.Reread) {
		if e = save(); e != nil {
			add(workItem{Ref: "procedure_reviews", Kind: "maintenance", Error: e.Error()})
		}
	}
	// the pages left to read again keep the review open, whether or not the usual maintenance lists them too
	for _, id := range w.Reread {
		if !slices.ContainsFunc(tasks, func(t notebook.MaintenanceTask) bool { return t.PageID == id }) {
			pending++
		}
	}
	result.rereadLeft = left
	complete = pending == 0
}
