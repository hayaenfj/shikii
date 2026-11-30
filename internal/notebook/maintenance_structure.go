package notebook

import (
	"regexp"
	"slices"
)

// The structural reasons a maintenance task can carry. They say that the article does not fit the shape the index and the preparation
// reply rely on (a scene that two or more articles share, a kind and a scene, links to live articles). They are prompts for
// inspection, like "unlinked": a review that changes nothing is a valid answer, and recording it settles the reason.
const (
	reasonSceneAlone     = "scene-alone"     // a live article that stands alone in its scene while the wiki has topics
	reasonUnclassified   = "unclassified"    // a live article without a kind or a scene
	reasonRelatedGone    = "related-gone"    // a live article that links to an article that is not live
	reasonRelatedMissing = "related-missing" // a live article whose text names a live article (lesson:<id>) that its related does not hold
	reasonSceneSplit     = "scene-split"     // a minority of its kind in a topic, while a topic that names the same things gathers the kind in the wiki (topicScenes.splitsOf)
	maintenanceScenes    = 12                // how many topics a task names as the places to move an article to
)

// GoneLink is a link of an article that leads nowhere, with what the other end is now: Status is withdrawn, deleted, replaced or missing
// (not in the wiki); Title is the title it had, when the wiki still holds it; ReplacedBy is the article that replaced it, when one did.
type GoneLink struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Title      string `json:"title,omitempty"`
	ReplacedBy string `json:"replaced_by,omitempty"`
}

// MentionedArticle is a live article the text of another names but does not link to.
type MentionedArticle struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// addStructure gives every task of a live article the structural reasons it has now, with what the review needs to fix them: the topics
// of the wiki (Scenes, for scene-alone, unclassified and scene-split), the links that lead nowhere (RelatedGone) and the articles the text
// names without a link (RelatedMissing). pages are the pages whose sources check out, all every stored page, and retired the ids another
// page replaces, so the live pages are the ones liveOf gives (not gone, not replaced, sources intact) without reading the sources a
// second time. The topics and the lonely and unfiled articles are the ones groupTopics makes of them, as the index does, so the index and
// the reasons never disagree. A link leads nowhere when its article is withdrawn, deleted, replaced or not in the wiki; an article that
// only has broken sources does not count (restoring the sources brings it back, and the review is refused for them, so telling the agent
// to remove the link would send it to a review it cannot record). A wiki with no topic gives no scene-alone: with few articles every one
// would stand alone. The topics are named in the order that suits the article (topicScenes.ordered). Tasks of articles that are not live
// (a retired article an upgrade still reviews) get nothing.
func addStructure(tasks []MaintenanceTask, pages, all []Page, retired map[string]bool) {
	live := make([]Page, 0, len(pages))
	byID := make(map[string]Page, len(pages))
	for _, p := range pages {
		if !p.Gone() && !retired[p.ID] {
			live = append(live, p)
			byID[p.ID] = p
		}
	}
	stored := make(map[string]Page, len(all))
	for _, p := range all {
		stored[p.ID] = p
	}
	topics, alone, unclassified := groupTopics(live)
	scenes := newTopicScenes(topics, alone, unclassified)
	idsOf := func(group []Page) map[string]bool {
		ids := make(map[string]bool, len(group))
		for _, p := range group {
			ids[p.ID] = true
		}
		return ids
	}
	lonely, unfiled := idsOf(alone), idsOf(unclassified)
	topicOf := map[string]int{}
	for i, t := range topics {
		for _, p := range t.pages {
			topicOf[p.ID] = i
		}
	}
	type splitKey struct {
		topic int
		kind  string
	}
	splits := map[splitKey][]int{} // the topics that hold more of a kind than a topic does, by that topic and the kind
	splitsOf := func(topic int, kind string) []int {
		key := splitKey{topic, kind}
		if found, ok := splits[key]; ok {
			return found
		}
		splits[key] = scenes.splitsOf(topic, kind)
		return splits[key]
	}
	for i := range tasks {
		task := &tasks[i]
		p, isLive := byID[task.PageID]
		if !isLive {
			continue
		}
		switch {
		case len(topics) > 0 && lonely[p.ID]:
			task.structure = append(task.structure, reasonSceneAlone)
		case unfiled[p.ID]:
			task.structure = append(task.structure, reasonUnclassified)
		}
		if len(task.structure) > 0 && len(topics) > 0 {
			task.Scenes = scenes.named(p.Scene, nil)
		}
		for _, id := range p.Related {
			if link, gone := goneLinkOf(id, stored, byID, retired); gone && !slices.ContainsFunc(task.RelatedGone, func(g GoneLink) bool { return g.ID == id }) {
				task.RelatedGone = append(task.RelatedGone, link)
			}
		}
		if len(task.RelatedGone) > 0 {
			task.structure = append(task.structure, reasonRelatedGone)
		}
		for _, id := range mentionedArticles(p) {
			if other, live := byID[id]; live && id != p.ID && !slices.Contains(p.Related, id) {
				task.RelatedMissing = append(task.RelatedMissing, MentionedArticle{ID: id, Title: other.Title})
			}
		}
		if len(task.RelatedMissing) > 0 {
			task.structure = append(task.structure, reasonRelatedMissing)
		}
		if topic, filed := topicOf[p.ID]; filed {
			if lead := splitsOf(topic, p.Kind); len(lead) > 0 {
				task.structure = append(task.structure, reasonSceneSplit)
				task.Scenes = scenes.named(p.Scene, lead)
			}
		}
	}
}

// goneLinkOf says what the article id, which a related list names, is now when it is not a live article: not in the wiki (missing),
// replaced (by the live article that took its place, when there is one), or withdrawn or deleted. It is false for a live article, and for
// one whose sources are only broken (it is in stored and not gone or retired, but not in live).
func goneLinkOf(id string, stored, live map[string]Page, retired map[string]bool) (GoneLink, bool) {
	p, exists := stored[id]
	switch {
	case !exists:
		return GoneLink{ID: id, Status: "missing"}, true
	case retired[id]:
		return GoneLink{ID: id, Status: "replaced", Title: p.Title, ReplacedBy: liveReplacement(id, stored, live)}, true
	case p.Gone():
		return GoneLink{ID: id, Status: p.Status, Title: p.Title}, true
	}
	return GoneLink{}, false
}

// liveReplacement is the live article that took the place of id: one that replaces it, or else one that replaces an article that replaces
// it, and so on (the nearest ones first, the smallest id of them, so the answer does not change from one run to the next). It is empty
// when no live article took its place: an article that is itself withdrawn or replaced is no place to link to. Each article is looked at
// once, so replacements that go round in a circle end the search.
func liveReplacement(id string, stored, live map[string]Page) string {
	seen, level := map[string]bool{id: true}, []string{id}
	for len(level) > 0 {
		next, best := []string{}, ""
		for other, p := range stored {
			if seen[other] || !slices.ContainsFunc(level, func(old string) bool { return slices.Contains(p.Replaces, old) }) {
				continue
			}
			seen[other] = true
			next = append(next, other)
			if _, alive := live[other]; alive && (best == "" || other < best) {
				best = other
			}
		}
		if best != "" {
			return best
		}
		level = next
	}
	return ""
}

// namedArticle matches lesson:<id> (the id is 16 lowercase hexadecimal digits, or a longer run, which is no article), with or without
// @revision after it.
var namedArticle = regexp.MustCompile(`lesson:([0-9a-f]+)`)

// mentionedArticles are the ids of the articles the lesson and the body of p name as lesson:<id>, each once, in the order of the text.
func mentionedArticles(p Page) []string {
	out := []string{}
	for _, text := range []string{p.Lesson, p.Body} {
		for _, found := range namedArticle.FindAllStringSubmatch(text, -1) {
			if id := found[1]; idPattern.MatchString(id) && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// hasNewStructure reports whether the task has a structural reason the recorded review did not have. A record from before the reasons
// existed remembers none, so an article that has one gets one more review, and recording it settles the reason.
func hasNewStructure(current, recorded []string) bool {
	for _, reason := range current {
		if !slices.Contains(recorded, reason) {
			return true
		}
	}
	return false
}
