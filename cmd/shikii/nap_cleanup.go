package main

import (
	"time"

	"github.com/hayaenfj/shikii/internal/store"
)

// gcDefaultAge is how old a record with no label must be for `shikii gc` to remove it unless --older-than says otherwise. The nap counts
// with the same age, so what it reports is what `shikii gc --apply` removes.
const gcDefaultAge = "30d"

// napCleanup is what `shikii gc` would remove now: the records with no label older than OlderThan (all questions together) and the
// original texts left without a decision. The nap only counts, the way gc without --apply does; it removes nothing. next_action asks
// the agent to run `shikii gc --apply` after the steps that read and save.
type napCleanup struct {
	UnlabeledRecords int    `json:"unlabeled_records"`
	OriginalTexts    int    `json:"original_texts,omitempty"`
	OlderThan        string `json:"older_than"`
}

// napCleanupOf returns nil when there is nothing to remove, and when the count cannot be made: the nap does not fail for a count that is
// only a reminder of a tidy-up.
func napCleanupOf(root string) *napCleanup {
	age, err := parseAge(gcDefaultAge)
	if err != nil {
		return nil
	}
	st := store.Store{Dir: root}
	ids, err := st.SpecIDs()
	if err != nil {
		hookLog("nap: the records to clean were not counted: " + err.Error())
		return nil
	}
	cutoff := time.Now().Add(-age)
	c := napCleanup{OlderThan: gcDefaultAge}
	for _, id := range ids {
		res, err := st.GC(id, cutoff, false)
		if err != nil {
			hookLog("nap: the records to clean were not counted: " + err.Error())
			return nil
		}
		c.UnlabeledRecords += res.Removed
	}
	// the original texts: counted as gc counts them, and not at all when a records file holds a line that names no decision
	if n, blocked, err := st.SweepRecordTexts(cutoff, false); err == nil && !blocked {
		c.OriginalTexts = n
	}
	if c.UnlabeledRecords+c.OriginalTexts == 0 {
		return nil
	}
	return &c
}
