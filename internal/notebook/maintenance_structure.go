package notebook

import "slices"

// The structural reasons a maintenance task can carry. They say that the article does not fit the shape the index and the preparation
// reply rely on (a scene that two or more articles share, a kind and a scene, links to live articles). They are prompts for
// inspection, like "unlinked": a review that changes nothing is a valid answer, and recording it settles the reason.
const (
	reasonSceneAlone   = "scene-alone"  // a live article that stands alone in its scene while the wiki has topics
	reasonUnclassified = "unclassified" // a live article without a kind or a scene
	reasonRelatedGone  = "related-gone" // a live article that links to an article that is not live
	maintenanceScenes  = 12             // how many topics a task names as the places to move an article to
)

// addStructure gives every task of a live article the structural reasons it has now, with what the review needs to fix them: the topics
// of the wiki (Scenes, for scene-alone and unclassified) and the links that lead nowhere (RelatedGone). pages are the pages whose sources
// check out, all every stored page, and retired the ids another page replaces, so the live pages are the ones liveOf gives (not gone, not
// replaced, sources intact) without reading the sources a second time. The topics and the lonely and unfiled articles are the ones
// groupTopics makes of them, as the index does, so the index and the reasons never disagree. A link leads nowhere when its article is
// withdrawn, deleted, replaced or not in the wiki; an article that only has broken sources does not count (restoring the sources brings it
// back, and the review is refused for them, so telling the agent to remove the link would send it to a review it cannot record). A wiki
// with no topic gives no scene-alone: with few articles every one would stand alone. Tasks of articles that are not live (a retired
// article an upgrade still reviews) get nothing.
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
	leadsNowhere := func(id string) bool {
		p, exists := stored[id]
		return !exists || p.Gone() || retired[id]
	}
	topics, alone, unclassified := groupTopics(live)
	scenes := sceneCounts(topics)
	scenes = scenes[:min(len(scenes), maintenanceScenes)]
	idsOf := func(group []Page) map[string]bool {
		ids := make(map[string]bool, len(group))
		for _, p := range group {
			ids[p.ID] = true
		}
		return ids
	}
	lonely, unfiled := idsOf(alone), idsOf(unclassified)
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
		if len(task.structure) > 0 && len(scenes) > 0 {
			task.Scenes = slices.Clone(scenes)
		}
		for _, id := range p.Related {
			if leadsNowhere(id) && !slices.Contains(task.RelatedGone, id) {
				task.RelatedGone = append(task.RelatedGone, id)
			}
		}
		if len(task.RelatedGone) > 0 {
			task.structure = append(task.structure, reasonRelatedGone)
		}
	}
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
