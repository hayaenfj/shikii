package notebook

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// memoryUpgradeBlock is a memory-upgrade page the agent declared blocked: its original evidence cannot be read or does not
// support it. It is kept at the revision the agent was shown, so an edit returns the page to review.
type memoryUpgradeBlock struct {
	Revision string `json:"revision"`
	Reason   string `json:"reason"`
	Key      string `json:"key,omitempty"` // the key it was declared at; a mark without one holds for its revision
}

// BlockMemoryUpgrade declares a pending memory-upgrade page blocked. Without this the batch returns the page first on every
// preparation and never reaches the pages after it. The declaration is refused unless the page, revision and key match the
// current pending task, so an agent cannot block a page it was not shown or one it already reviewed. After the upgrade is complete the
// page is one the batch hands out (a structural reason, or the usual maintenance waits for it): it leaves the batch and the counts of
// both, and returns when its revision or its key changes.
func (b Book) BlockMemoryUpgrade(pageID, revision, key, reason string) error {
	if err := reasonTooLong(reason); err != nil {
		return err
	}
	if !idPattern.MatchString(pageID) || !idPattern.MatchString(revision) || !idPattern.MatchString(key) || strings.TrimSpace(reason) == "" || len(reason) > 1000 || !utf8.ValidString(reason) {
		return errors.New("a blocked page needs its page, revision, key and a reason (up to 1000 bytes)")
	}
	dir, err := b.directory(false, "pages")
	if err != nil {
		return err
	}
	unlock, err := lock(dir)
	if err != nil {
		return err
	}
	defer unlock()
	c, err := readMemoryUpgrade(dir)
	if err != nil {
		return errors.New("no memory upgrade is running in this project")
	}
	if !c.Complete {
		if c.Targets[pageID] == "" {
			return errors.New("the page is not a target of the running memory upgrade")
		}
		if c.Reviews[pageID] == key {
			return errors.New("the page is already reviewed at this key; it cannot be declared blocked")
		}
	}
	pages, issues, err := b.pages()
	if err != nil || len(issues) > 0 {
		return errors.New("cannot check the state of the page")
	}
	tasks, err := b.readableMaintenanceTasks(pages)
	if err != nil {
		return err
	}
	if c.Complete {
		// The page is one the batch of the complete upgrade hands out now, at this revision and key.
		checkpoints, err := readCheckpoints(dir)
		if err != nil {
			return err
		}
		sort.Slice(tasks, func(i, j int) bool { return tasks[i].PageID < tasks[j].PageID })
		structural, usual, _ := completeReturns(c, tasks, pages, checkpoints)
		if !slices.ContainsFunc(append(structural, usual...), func(task MaintenanceTask) bool {
			return task.PageID == pageID && task.Key == key && task.Revision == revision
		}) {
			return errors.New("the page does not wait for a review at this revision and key (the complete upgrade does not hand it out, or it changed); read it again before declaring it blocked")
		}
	} else if !slices.ContainsFunc(tasks, func(task MaintenanceTask) bool {
		return task.PageID == pageID && task.Key == key && task.Revision == revision
	}) {
		return errors.New("the page, its revision or its key changed; read it again before declaring it blocked")
	}
	if c.Blocked == nil {
		c.Blocked = map[string]memoryUpgradeBlock{}
	}
	c.Blocked[pageID] = memoryUpgradeBlock{Revision: revision, Reason: reason, Key: key}
	if err := saveMemoryUpgrade(dir, c); err != nil {
		return err
	}
	return logEvent(dir, "block "+pageID+"@"+revision)
}

// MemoryUpgradeBlocked reports whether a page is declared blocked at this revision in the running memory upgrade.
// Procedure reviews use it so a blocked page is not left as a pending review of the record that declared it.
func (b Book) MemoryUpgradeBlocked(pageID, revision string) bool {
	dir, err := b.directory(false, "pages")
	if err != nil {
		return false
	}
	c, err := readMemoryUpgrade(dir)
	if err != nil {
		return false
	}
	mark, ok := c.Blocked[pageID]
	return ok && mark.Revision == revision
}
