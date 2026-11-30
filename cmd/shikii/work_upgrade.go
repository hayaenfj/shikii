package main

import (
	"errors"
	"fmt"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// memoryUpgradeBlockedNext is the next action when only pages declared blocked remain: the upgrade stops and reports them, it does not send the agent back to review.
const memoryUpgradeBlockedNext = "Only blocked pages remain: their original evidence cannot be read, or a review found that it does not support them. Stop the upgrade here and report the blocked pages: their ids are in unavailable_sources and their reasons in unavailable_reasons. Never delete material to finish; a blocked page returns for review when its text changes or when the person asks for an optimization."

// memoryOptimizeQuery is the query of a request to optimize the memory: every page is reviewed again, declarations included.
const memoryOptimizeQuery = "memory-optimize"

// isMemoryUpgradeQuery says whether a prepare query starts or continues the memory upgrade (an optimization starts it too).
func isMemoryUpgradeQuery(q string) bool {
	return q == "memory-upgrade" || q == memoryOptimizeQuery
}

var memoryUpgradeNext = fmt.Sprintf("Review one batch per task (at most %d articles), against original sources and current behavior. Save necessary corrections, then maintenance with the latest returned ref and a checked reason. Preserve sources, preferences and history; reading alone is not review. Resume remaining articles on the next task from durable progress. An explicit request to finish the upgrade may continue with prepare:{receipt,query:memory-upgrade}. Report actual blocked sources; never replace missing evidence with deletion or human grading.", notebook.MemoryUpgradeBatch)

// memoryUpgradeSummaryNext is the next action of a topic summary: while the upgrade is blocked it does not send the agent back to review.
// Otherwise it names the start of a batch and its size; the way to review is in the next action of the reply to that prepare.
func memoryUpgradeSummaryNext(u notebook.MemoryUpgrade) string {
	if u.Status == "blocked" {
		return memoryUpgradeBlockedNext
	}
	// How to review a batch is said where the batch is (memoryUpgradeNext in the reply that holds its pages), not in every prepared work
	// of the upgrade: this says when and how to start, and the size of a batch.
	return fmt.Sprintf("At a break in the task, prepare this receipt with query memory-upgrade to review existing knowledge in bounded batches: one batch per task, at most %d articles. The reply to that prepare says how to review the batch.", notebook.MemoryUpgradeBatch)
}

func prepareMemoryUpgrade(book notebook.Book, w *workState, quoted map[string]string, includeComplete bool) (map[string]any, []store.KnowledgeReference, error) {
	if projectInitVersion(book.Root) == 0 {
		return nil, nil, nil
	}
	// Only an explicit request to review (the query memory-upgrade, which the memory nap sends the agent to) also gets the articles a
	// complete upgrade hands back for a structural reason; every other preparation reads the checkpoint alone.
	ask := book.MemoryUpgrade
	if includeComplete {
		ask = book.MemoryUpgradeReview
	}
	u, err := ask()
	if err != nil {
		return nil, nil, err
	}
	if u.Status == "complete" && !includeComplete {
		return nil, nil, nil
	}
	if !includeComplete {
		heads := []any{}
		for _, task := range u.Tasks {
			heads = append(heads, map[string]any{"id": task.PageID, "revision": task.Revision})
		}
		return map[string]any{"epoch": u.Epoch, "status": u.Status, "message": u.Message, "total": u.Total, "reviewed": u.Reviewed, "withdrawn": u.Withdrawn, "pending_pages": heads, "unavailable_sources": u.Blocked, "unavailable_reasons": u.BlockedReasons, "next_action": memoryUpgradeSummaryNext(u)}, nil, nil
	}
	pages := []any{}
	read := []store.KnowledgeReference{}
	for _, task := range u.Tasks {
		v, err := book.Query("lesson:" + task.PageID + "@" + task.Revision)
		if err != nil || len(v.Lessons) != 1 {
			return nil, nil, errors.New("the memory upgrade page changed; prepare its current batch again")
		}
		p := v.Lessons[0]
		ref, err := workArticleRef(w, p)
		if err != nil {
			return nil, nil, err
		}
		quoted[ref] = planningArticleSource(p)
		read = append(read, store.KnowledgeReference{ID: p.ID, Revision: p.Revision})
		mref := "upgrade-" + task.PageID
		w.Maintenance[mref] = notebook.MaintenanceReview{PageID: p.ID, Revision: p.Revision, Key: task.Key}
		// Keep the shared semantic policy once in this response. The task still
		// carries its pinned revision and current review reference.
		task.NextAction = "Follow memory_upgrade.policy for this article; save maintenance with its latest maintenance_ref after any edits."
		page := map[string]any{"ref": ref, "article": p, "task": task, "maintenance_ref": mref, "body_included": true}
		bindOrientation(page, notebook.Orient(p, notebook.MemoryUpgradePolicy, 1200))
		pages = append(pages, page)
	}
	value := map[string]any{"epoch": u.Epoch, "status": u.Status, "message": u.Message, "total": u.Total, "reviewed": u.Reviewed, "withdrawn": u.Withdrawn, "pages": pages, "unavailable_sources": u.Blocked, "unavailable_reasons": u.BlockedReasons, "policy": u.Policy}
	if u.StructurePending > 0 {
		value["structure_pending"] = u.StructurePending // the articles that wait for a structural reason, all of them and not only this batch; absent when 0
	}
	if u.Status == "blocked" {
		value["next_action"] = memoryUpgradeBlockedNext
	} else if u.Status != "complete" || len(pages) > 0 {
		value["next_action"] = memoryUpgradeNext
	}
	if w.Reasoning.Reading == nil {
		w.Reasoning.Reading = &workReadingTrace{}
	}
	// Maintenance is a different reading task and cannot teach a task's depth.
	w.Reasoning.Reading.Mixed = true
	w.Reasoning.Reading.Bytes += workContextSize(value)
	return value, read, nil
}

func memoryUpgradeHook(root, scope string, s *hookSession) (hookOut, string, error) {
	u, err := wikiBook(root, scope).MemoryUpgrade()
	if err != nil {
		return hookOut{}, "", err
	}
	if u.Total == 0 {
		return hookOut{}, "", nil
	}
	key := fmt.Sprintf("%s:%s:%d/%d", u.Epoch, u.Status, u.Reviewed, u.Total)
	out := hookOut{}
	if u.Status != "complete" && u.Status != "blocked" && s.MemoryUpgrade != key {
		out.Context = fmt.Sprintf("shikii: Upgrading memory… At a break in work, prepare the current receipt with query memory-upgrade. Review one batch (at most %d articles) this task, then resume next task. Retain original sources, preferences and history.", notebook.MemoryUpgradeBatch)
	}
	if s.MemoryUpgrade != key {
		out.System = fmt.Sprintf("shikii: %s (%d/%d)", u.Message, u.Reviewed, u.Total)
	}
	return out, key, nil
}
