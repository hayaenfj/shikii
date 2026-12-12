package main

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/hayaenfj/shikii/internal/store"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// Conversation originals and observations share a fixed encoded source budget.
const workSourceBudget = 128 << 10

type preparedWorkSource struct {
	Material map[string]any
	Query    map[string]any
	Complete bool
	Notice   string
}

// prepareWorkSource reads originals independently of whether scoring is pending.
// A source that cannot be read completely has a concrete, paged read path and no
// writable alias. The deeper operations can record unknown when facts are absent.
func prepareWorkSource(book notebook.Book, id string) preparedWorkSource {
	result := preparedWorkSource{Query: map[string]any{"operation": "query", "sources": []string{id}}}
	material, err := book.ReadSources([]string{id})
	if err != nil {
		result.Material = map[string]any{"source_id": id, "error": err.Error()}
		result.Notice = "The source could not be read. Inspect source_query with shikii_wiki or wiki query, resolve the missing evidence, and use individual reflect/wiki operations; do not judge this as a complete conversation."
		return result
	}
	result.Material = material
	missing := workUnretainedConversationFields(material)
	if len(missing) > 0 {
		material["text_status"] = missing
	}
	data, _ := json.Marshal(material)
	if len(data) > workSourceBudget {
		page, e := book.ReadSourcesPage([]string{id}, "")
		if e != nil {
			result.Material = map[string]any{"source_id": id, "error": e.Error()}
		} else {
			result.Material = page
			if len(missing) > 0 {
				result.Material["text_status"] = missing
			}
			if cursor, ok := page["next_cursor"].(string); ok && cursor != "" {
				result.Query["cursor"] = cursor
			}
		}
		result.Notice = "This source exceeds the 128 KiB encoded preparation budget. The supplied source is partial. Continue source_query with shikii_wiki, or wiki query with the source id and continue:<cursor>. For conversation originals, join original_part.json pieces in order and parse the combined JSON. For observations, order by observation_part.from and join observations[].content, including the last part. After reading all parts, use individual reflect/wiki operations. Do not judge the shortened material. If text_status names an unretained original, paging cannot restore that missing tail; read a verified host conversation or preserve unknown."
		return result
	}
	for _, originals := range material["originals"].(map[string][]notebook.Original) {
		for _, original := range originals {
			if len(original.Status) > 0 {
				result.Notice = "Saved original text is limited, unavailable or legacy. Read the source and text_status with source_query before using individual reflect/wiki operations; do not infer absent conditions or treat this as a complete original."
				return result
			}
		}
	}
	if len(missing) > 0 {
		result.Material["text_status"] = missing
		result.Notice = "This conversation has bounded excerpts without retained originals. Source_query inspects the stored excerpt; it cannot recover a missing tail. Read the original host conversation or a verified archive before judging; if it is unavailable, keep the missing conditions unknown and use individual reflect/wiki operations."
		return result
	}
	result.Complete = true
	return result
}

// Keep supporting evidence from reflect as a whole; only fields already mapped
// into the prepared source/observation/maintenance interface are omitted here.
// This preserves future reflection context instead of silently projecting it out.
func preparedReflectionContext(view reflectView, brief ...bool) (map[string]any, error) {
	// With no conversation waiting to be scored or sorted, the person's corrections of the AI's scores (returned "to the next scorer")
	// and the delivery statistics have no use in this request: they are about 3.3 KB of the 10 KB a prepared reply may hold, and the
	// request that follows carries them again as soon as this one's conversation is pending. A conversation pending for the wiki alone
	// keeps them (TestWorkPrepareCorrectionWithoutPendingScores), as does one to score. shikii reflect query returns them either way.
	idle := len(view.Sources) == 0 && view.MorePending == 0
	if idle {
		view.Corrections = nil // not measured against the budget below: they are left out
	}
	context, err := preparedPendingContext(view, brief...)
	if err != nil || !idle {
		return context, err
	}
	delete(context, "human_corrections")
	delete(context, "memory_effect")
	context["omitted"] = []any{"human_corrections", "memory_effect"}
	note := "No conversation is pending, so the person's corrections of the AI's scores (human_corrections) and the delivery statistics (memory_effect) are left out here; shikii reflect query returns them."
	if prev, _ := context["next_action"].(string); prev != "" {
		note = prev + " " + note
	}
	context["next_action"] = note
	return context, nil
}

func preparedPendingContext(view reflectView, brief ...bool) (map[string]any, error) {
	view.Sources, view.Observations, view.Maintenance = nil, nil, nil
	view.HowToSubmit = ""
	// Brief delivery replaces lessons with references anyway. Do that before
	// encoding their bodies, while retaining every other (including future)
	// reflectView field through the existing generic conversion.
	briefLessons := view.Lessons
	if len(brief) > 0 && brief[0] && len(briefLessons) > 0 {
		view.Lessons = nil
	}
	data, err := json.Marshal(view)
	if err != nil {
		return nil, err
	}
	var context map[string]any
	if err = json.Unmarshal(data, &context); err != nil {
		return nil, err
	}

	for _, key := range []string{"how_to_submit", "sources", "observations", "maintenance", "more_pending"} {
		delete(context, key)
	}
	if len(brief) > 0 && brief[0] {
		references := []any{}
		for _, page := range briefLessons {
			id, revision := page.ID, page.Revision
			references = append(references, map[string]any{"id": id, "revision": revision, "title": page.Title, "lesson": page.Lesson, "applies_to": page.AppliesTo, "incomplete": true, "query": map[string]any{"operation": "query", "query": "lesson:" + id + "@" + revision}})
		}
		if len(references) > 0 {
			// Preserve JSON's string normalization too (including malformed
			// UTF-8 in synthetic callers), without copying discarded bodies.
			data, err := json.Marshal(references)
			if err != nil {
				return nil, err
			}
			if err = json.Unmarshal(data, &references); err != nil {
				return nil, err
			}
			context["lessons"], context["incomplete"], context["more_lessons"] = references, true, 0
			context["next_action"] = "Brief supporting knowledge retains exact revision queries instead of whole bodies. Read a referenced article when its conditions or exceptions matter. Human corrections and required source material are retained."
		}
	}
	if workContextSize(context) <= workSourceBudget {
		return context, nil
	}
	lessons, _ := context["lessons"].([]any)
	context["lessons"] = []any{}
	context["incomplete"] = true
	context["more_lessons"] = 0
	context["next_action"] = "Some related lessons are referenced instead of supplied whole. Read each incomplete article's exact query with shikii_wiki or wiki query before using it. If more_lessons remains, read the complete supporting context with shikii_reflect query. Human corrections are retained; references alone do not establish meaning."
	if workContextSize(context) > workSourceBudget-1024 {
		return nil, errors.New("the supporting human corrections exceed the preparation budget; read shikii reflect query and use the individual operations instead of an incomplete prepared context")
	}
	kept := []any{}
	for i, lesson := range lessons {
		candidate := append(append([]any{}, kept...), lesson)
		context["lessons"] = candidate
		if workContextSize(context) <= workSourceBudget-1024 {
			kept = candidate
			continue
		}
		page := lesson.(map[string]any)
		id, _ := page["id"].(string)
		revision, _ := page["revision"].(string)
		reference := map[string]any{"id": id, "revision": revision, "title": page["title"], "incomplete": true, "query": map[string]any{"operation": "query", "query": "lesson:" + id + "@" + revision}}
		candidate = append(append([]any{}, kept...), reference)
		context["lessons"] = candidate
		if workContextSize(context) > workSourceBudget-1024 {
			context["lessons"] = kept
			context["more_lessons"] = len(lessons) - i
			break
		}
		kept = candidate
	}
	return context, nil
}

func workContextSize(value any) int { data, _ := json.Marshal(value); return len(data) }

// Preserve the ordinary query's classifications, candidates, issues and future
// metadata; full article bodies already supplied through knowledge are not copied.
func preparedKnowledgeContext(view notebook.View, query string) (map[string]any, error) {
	view.Lessons = nil
	data, err := json.Marshal(view)
	if err != nil {
		return nil, err
	}
	var context map[string]any
	if err = json.Unmarshal(data, &context); err != nil {
		return nil, err
	}
	delete(context, "lessons")
	if search, ok := context["search"].(map[string]any); ok {
		if candidates, ok := search["candidates"].([]any); ok && len(candidates) > 0 {
			search["candidate_query"] = workCandidateQuery()
		}
	}
	context["next_action"] = "Read the remaining classification guidance and search total, not only the bodies in knowledge. Candidate query reads that exact article revision: send candidate_query from search, with <id> and <revision> replaced by the candidate's id and revision. A candidate with knowledge_ref has its title and applies_to in that knowledge entry. Use knowledge_query for another search page when next_cursor is present; a completed candidate list does not mean every body was supplied. Search matches and read receipts are not usefulness or permission. Pending source records here are queue heads; use pending[].source and its completeness instructions before judging."
	if workContextSize(context) > workSourceBudget {
		return nil, errors.New("the supporting knowledge query context exceeds the preparation budget; use shikii wiki query with the same topic words and continue its pages before using the individual recording operations")
	}
	return context, nil
}

// A missing scoring record is not evidence that a bounded conversation was complete.
func workUnretainedConversationFields(material map[string]any) map[string]map[string]string {
	missing := map[string]map[string]string{}
	conversations, _ := material["source_material"].([]store.Feedback)
	originals, _ := material["originals"].(map[string][]notebook.Original)
	for _, source := range conversations {
		fields := map[string]string{}
		for field, excerpt := range map[string]string{"request": source.Request, "summary": source.Summary, "reply": source.Reply} {
			if len(excerpt) < store.FeedbackTextLimit-utf8.UTFMax+1 {
				continue
			}
			verified := false
			for _, original := range originals[source.ID] {
				text, ok := original.Inputs[field]
				if ok && original.Status[field] == "" && strings.HasPrefix(text, excerpt) {
					verified = true
				}
			}
			if !verified {
				fields[field] = "bounded_excerpt_without_retained_original"
			}
		}
		if len(fields) > 0 {
			missing[source.ID] = fields
		}
	}
	return missing
}
