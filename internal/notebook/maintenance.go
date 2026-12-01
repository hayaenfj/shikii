package notebook

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hayaenfj/shikii/internal/store"
)

type MaintenanceTask struct {
	PageID         string                   `json:"page_id"`
	Revision       string                   `json:"revision"`
	Key            string                   `json:"key"`
	Title          string                   `json:"title"`
	Reasons        []string                 `json:"reasons"`
	Dependencies   map[string]string        `json:"dependencies"`
	Feedback       []store.MemoryAssessment `json:"feedback,omitempty"`
	FeedbackTotal  int                      `json:"feedback_total,omitempty"`
	ChangedFiles   []PremiseChange          `json:"changed_files,omitempty"`
	Missed         []MissedDiscovery        `json:"missed,omitempty"`
	MissedTotal    int                      `json:"missed_total,omitempty"`
	Outcomes       []OutcomeReview          `json:"outcomes,omitempty"`
	OutcomeTotal   int                      `json:"outcome_total,omitempty"`
	NextAction     string                   `json:"next_action,omitempty"`
	Scenes         []SceneCount             `json:"scenes,omitempty"`          // scene-alone, unclassified, scene-split: the wiki's topics (at most maintenanceScenes), the ones that say what the article's scene says first, to file the article under
	RelatedGone    []GoneLink               `json:"related_gone,omitempty"`    // related-gone: the links in the article's related that lead to no live article, with what each one is now
	RelatedMissing []MentionedArticle       `json:"related_missing,omitempty"` // related-missing: live articles the text names as lesson:<id> that the article's related does not hold
	ContentKey     string                   `json:"-"`
	BasisKey       string                   `json:"-"`
	FeedbackKeys   []string                 `json:"-"`
	deliveryKeys   []string                 // the keys of the delivery assessments among FeedbackKeys
	linksIn        []string                 // the pages that link to the article (their related, replaces): among Dependencies, the ones the article did not choose
	structure      []string                 // the structural reasons (addStructure): not part of the key, so a review that was recorded stays recorded
	outcomeRefs    []ProcedureOutcome
}
type MaintenanceReview struct {
	PageID   string `json:"page_id"`
	Revision string `json:"revision"`
	Key      string `json:"key"`
	Reason   string `json:"reason"`
}
type maintenanceCheckpoint struct {
	MaintenanceReview
	At           time.Time `json:"at"`
	ContentKey   string    `json:"content_key,omitempty"`
	BasisKey     string    `json:"basis_key,omitempty"`
	FeedbackKeys []string  `json:"feedback_keys,omitempty"`
	// Structure are the structural reasons the task had when the review was recorded. A record from before they existed has none, which
	// reads as "remembers nothing". A reason that is not in it brings the article back once, with the same key (hasNewStructure).
	Structure []string `json:"structure,omitempty"`
}

func maintenanceTasks(pages []Page) []MaintenanceTask {
	known, deps := map[string]Page{}, map[string]map[string]string{}
	linksIn := map[string][]string{}
	contents := map[string]string{}
	for _, p := range pages {
		known[p.ID] = p
		deps[p.ID] = map[string]string{}
		// Version lineage alone is not new evidence about a related page.
		// Keep every stored content field, including sources and edit reasons.
		p.Revision, p.Previous, p.Recheck = "", "", nil
		raw, _ := json.Marshal(p)
		contents[p.ID] = digest(raw)
	}
	for _, p := range pages {
		for _, id := range append(append([]string{}, p.Related...), p.Replaces...) {
			if other, ok := known[id]; ok {
				deps[p.ID][id] = other.Revision
				deps[id][p.ID] = p.Revision
				linksIn[id] = append(linksIn[id], p.ID)
			}
		}
	}
	out := []MaintenanceTask{}
	for _, p := range pages {
		if p.Gone() {
			continue
		}
		task := MaintenanceTask{PageID: p.ID, Revision: p.Revision, Title: p.Title, Dependencies: deps[p.ID], linksIn: linksIn[p.ID]}
		data, _ := json.Marshal(struct {
			Revision     string
			Dependencies map[string]string
		}{p.Revision, task.Dependencies})
		task.Key = digest(data)[:16]
		content := map[string]string{}
		for id := range task.Dependencies {
			content[id] = contents[id]
		}
		data, _ = json.Marshal(struct {
			Revision     string
			Dependencies map[string]string
		}{p.Revision, content})
		task.BasisKey = digest(data)[:16]
		out = append(out, task)
	}
	return out
}

func readCheckpoints(dir string) (map[string]maintenanceCheckpoint, error) {
	data, err := readRegistry(filepath.Join(dir, ".maintenance.json"))
	if os.IsNotExist(err) {
		return map[string]maintenanceCheckpoint{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out map[string]maintenanceCheckpoint
	if json.Unmarshal(data, &out) != nil {
		return nil, errors.New("cannot read the wiki review log")
	}
	if out == nil {
		out = map[string]maintenanceCheckpoint{}
	}
	return out, nil
}

// MaintenanceKeys returns the current maintenance task (revision and key) of every live page whose sources check out, by page id,
// whether or not a review is pending (0.12: a submit compares the keys before and after its own saves).
func (b Book) MaintenanceKeys() (map[string]MaintenanceTask, error) {
	b = b.scopedRead()
	pages, _, err := b.pages()
	if err != nil {
		return nil, err
	}
	valid := []Page{}
	for _, p := range pages {
		if len(b.sourceIssues(p)) == 0 {
			valid = append(valid, p)
		}
	}
	out := map[string]MaintenanceTask{}
	tasks, err := b.maintenanceTasks(valid)
	if err != nil {
		return nil, err
	}
	for _, task := range tasks {
		out[task.PageID] = task
	}
	return out, nil
}

// A helpful assessment can remove unused evidence from a review. A subset of already reviewed evidence is not new work.
func hasNewFeedback(current, reviewed []string) bool {
	for _, key := range current {
		if _, found := slices.BinarySearch(reviewed, key); !found {
			return true
		}
	}
	return false
}

func sameMaintenanceContent(previous maintenanceCheckpoint, task MaintenanceTask) bool {
	if previous.BasisKey != "" && task.BasisKey != "" {
		return previous.Revision == task.Revision && previous.BasisKey == task.BasisKey
	}
	// Older checkpoints lack the content comparison evidence. Preserve their
	// existing exact-version behavior until a real review records that evidence.
	key := previous.ContentKey
	if key == "" {
		key = previous.Key
	}
	return key == task.ContentKey
}

func (b Book) Maintenance() ([]MaintenanceTask, error) {
	return b.maintenance(nil, false)
}

// MaintenanceForPages applies the page selection before the two-review limit.
func (b Book) MaintenanceForPages(ids []string) ([]MaintenanceTask, error) {
	if len(ids) == 0 {
		return []MaintenanceTask{}, nil
	}
	return b.maintenance(ids, false)
}

// OutcomeMaintenance returns pending reviews only for the procedures just used.
// It shares checkpoints with ordinary maintenance, so retries do not reopen it.
func (b Book) OutcomeMaintenance(ids []string) ([]MaintenanceTask, error) {
	if len(ids) == 0 {
		return []MaintenanceTask{}, nil
	}
	return b.maintenance(ids, true)
}

// PendingForPages is the pages among ids that have a review to record, all of them: MaintenanceForPages names two at a time, and asking
// again for the rest works the whole maintenance out again. The tasks are as the maintenance makes them, but not made ready to be
// handed out (the evidence of a delivery is not expanded), so a caller reads which pages they are for.
func (b Book) PendingForPages(ids []string) ([]MaintenanceTask, error) {
	if len(ids) == 0 {
		return []MaintenanceTask{}, nil
	}
	pending, _, err := b.scopedRead().pendingMaintenance(ids, false)
	return pending, err
}

func (b Book) maintenance(ids []string, outcomesOnly bool) ([]MaintenanceTask, error) {
	b = b.scopedRead()
	pending, valid, err := b.pendingMaintenance(ids, outcomesOnly)
	if err != nil {
		return nil, err
	}
	return b.listMaintenance(pending, valid), nil
}

// pendingMaintenance is every task that has a reason to be reviewed now, in the order they are handed out, with the pages the tasks were
// made of (those whose sources check out). b is bound to its namespace (scopedRead).
func (b Book) pendingMaintenance(ids []string, outcomesOnly bool) ([]MaintenanceTask, []Page, error) {
	pages, issues, err := b.pages()
	if err != nil {
		return nil, nil, err
	}
	if ids != nil && !outcomesOnly {
		// Maintain also rejects unreadable pages: their relationships are unknown.
		if len(issues) > 0 {
			return nil, nil, fmt.Errorf("wiki page %s is unreadable or changed; restore it or inspect wiki lint before reviewing", issues[0].Page)
		}
		known := map[string]Page{}
		for _, p := range pages {
			known[p.ID] = p
		}
		for _, id := range ids {
			p, exists := known[id]
			if !exists {
				return nil, nil, fmt.Errorf("selected page %s is missing; restore its current article before reviewing", id)
			}
			if p.Gone() {
				continue
			}
			required := append([]string{id}, p.Related...)
			required = append(required, p.Replaces...)
			for _, other := range pages {
				if slices.Contains(other.Related, id) || slices.Contains(other.Replaces, id) {
					required = append(required, other.ID)
				}
			}
			for _, relatedID := range required {
				related, exists := known[relatedID]
				if !exists {
					return nil, nil, fmt.Errorf("related page %s is missing; restore it before reviewing page %s", relatedID, id)
				}
				if len(b.sourceIssues(related)) > 0 {
					return nil, nil, fmt.Errorf("page %s has unreadable or changed sources; restore them before reviewing page %s", relatedID, id)
				}
			}
		}
	}
	if len(pages) == 0 {
		return []MaintenanceTask{}, nil, nil
	}
	dir, err := b.directory(false, "pages")
	if err != nil {
		return nil, nil, err
	}
	checkpoints, err := readCheckpoints(dir)
	if err != nil {
		return nil, nil, err
	}
	valid := []Page{}
	for _, p := range pages {
		if len(b.sourceIssues(p)) == 0 {
			valid = append(valid, p)
		}
	}
	tasks, err := b.maintenanceTasks(valid)
	if err != nil {
		return nil, nil, err
	}
	return pendingOfTasks(tasks, valid, checkpoints, ids, outcomesOnly), valid, nil
}

// pendingOfTasks is the tasks that have a reason to be reviewed now (the reasons are put on them), in the order they are handed out:
// never reviewed, changed since the review (the page or a page it links to), new evidence, 30 days since the review, or a structural
// reason the recorded review lacks. tasks are the tasks of the pages whose sources check out (valid, the pages they were made of),
// checkpoints the recorded reviews; ids, when not nil, keeps the tasks of those pages, and outcomesOnly the ones with a report to read.
func pendingOfTasks(tasks []MaintenanceTask, valid []Page, checkpoints map[string]maintenanceCheckpoint, ids []string, outcomesOnly bool) []MaintenanceTask {
	pending := []MaintenanceTask{}
	for _, task := range tasks {
		if ids != nil && !slices.Contains(ids, task.PageID) || outcomesOnly && task.OutcomeTotal == 0 {
			continue
		}
		previous, seen := checkpoints[task.PageID]
		sameContent := sameMaintenanceContent(previous, task)
		switch {
		case !seen:
			task.Reasons = []string{"unreviewed"}
		case previous.Key != task.Key && (!sameContent || hasNewFeedback(task.FeedbackKeys, previous.FeedbackKeys)):
			if !sameContent {
				task.Reasons = []string{"page-or-related-changed"}
			}
		case time.Since(previous.At) >= 30*24*time.Hour:
			task.Reasons = []string{"periodic"}
		case hasNewStructure(task.structure, previous.Structure):
			// The article is here for its structural reasons alone; they are added below, after the reasons of the feedback.
		default:
			continue
		}
		task.settleDelivery(previous, seen)
		lead, tail := task.labels(taskBodyIsEmpty(valid, task.PageID))
		task.Reasons = append(append(lead, task.Reasons...), tail...)
		pending = append(pending, task)
	}
	sort.SliceStable(pending, func(i, j int) bool {
		a, b := pending[i], pending[j]
		if (a.OutcomeTotal > 0) != (b.OutcomeTotal > 0) {
			return a.OutcomeTotal > 0
		}
		if (a.MissedTotal > 0) != (b.MissedTotal > 0) {
			return a.MissedTotal > 0
		}
		if (a.FeedbackTotal > 0) != (b.FeedbackTotal > 0) {
			return a.FeedbackTotal > 0
		}
		ca, cb := a.Reasons[0] == "page-or-related-changed", b.Reasons[0] == "page-or-related-changed"
		if ca != cb {
			return ca
		}
		return checkpoints[a.PageID].At.Before(checkpoints[b.PageID].At)
	})
	return pending
}

// listMaintenance is the tasks of pending that one answer carries.
func (b Book) listMaintenance(pending []MaintenanceTask, valid []Page) []MaintenanceTask {
	// The list carries two tasks. One saved source that can no longer be read must not hide every other task: a task
	// whose report cannot be checked stays listed, with that report named as unreadable. Such a task cannot be reviewed
	// until its sources are recovered, so while other work waits it takes at most one of the two places.
	listed, held := []MaintenanceTask{}, []MaintenanceTask{}
	for i := range pending {
		if len(listed) == 2 {
			break
		}
		readable := true
		for _, p := range valid {
			if p.ID == pending[i].PageID {
				readable = b.expandOutcomeReview(&pending[i], p) == nil
				break
			}
		}
		if !readable && slices.ContainsFunc(listed, unreadableTask) {
			held = append(held, pending[i])
			continue
		}
		listed = append(listed, pending[i])
	}
	for _, task := range held {
		if len(listed) < 2 {
			listed = append(listed, task)
		}
	}
	return listed
}

// settleDelivery drops the delivery assessments a recorded review already settled. They are kept across revisions, so an edit or the
// periodic review would otherwise ask about the same evidence again; the key still covers them. Both the tasks of the usual maintenance
// and the tasks of the memory upgrade go through it, so an article shows the same evidence in both.
func (task *MaintenanceTask) settleDelivery(previous maintenanceCheckpoint, seen bool) {
	if seen && !hasNewFeedback(task.deliveryKeys, previous.FeedbackKeys) {
		task.Feedback, task.FeedbackTotal = nil, 0
	}
}

// labels are the reasons that name what a task carries besides why the article is here: lead (the evidence, the premise first) goes
// before the reason it is here for, tail (the structural reasons, then unlinked and summary-only) after it. The usual maintenance and the
// memory upgrade both put them around their own reason (a review, a change or the upgrade), so the same article is given the same labels
// wherever its task is handed out.
func (task MaintenanceTask) labels(bodyEmpty bool) (lead, tail []string) {
	lead = []string{}
	for _, evidence := range []struct {
		has    bool
		reason string
	}{{len(task.ChangedFiles) > 0, "premise-changed"}, {task.MissedTotal > 0, "missed-delivery"}, {task.OutcomeTotal > 0, "outcome-feedback"}, {task.FeedbackTotal > 0, "delivery-feedback"}} {
		if evidence.has {
			lead = append(lead, evidence.reason)
		}
	}
	tail = append([]string{}, task.structure...)
	if len(task.Dependencies) == 0 {
		tail = append(tail, "unlinked")
	}
	if bodyEmpty {
		tail = append(tail, "summary-only")
	}
	return lead, tail
}

// taskBodyIsEmpty says whether the article of the task has no body (a summary only). The pages are the ones the tasks were made of.
func taskBodyIsEmpty(pages []Page, id string) bool {
	for _, p := range pages {
		if p.ID == id {
			return p.Body == ""
		}
	}
	return false
}

func unreadableTask(task MaintenanceTask) bool {
	return slices.ContainsFunc(task.Outcomes, func(o OutcomeReview) bool { return o.Outcome.unreadable })
}

// reasonTooLong is the refusal of a review or blocked reason that is over the limit: it says how long the reason sent was, so the agent
// shortens it instead of looking for a missing field.
func reasonTooLong(reason string) error {
	if len(reason) <= 1000 {
		return nil
	}
	return fmt.Errorf("the reason is %d bytes and a reason takes up to 1000 bytes: shorten the reason and send the same ref again", len(reason))
}

func (b Book) Maintain(review MaintenanceReview) (MaintenanceReview, error) {
	if err := reasonTooLong(review.Reason); err != nil {
		return review, err
	}
	if !idPattern.MatchString(review.PageID) || !idPattern.MatchString(review.Revision) || !idPattern.MatchString(review.Key) || strings.TrimSpace(review.Reason) == "" || len(review.Reason) > 1000 || !utf8.ValidString(review.Reason) {
		return review, errors.New("a review needs the reviewed page, revision, key and a reason (up to 1000 bytes)")
	}
	dir, err := b.directory(false, "pages")
	if err != nil {
		return review, err
	}
	unlock, err := lock(dir)
	if err != nil {
		return review, err
	}
	defer unlock()
	pages, issues, err := b.pages()
	if err != nil || len(issues) > 0 {
		return review, errors.New("cannot check the state of the page")
	}
	// the key is computed over the same pages the query computes it over (those whose sources check out), or a page whose related page
	// lost its source could never be reviewed: the query's key and this key would come from different sets (audit B of 0.12)
	valid := []Page{}
	for _, p := range pages {
		if len(b.sourceIssues(p)) == 0 {
			valid = append(valid, p)
		} else if p.ID == review.PageID {
			return review, errors.New("a page whose sources cannot be checked is not marked as reviewed") // the real reason, not "changed" (confirmation audit 1)
		}
	}
	var selected *MaintenanceTask
	tasks, err := b.maintenanceTasks(valid)
	if err != nil {
		return review, err
	}
	for _, task := range tasks {
		if task.PageID == review.PageID {
			t := task
			selected = &t
		}
	}
	if selected == nil || selected.Key != review.Key || selected.Revision != review.Revision {
		return review, errors.New("the page, related knowledge, delivery feedback or execution evidence changed; read it again before recording the review")
	}
	for _, p := range pages {
		if p.ID == review.PageID || selected.Dependencies[p.ID] != "" {
			if len(b.sourceIssues(p)) > 0 {
				return review, errors.New("a page whose sources cannot be checked is not marked as reviewed")
			}
			if p.ID == review.PageID {
				if err := b.expandOutcomeReview(selected, p); err != nil {
					return review, err
				}
			}
		}
	}
	checkpoints, err := readCheckpoints(dir)
	if err != nil {
		return review, err
	}
	if old, ok := checkpoints[review.PageID]; ok && old.Key == review.Key && old.Reason == review.Reason && time.Since(old.At) < 30*24*time.Hour && !hasNewStructure(selected.structure, old.Structure) {
		return review, recordMemoryUpgradeReview(dir, review)
	}
	checkpoints[review.PageID] = maintenanceCheckpoint{MaintenanceReview: review, At: time.Now().UTC(), ContentKey: selected.ContentKey, BasisKey: selected.BasisKey, FeedbackKeys: selected.FeedbackKeys, Structure: selected.structure}
	data, _ := json.Marshal(checkpoints)
	if err := writeFile(filepath.Join(dir, ".maintenance.json"), data); err != nil {
		return review, err
	}
	if err := logEvent(dir, "maintain "+review.PageID+"@"+review.Key); err != nil {
		return review, err
	}
	return review, recordMemoryUpgradeReview(dir, review)
}
