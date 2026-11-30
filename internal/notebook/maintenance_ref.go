package notebook

import "strings"

// reviewRefPrefix opens the ref a wiki patch or wiki classify gives for the review of the article it just saved.
const reviewRefPrefix = "review:"

// ReviewRef is the ref that records the review of the task's article at the revision and key it has now: review:<id>@<revision>:<key>.
// A patch or a classify gives it in its reply (maintenance_ref), so an agent that fixed an article it was handed for review records
// that review with what it just saw, in one call. The ref carries what a prepared one holds on the receipt (page, revision, key), and
// nothing more: Maintain still refuses it when the page, a page it links to, or its evidence changed since, so an article that someone
// else changed is not marked as reviewed by it.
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

// SavedReviewRef is the ref for the review of article id as it is now, when the article still has a review to record: the one task the
// maintenance holds for it. It is empty when none is pending or the maintenance cannot be worked out (the save is already done: a reply
// without the ref is still right, and the agent reads the article again as before).
func (b Book) SavedReviewRef(id string) string {
	tasks, err := b.PendingForPages([]string{id})
	if err != nil || len(tasks) != 1 {
		return ""
	}
	return tasks[0].ReviewRef()
}
