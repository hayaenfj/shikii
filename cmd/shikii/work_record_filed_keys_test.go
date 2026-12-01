package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// One record of a batch of reviews reads the wiki as a whole a fixed number of times, however many refs it holds: the keys of the pages
// once (and once only when that read fails), and the pages once for the judgement whether the pages linked with an article were only filed
// again. Each ref used to read them again.

// hubBatch is a batch of the memory upgrade in which the first article (the hub) links to every other article (the spokes).
type hubBatch struct {
	*editedBatch
	hub    string
	spokes []string
}

func newHubBatch(t *testing.T, spokes int) *hubBatch {
	t.Helper()
	repo, root, b := upgradeBatchFixture(t, spokes+1)
	keys, err := b.MaintenanceKeys()
	if err != nil || len(keys) != spokes+1 {
		t.Fatalf("the hub and %d spokes: %d, %v", spokes, len(keys), err)
	}
	ids := []string{}
	for id := range keys {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	hub, rest := ids[0], ids[1:]
	v, err := improvementCall(t, b, map[string]any{"operation": "query", "query": "lesson:" + hub})
	if err != nil {
		t.Fatal(err)
	}
	source := loopObject(t, anyList(loopObject(t, anyList(loopObject(t, v)["lessons"])[0])["sources"])[0])["id"].(string)
	if _, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": map[string]any{"id": hub, "revision": keys[hub].Revision, "sources": []string{source}, "change_reason": "Link the spokes.", "related": rest}}); err != nil {
		t.Fatal(err)
	}
	reply, bundle, bids, refs := upgradeBundle(t, repo, root, b, "filed-keys")
	f := &editedBatch{b: b, reply: reply, ids: bids, refs: refs, revs: map[string]string{}, source: source}
	for _, raw := range bundle["pages"].([]any) {
		article := loopObject(t, loopObject(t, raw)["article"])
		id, _ := article["id"].(string)
		f.revs[id], _ = article["revision"].(string)
	}
	if len(f.ids) != spokes+1 || f.revs[hub] == "" || refs[hub] == "" {
		t.Fatalf("every article is in the batch: %v %v", f.ids, f.revs)
	}
	return &hubBatch{editedBatch: f, hub: hub, spokes: rest}
}

// spokeRefs are the refs the batch handed out for the spokes.
func (f *hubBatch) spokeRefs() []string {
	out := []string{}
	for _, id := range f.spokes {
		out = append(out, f.refs[id])
	}
	return out
}

// pendingSpokes counts the spokes whose review is still to record.
func (f *hubBatch) pendingSpokes(t *testing.T) int {
	t.Helper()
	tasks, err := f.b.PendingForPages(f.spokes)
	if err != nil {
		t.Fatal(err)
	}
	return len(tasks)
}

// refusedByMaintain counts the reviews Maintain refused in the reflection of a record.
func refusedByMaintain(t *testing.T, r map[string]any) int {
	t.Helper()
	n := 0
	for _, raw := range anyList(loopObject(t, r["reflection"])["maintenance"]) {
		if item, _ := raw.(map[string]any); item != nil && item["error"] != nil {
			n++
		}
	}
	return n
}

// Positive and negative: the keys are read once for the three refs of the batch, whether the read works or not. When it fails, nothing
// is made up (the refs stay as handed out, and Maintain refuses the three that the filing of the hub made stale), and the record does
// not read the whole wiki again for every ref.
func TestARecordReadsTheKeysOnceForTheRefsOfABatchEvenWhenTheReadFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail bool
	}{{"the read works", false}, {"the read fails", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHubBatch(t, 3)
			f.classify(t, f.hub) // the hub is filed: the key of each spoke it links to changes, and nothing they read does
			reads := 0
			original := maintenanceKeysOfRecord
			maintenanceKeysOfRecord = func(book notebook.Book) (map[string]notebook.MaintenanceTask, error) {
				reads++
				if tc.fail {
					return nil, errors.New("cannot read the wiki")
				}
				return original(book)
			}
			defer func() { maintenanceKeysOfRecord = original }()
			r := f.record(t, reasons(f.spokeRefs()...))
			if reads != 1 {
				t.Errorf("the record of %d refs read the keys %d times, not once", len(f.spokes), reads)
			}
			refused, pending := refusedByMaintain(t, r), f.pendingSpokes(t)
			if tc.fail {
				if refused != len(f.spokes) || r["review_complete"] != false || pending != len(f.spokes) {
					t.Fatalf("with no keys the three stale refs are refused and none is marked reviewed: refused %d, pending %d, %v", refused, pending, r)
				}
				return
			}
			if refused != 0 || r["review_complete"] != true || pending != 0 {
				t.Fatalf("with the keys the three refs are recorded at the key they have now: refused %d, pending %d, %v", refused, pending, r)
			}
		})
	}
}

// Positive: three refs of the batch whose article was filed after the batch was handed out are all recorded, and the judgement that only
// filing came between reads the wiki once for the three, not once for each. The measure is the count of parses (it does not depend on how
// fast a machine is) over the same record of a wiki in which nothing was filed, which needs no such judgement: the judgement adds one
// parse of each article for the one reading, and one parse of the old revision of the hub for each ref. It added the reading again for
// every ref before (3 x 4 + 3 = 15 parses, not 4 + 3 = 7).
func TestARecordOfRefsWhoseNeighbourWasFiledReadsTheWikiOnce(t *testing.T) {
	record := func(filed bool) (parses int, f *hubBatch, r map[string]any) {
		f = newHubBatch(t, 3)
		if filed {
			f.classify(t, f.hub)
		}
		before := notebook.PageParses()
		r = f.record(t, reasons(f.spokeRefs()...))
		return int(notebook.PageParses() - before), f, r
	}
	control, _, _ := record(false)
	parses, f, r := record(true)
	if refused := refusedByMaintain(t, r); refused != 0 || r["review_complete"] != true || f.pendingSpokes(t) != 0 {
		t.Fatalf("the three refs are recorded: refused %d, pending %d, %v", refused, f.pendingSpokes(t), r)
	}
	articles, refs := len(f.ids), len(f.spokes)
	if extra, want := parses-control, articles+refs; extra != want {
		t.Errorf("the judgement of the %d refs parsed %d times (the record takes %d parses with nothing filed, and %d with the hub filed); it reads the %d articles once and one old revision for each ref: %d", refs, extra, control, parses, articles, want)
	}
}
