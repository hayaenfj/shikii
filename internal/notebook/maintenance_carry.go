package notebook

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
)

// The key of a review covers the revision of every related article, so saving one article gives each article that links to it (and each
// one it links to) a new key, and the review that was recorded no longer matches. That is right when what the neighbours read changed.
// It is not when the save only moved the article (its scene or kind), or changed its links or the reason of the change: a neighbour
// reads the title, the lesson, when the article applies, its body and its rationale, and none of them differ. Filing the wiki by topic
// (the nap's structural reasons) is made of exactly such saves, and without this every one of them sent the neighbours back to review.
//
// keyCarry is made before such a save is written and applied after it, inside the same lock. It moves the recorded review of a neighbour
// (its record in .maintenance.json, and its review in the memory upgrade) to the key the neighbour has once the save is written, but
// only a review that was in force: the key it holds is the one the neighbour had before the save. A neighbour that was waiting for
// anything (a changed text of another article, its own edit, a review that was never made) holds another key and is left alone, so a
// carried review never settles work that was open. The key is computed as it always was; nothing else of a record changes (when it was
// made, the structural reasons it remembers).
type keyCarry struct {
	saved  string                     // the article that was saved: its own review is not carried, it was edited
	before map[string]MaintenanceTask // the tasks of the other articles before the save
}

// readContentIsSame reports whether the new revision of an article says the same as the old one to the articles around it. What may
// differ is what filing and bookkeeping change (the revision and its lineage, the scene, the kind, the links, the reason of the change
// and the sources it cites); everything else is read content, so a field that is added to the article later counts as read until it is
// listed here.
func readContentIsSame(old, saved Page) bool {
	bare := func(p Page) []byte {
		p.Revision, p.Previous, p.KeptFrom, p.Recheck = "", "", "", nil
		p.Scene, p.Kind, p.Related, p.ChangeReason, p.Sources = "", "", nil, "", nil
		data, _ := json.Marshal(p)
		return data
	}
	return bytes.Equal(bare(old), bare(saved))
}

// planKeyCarry looks at the wiki before page is written. It returns nil when there is nothing to carry: the article is new, it reads
// differently, or nobody has a recorded review.
func (b Book) planKeyCarry(dir string, page Page) *keyCarry {
	pages, issues, err := b.pages()
	if err != nil || len(issues) > 0 {
		return nil
	}
	found, linked := false, false
	for _, p := range pages {
		if p.ID == page.ID {
			found = p.Revision != page.Revision && readContentIsSame(p, page)
			linked = linked || len(p.Related)+len(p.Replaces)+len(page.Related)+len(page.Replaces) > 0
		} else if slices.Contains(p.Related, page.ID) || slices.Contains(p.Replaces, page.ID) {
			linked = true
		}
	}
	if !found || !linked { // an article nobody is linked to has no neighbour whose key moves with it
		return nil
	}
	checkpoints, err := readCheckpoints(dir)
	upgrade, upgradeErr := readMemoryUpgrade(dir)
	if err != nil || len(checkpoints) == 0 && (upgradeErr != nil || len(upgrade.Reviews) == 0) {
		return nil
	}
	tasks, err := b.readableMaintenanceTasks(pages)
	if err != nil {
		return nil
	}
	carry := &keyCarry{saved: page.ID, before: map[string]MaintenanceTask{}}
	for _, task := range tasks {
		if task.PageID != page.ID {
			carry.before[task.PageID] = task
		}
	}
	return carry
}

// apply moves the reviews once the article is written. Saving the article is what the caller asked for, so a record that cannot be
// carried (the wiki changed under it, a file cannot be read or written) is not an error: the neighbours are then read again, as they
// were before this existed.
func (c *keyCarry) apply(b Book, dir string) {
	if c == nil {
		return
	}
	pages, issues, err := b.pages()
	if err != nil || len(issues) > 0 {
		return
	}
	tasks, err := b.readableMaintenanceTasks(pages)
	if err != nil {
		return
	}
	now := map[string]MaintenanceTask{}
	for _, task := range tasks {
		now[task.PageID] = task
	}
	checkpoints, err := readCheckpoints(dir)
	upgrade, upgradeErr := readMemoryUpgrade(dir)
	movedRecords, movedUpgrade := false, false
	for id, was := range c.before {
		task, ok := now[id]
		if !ok || task.Key == was.Key && task.BasisKey == was.BasisKey && task.ContentKey == was.ContentKey {
			continue
		}
		if record, ok := checkpoints[id]; err == nil && ok && record.Key == was.Key {
			record.Key = task.Key
			if record.ContentKey != "" { // a record from before these keys existed has none, and is compared as it was
				record.ContentKey = task.ContentKey
			}
			if record.BasisKey != "" {
				record.BasisKey = task.BasisKey
			}
			checkpoints[id] = record
			movedRecords = true
		}
		if upgradeErr == nil && upgrade.Reviews[id] == was.Key {
			upgrade.Reviews[id] = task.Key
			movedUpgrade = true
		}
	}
	if movedRecords {
		if data, err := json.Marshal(checkpoints); err == nil {
			_ = writeFile(filepath.Join(dir, ".maintenance.json"), data)
		}
	}
	if movedUpgrade {
		_ = saveMemoryUpgrade(dir, upgrade)
	}
}
