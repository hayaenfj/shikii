package notebook

import (
	"encoding/json"
	"slices"
	"strings"
)

// reviewRefPrefix opens the ref a wiki patch or wiki classify gives for the review of the article it just saved.
const reviewRefPrefix = "review:"

// ReviewRef is the ref that records the review of the task's article at the revision and key it has now: review:<id>@<revision>:<key>.
// A patch or a classify gives it in its reply (maintenance_ref), so an agent that fixed an article it was handed for review records
// that review with what it just saw, in one call. The ref carries what a prepared one holds on the receipt (page, revision, key), and
// nothing more: Maintain still refuses it when the page, a page it links to, or its evidence changed since. What was there before the
// ref was made is the work's to check against what it handed out (Surroundings.Allows): the key of the saved article covers the pages
// it links to and its evidence as they are, so it cannot tell a change that came after the agent read the article from one that did not.
func (t MaintenanceTask) ReviewRef() string {
	return reviewRefPrefix + t.PageID + "@" + t.Revision + ":" + t.Key
}

// ParseReviewRef reads what ReviewRef wrote. It is false for any other text, and for ids that are not 16 lowercase hexadecimal digits.
func ParseReviewRef(ref string) (MaintenanceReview, bool) {
	rest, ok := strings.CutPrefix(ref, reviewRefPrefix)
	if !ok {
		return MaintenanceReview{}, false
	}
	id, rest, ok := strings.Cut(rest, "@")
	if !ok {
		return MaintenanceReview{}, false
	}
	revision, key, ok := strings.Cut(rest, ":")
	if !ok || !idPattern.MatchString(id) || !idPattern.MatchString(revision) || !idPattern.MatchString(key) {
		return MaintenanceReview{}, false
	}
	return MaintenanceReview{PageID: id, Revision: revision, Key: key}, true
}

// SavedReviewRef is the ref for the review of article id at revision, as it is now, when the article is at that revision and still has a
// review to record: the one task the maintenance holds for it. It is empty when none is pending, when the maintenance cannot be worked out,
// or when the article is at another revision (another save came between the save the caller made and this call: the ref names what the
// caller's reply does not hold). The save is already done: a reply without the ref is still right, and the agent reads the article again.
func (b Book) SavedReviewRef(id, revision string) string {
	tasks, err := b.PendingForPages([]string{id})
	if err != nil || len(tasks) != 1 || tasks[0].Revision != revision {
		return ""
	}
	return tasks[0].ReviewRef()
}

// seenEvidenceMax is how many keys of evidence a work keeps of what it handed out (Kept). A task with more keeps the first ones: what is
// left out can only make Allows refuse more, never less.
const seenEvidenceMax = 32

// Surroundings is what a task's key holds besides the article's own revision, as the work saw it when it handed the task out: the
// revisions of the pages the article is linked with (the task's dependencies), the pages that link to it, the keys of the evidence it
// carries (delivery feedback, missed deliveries, outcome reports) and the premise files that changed. A work remembers it with the refs it
// prepares. A review ref of a patch or classify reply is taken for an article the work handed out only when Allows says that what came
// after the hand-out is what that patch or classify can change.
type Surroundings struct {
	Links    map[string]string `json:"links,omitempty"`    // page id -> revision of the pages the article links to or is linked from
	In       []string          `json:"in,omitempty"`       // the pages that link to the article, sorted: the ones among Links that its own patch cannot add or take out
	Evidence []string          `json:"evidence,omitempty"` // the keys of the evidence of the task, sorted, at most seenEvidenceMax
	Premises string            `json:"premises,omitempty"` // the hash of the premise files that changed; empty when none did
}

// Surroundings reads the task's surroundings.
func (t MaintenanceTask) Surroundings() Surroundings {
	s := Surroundings{Links: map[string]string{}, In: slices.Clone(t.linksIn)}
	slices.Sort(s.In)
	s.In = slices.Compact(s.In)
	for id, revision := range t.Dependencies {
		s.Links[id] = revision
	}
	s.Evidence = slices.Clone(t.FeedbackKeys)
	slices.Sort(s.Evidence)
	if len(t.ChangedFiles) > 0 {
		data, _ := json.Marshal(t.ChangedFiles)
		s.Premises = digest(data)[:16]
	}
	return s
}

// Kept is s as a work remembers it with the ref it hands out: the evidence cut to seenEvidenceMax keys.
func (s Surroundings) Kept() Surroundings {
	if len(s.Evidence) > seenEvidenceMax {
		s.Evidence = s.Evidence[:seenEvidenceMax]
	}
	return s
}

// Allows says whether now differs from s only in what a patch or a classify of the article itself changes: the article's own revision
// (not compared) and the pages that only the article links to, which its patch may add or take out. Everything else is what it was: the
// revision of every page that stays linked with it, the set of the pages that link to it, the premise files that changed, and the
// evidence (which may go away: an assessment of the old revision does not follow the new one, but none may be new).
func (s Surroundings) Allows(now Surroundings) bool {
	if !slices.Equal(s.In, now.In) {
		return false
	}
	for id, revision := range now.Links {
		if had, ok := s.Links[id]; ok && had != revision {
			return false
		}
	}
	for _, key := range now.Evidence {
		if !slices.Contains(s.Evidence, key) {
			return false
		}
	}
	return s.Premises == now.Premises
}
