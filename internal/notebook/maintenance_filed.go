package notebook

import (
	"errors"
	"slices"
)

// filedWalkMax is how many revisions of a page the walk back reads to find the one before it was linked with an article.
const filedWalkMax = 64

// OnlyFiledSince says whether the key the task has now differs from the one a work handed it out with (seen are the surroundings it
// kept then) only because pages linked with the article were saved again without a change the article reads: their scene, kind, links,
// reason of the change or sources (readContentIsSame, the judgement that leaves the recorded review of a linked article in force when
// the neighbour is filed again, maintenance_carry.go). The carry moves a review that was recorded; this is the same judgement for a review
// that was handed out and is not recorded yet, which the carry cannot reach.
//
// It is false for anything it cannot show: another revision of the article itself is the caller's to refuse before asking; the premise
// files and the evidence must be what they were (a work keeps at most seenEvidenceMax keys, so an article with more is never equal);
// a linked page that was read differently since (or is new, or cannot be read) is read again; so is a key that differs for no reason that
// the surroundings name. A page that was linked after the hand-out is compared with the revision it had before the link (revisionBeforeLink).
func (b Book) OnlyFiledSince(seen Surroundings, now MaintenanceTask) bool {
	return b.FilingJudge().OnlyFiledSince(seen, now)
}

// FilingJudge judges, for the reviews of one record, the two questions that Book.OnlyFiledSince and Book.AllowsFiled answer, with one
// reading of the wiki for all of them: the first judgement that needs the pages reads them, and the later ones of the record take that
// reading (a failed read too: it is not tried again). A record has one judge and drops it at its end, and no Book keeps one, so a later
// save is never judged against pages read before it. Book.OnlyFiledSince and Book.AllowsFiled make a judge of their own for each call,
// which reads the wiki every time, as they did before.
type FilingJudge struct {
	book  Book
	read  bool
	pages map[string]Page // by id; nil when the wiki cannot be read as a whole
}

// FilingJudge is a judge that has not read the wiki yet.
func (b Book) FilingJudge() *FilingJudge { return &FilingJudge{book: b.scopedRead()} }

// OnlyFiledSince is Book.OnlyFiledSince with the judge's one reading of the wiki.
func (j *FilingJudge) OnlyFiledSince(seen Surroundings, now MaintenanceTask) bool {
	around := now.Surroundings()
	if seen.Premises != around.Premises || !slices.Equal(seen.Evidence, around.Evidence) {
		return false
	}
	changed := []string{}
	for id, revision := range seen.Links {
		if around.Links[id] != revision {
			changed = append(changed, id)
		}
	}
	for id, revision := range around.Links {
		if seen.Links[id] != revision && !slices.Contains(changed, id) {
			changed = append(changed, id)
		}
	}
	if len(changed) == 0 {
		return false // the key differs and no linked page does: something the surroundings do not hold
	}
	return j.neighboursFiled(seen, now.PageID, changed)
}

// AllowsFiled is Surroundings.Allows for the review ref of a patch or a classify reply, with one more thing allowed: a page linked with the
// article that was only filed again since the work handed it out (OnlyFiledSince judges it the same way), when it changed (it is linked
// with the article now and was before) or when it began or stopped linking to the article (an incoming link put in or taken out). What
// the article's own save may change stays as Allows has it: its own revision (not compared), the pages that only it links to, the
// premise files (equal) and the evidence (none that is new). It is false when it finds nothing to judge: then Allows has the answer.
func (b Book) AllowsFiled(seen Surroundings, now MaintenanceTask) bool {
	return b.FilingJudge().AllowsFiled(seen, now)
}

// AllowsFiled is Book.AllowsFiled with the judge's one reading of the wiki.
func (j *FilingJudge) AllowsFiled(seen Surroundings, now MaintenanceTask) bool {
	around := now.Surroundings()
	if seen.Premises != around.Premises {
		return false
	}
	for _, key := range around.Evidence {
		if !slices.Contains(seen.Evidence, key) {
			return false
		}
	}
	changed := []string{}
	for id, revision := range around.Links {
		if had, linked := seen.Links[id]; linked && had != revision {
			changed = append(changed, id)
		}
	}
	for _, id := range seen.In {
		if !slices.Contains(around.In, id) && !slices.Contains(changed, id) {
			changed = append(changed, id)
		}
	}
	for _, id := range around.In {
		if !slices.Contains(seen.In, id) && !slices.Contains(changed, id) {
			changed = append(changed, id)
		}
	}
	if len(changed) == 0 {
		return false
	}
	return j.neighboursFiled(seen, now.PageID, changed)
}

// neighboursFiled says whether every page of ids, which is linked with the article (or was), was only filed again since a work handed the
// article out: its revision then (in seen.Links) read the same as it does now (readContentIsSame), or, for a page that was not linked then,
// the last revision before it linked with the article does.
func (j *FilingJudge) neighboursFiled(seen Surroundings, article string, ids []string) bool {
	b := j.book
	if !j.read {
		j.read = true
		if pages, issues, err := b.pages(); err == nil && len(issues) == 0 {
			j.pages = map[string]Page{}
			for _, p := range pages {
				j.pages[p.ID] = p
			}
		}
	}
	if j.pages == nil {
		return false
	}
	for _, id := range ids {
		current, ok := j.pages[id]
		if !ok || len(b.sourceIssues(current)) > 0 {
			return false
		}
		var before Page
		var err error
		if was, linked := seen.Links[id]; linked {
			if current.Revision == was {
				return false // the page is the one it was, and the link is not: not a filing of the page
			}
			before, err = b.readRevision("lesson:" + id + "@" + was)
		} else {
			before, err = b.revisionBeforeLink(current, article)
		}
		if err != nil || !readContentIsSame(before, current) {
			return false
		}
	}
	return true
}

// revisionBeforeLink reads back the revisions of page until one does not link with target (its related or replaces), and returns it. It is
// an error when the page links with target in the first revision it has, when the walk is longer than filedWalkMax, or when a revision
// cannot be read, and when page itself does not link with target (the link is the other end's, which is not what changed).
func (b Book) revisionBeforeLink(page Page, target string) (Page, error) {
	links := func(p Page) bool { return slices.Contains(p.Related, target) || slices.Contains(p.Replaces, target) }
	if !links(page) {
		return Page{}, errors.New("the link is not the page's own")
	}
	for i := 0; i < filedWalkMax && links(page); i++ {
		if page.Previous == "" {
			return Page{}, errors.New("the page was made with the link")
		}
		earlier, err := b.readRevision("lesson:" + page.ID + "@" + page.Previous)
		if err != nil {
			return Page{}, err
		}
		page = earlier
	}
	if links(page) {
		return Page{}, errors.New("the link is older than the walk back reads")
	}
	return page, nil
}
