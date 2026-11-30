package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// Excerpts are exact passages of a pinned revision, not generated conclusions.
// Keep full-body recovery and explicit incompleteness beside the passages.
func workLearningBudget(query string) int {
	if strings.HasPrefix(query, "lesson:") && strings.Contains(query, "@") {
		return 12 << 10
	}
	return 2000
}

// A single bounded context carries learning on both initial and extended reads.
// Do not leave a second unbounded copy inside the supplied article.
func setWorkLearning(book notebook.Book, entry map[string]any, p notebook.Page, query string) {
	entry["learning_context"] = book.LearningContext(p, workLearningBudget(query))
	if article, ok := entry["article"].(notebook.Page); ok {
		article.Learning = nil
		entry["article"] = article
	}
}

// A pinned current revision keeps live premise warnings. Historical revisions
// must not inherit warnings belonging to a different current article.
func currentWorkPremise(book notebook.Book, p notebook.Page) (notebook.Page, error) {
	current, available, err := book.CurrentPage(p.ID)
	if err != nil {
		return p, err
	}
	if available && current.Revision == p.Revision {
		p.Recheck = current.Recheck
	}
	return p, nil
}

func focusWorkKnowledge(book notebook.Book, entries []any, query, context string, quoted map[string]string, policy ...*workAttention) error {
	budget := 16000
	perArticle := 2400
	var attention *workAttention
	if len(policy) > 0 {
		attention = policy[0]
		budget, perArticle = attention.TotalBytes, attention.ExcerptBytes
	}
	spent := 0
	links := map[string][]string{}
	for _, raw := range entries {
		e := raw.(map[string]any)
		id, _ := e["id"].(string)
		revision, _ := e["revision"].(string)
		p, supplied := e["article"].(notebook.Page)
		if !supplied {
			v, err := book.Query("lesson:" + id + "@" + revision)
			if err != nil {
				return err
			}
			if len(v.Lessons) != 1 {
				return errors.New("a prepared article revision is unavailable; read its exact query")
			}
			p = v.Lessons[0]
		}
		e["rationale"] = p.Rationale
		// Extended reads already moved learning out of the article. Do not
		// replace that supplied context with nil on the attention pass.
		if _, supplied := e["learning_context"]; !supplied || p.Learning != nil {
			setWorkLearning(book, e, p, query)
		}
		p, err := currentWorkPremise(book, p)
		if err != nil {
			return err
		}
		e["recheck"] = p.Recheck
		links[e["ref"].(string)] = p.Related
		if attention != nil && len(p.Recheck) > 0 {
			attention.changedPremise()
			budget, perArticle = attention.TotalBytes-spent, attention.ExcerptBytes
		}
		if learning, ok := e["learning_context"].(*notebook.LearningContext); attention != nil && ok && learning != nil && len(learning.Recheck) > 0 {
			attention.changedPremise()
			budget, perArticle = attention.TotalBytes-spent, attention.ExcerptBytes
		}
		orientation := notebook.Orient(p, context, max(0, min(budget, perArticle)))
		bindOrientation(e, orientation)
		for _, x := range orientation.Excerpts() {
			budget -= len(x.Text)
			spent += len(x.Text)
		}
		if attention != nil && attention.Depth == "brief" && !attention.FullRead {
			// A brief broad search supplies exact passages instead of a second
			// complete body. The exact revision query is retained beside them.
			delete(e, "article")
			e["body_included"] = false
			e["attention_limited"] = true
			e["text"] = workArticleSource(p, true, orientation.Excerpts())
		}
		if e["body_included"] == true || e["article"] != nil {
			continue
		}
		e["body_excerpts"] = orientation.Excerpts()
		quoted[e["ref"].(string)] = workArticleSource(p, true, e["body_excerpts"].([]notebook.TextExcerpt))
		e["reading_notice"] = "Exact passages of this revision, not a complete body. Check conditions, reasons and exceptions; read query only when a material condition remains unresolved. Excerpts do not establish support or permission."
	}
	return attachRelatedArticles(book, entries, links)
}

func workArticleRef(w *workState, p notebook.Page) (string, error) {
	for ref, old := range w.Articles {
		if old.ID == p.ID && old.Revision == p.Revision {
			return ref, nil
		}
	}
	if len(w.Articles) >= 64 {
		return "", errWorkArticleLimit
	}
	ref := "knowledge" + strconv.Itoa(len(w.Articles)+1)
	w.Articles[ref] = store.KnowledgeReference{ID: p.ID, Revision: p.Revision}
	return ref, nil
}

// A receipt-bearing preparation adds knowledge without replacing its nonce or
// its earlier saves. Models and retrieval stay outside the session commit lock.
func extendWork(root, scope string, req workRequest) (out any, err error) {
	depth, err := preparationDepth(req.Reasoning)
	if err != nil {
		return nil, err
	}
	if req.SessionID != "" || req.TurnID != "" || req.Request != "" || len(req.Query) > requestMax || len(req.Cursor) > 16000 ||
		!notebook.ValidAssistanceText(req.Proposal, false) || !notebook.ValidAssistanceText(req.Conditions, false) ||
		req.Proposal != "" && req.Conditions != "" || (req.Query != "" || req.Cursor != "") && (req.Proposal != "" || req.Conditions != "") {
		return nil, errors.New("extend the receipt with a bounded query, proposal or current conditions; do not replace its task")
	}
	if strings.TrimSpace(req.Query+req.Proposal+req.Conditions) == "" {
		return nil, errors.New("provide search words, a proposal or current conditions")
	}
	token, err := workDecode(req.Receipt)
	if err != nil {
		return nil, err
	}
	dir, err := openWorkSessions(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	// loadWorkState derives the actual filename and checks the active turn.
	w, name, err := loadWorkState(dir, scope, token)
	if err != nil {
		return nil, err
	}
	unlock, err := workLock(dir, name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	w, _, err = loadWorkState(dir, scope, token)
	if err != nil {
		return nil, err
	}
	if w.Articles == nil {
		return nil, errors.New("the prepared article references are missing; prepare again")
	}
	if depth != "" && w.Reasoning != nil {
		w.Reasoning.AttentionDepth = depth
	}
	s, err := readPlanningSession(dir, name)
	if err != nil {
		return nil, err
	}
	task, taskContext, err := preparedWorkTask(s, w, workRequest{Request: w.Task, Query: w.Query})
	if err != nil {
		return nil, err
	}
	book, err := (notebook.Book{Root: root, Scope: scope}).PrepareReadSnapshot()
	if err != nil {
		return nil, err
	}
	query := req.Query
	if query == "" {
		query = w.Query
	}
	// A refusal at the limit shows the prepare that goes on with the query in force, the one the work was started with when this call
	// sent only a proposal or conditions, not the one this call sent.
	defer func() { err = withPrepareForm(err, workRequest{Query: query}) }()
	entries := []any{}
	var sourceMaterial map[string]any
	quoted := map[string]string{}
	read := []store.KnowledgeReference{}
	reply := map[string]any{"reasoning": currentReasoningView(book, w.Reasoning), "receipt": req.Receipt, "knowledge": entries, "how_to_record": continuedWorkHowTo, "task": task, "task_context": taskContext, "agent_supplied_task": w.Standalone}
	add := func(p notebook.Page) error {
		p, e := currentWorkPremise(book, p)
		if e != nil {
			return e
		}
		ref, e := workArticleRef(w, p)
		if e != nil {
			return e
		}
		quoted[ref] = planningArticleSource(p)
		read = append(read, store.KnowledgeReference{ID: p.ID, Revision: p.Revision})
		entry := map[string]any{"ref": ref, "id": p.ID, "revision": p.Revision, "article": p, "recheck": p.Recheck, "body_included": true, "query": map[string]any{"operation": "query", "query": "lesson:" + p.ID + "@" + p.Revision}}
		// A first binding: focusWorkKnowledge below replaces it for every entry made here (this branch has no proposal or conditions, the
		// only case that skips it), so the orientation that is written is the one it binds; TestPreparedArticleCandidateOmitsTheTextsItsArticleHolds holds that value.
		bindOrientation(entry, notebook.Orient(p, task+" "+query, 2400))
		setWorkLearning(book, entry, p, req.Query)
		if strings.HasPrefix(req.Query, "lesson:") && strings.Contains(req.Query, "@") {
			if err := prepareMaintenanceRefresh(book, w, entry); err != nil {
				return err
			}
		}
		entries = append(entries, entry)
		return nil
	}
	if isMemoryUpgradeQuery(query) && req.Proposal == "" && req.Conditions == "" {
		// The upgrade uses the existing maintenance recorder.
	} else if req.Proposal != "" || req.Conditions != "" {
		op := "consult"
		if req.Conditions != "" {
			op = "reuse"
		}
		view, e := consultExperience(book, notebookRequest{Operation: op, Request: task, Proposal: req.Proposal, Conditions: req.Conditions})
		if e != nil {
			return nil, e
		}
		view.Collective = nil
		reply["experience"] = view
		// Reuse the exact payload supplied by consult, including omitted-body
		// state; do not add a second copy of each passage to the response.
		links := map[string][]string{}
		for i, c := range view.Checks {
			p := notebook.Page{ID: c.Page.ID, Revision: c.Page.Revision}
			ref, e := workArticleRef(w, p)
			if e != nil {
				return nil, e
			}
			page := notebook.Page{Title: c.Page.Title, Lesson: c.Page.Lesson, AppliesTo: c.Page.AppliesTo, Rationale: c.Page.Rationale, Body: c.Page.Body}
			for _, id := range c.Page.Sources {
				page.Sources = append(page.Sources, notebook.Source{ID: id})
			}
			quoted[ref] = workArticleSource(page, c.BodyOmitted, c.BodyExcerpts)
			if !c.BodyOmitted {
				read = append(read, store.KnowledgeReference{ID: p.ID, Revision: p.Revision})
			}

			learningPath := ""
			if c.Learning != nil && !c.Learning.Omitted && c.Learning.Learning != nil {
				learningPath = "experience.checks[" + strconv.Itoa(i) + "].learning_context.learning"
			}
			entries = append(entries, map[string]any{"ref": ref, "id": p.ID, "revision": p.Revision, "experience_check": i, "recheck": c.Page.Recheck, "learning_evidence": learningPath, "collective_excluded": c.ModelExcluded, "body_included": !c.BodyOmitted, "query": map[string]any{"operation": "query", "query": "lesson:" + p.ID + "@" + p.Revision}})
			links[ref] = c.related
		}
		if e = attachRelatedArticles(book, entries, links); e != nil {
			return nil, e
		}
	} else if len(query) == 16 && strings.Trim(query, "0123456789abcdef") == "" {
		budget, e := workOutputBudget(req.MaxBytes)
		if e != nil {
			return nil, e
		}
		size := workPreparationSizer([]func(any) int{req.responseSize})
		delivery := uint64(1)
		if w.Delivery != nil {
			delivery += w.Delivery.Sequence
		}
		measure := func(page any) int {
			part := page.(map[string]any)
			minimal := map[string]any{"receipt": req.Receipt, "knowledge": entries, "how_to_record": continuedWorkHowTo, "task": task, "task_context": taskContext, "agent_supplied_task": w.Standalone, "delivery": delivery, "source": part, "source_query": map[string]any{"operation": "prepare", "work": map[string]any{"receipt": req.Receipt, "query": query, "cursor": part["next_cursor"]}}}
			// Measure the mandatory request plus the actual omission envelope,
			// rather than paying a fixed reserve on every source part.
			minimal["output"] = workPreparationOutput(budget, []string{"collective", "reasoning", "reading", "attention"})
			reserve := 1 // CLI/HTTP encoder newline.
			if pendingWorkProcedure(w) || w.Reasoning != nil && w.Reasoning.Procedure != nil && w.Reasoning.Procedure.CloseReport {
				reserve += 512
				if req.responseSize != nil {
					reserve += 1536
				}
			}
			return size(minimal) + reserve
		}
		sourceMaterial, err = book.ReadSourcesPageMeasured([]string{query}, req.Cursor, budget, measure)
		if err != nil {
			return nil, err
		}
		reply["source"] = sourceMaterial
		reply["source_query"] = map[string]any{"operation": "prepare", "work": map[string]any{"receipt": req.Receipt, "query": query, "cursor": sourceMaterial["next_cursor"]}}
	} else {
		view, after, e := book.QueryPageCursors(query, req.Cursor)
		if e != nil {
			return nil, e
		}
		w.candidateCursor = after
		if earlier := noteMissedSearch(book, query, req.Cursor, missSession(token.Session), view); earlier != nil {
			reply["earlier_search"] = earlier
		}
		if alone := noteFoundAlone(book, query, req.Cursor, view); alone != nil {
			reply["found_alone"] = alone
		}
		closeMissedSearch(book, query, view)
		// A query "lesson:<id>" returns the article whatever its state; one a work withdrew or a person deleted is not handed out.
		var notRead []string
		if view.Lessons, e = keepHandedOut(book, view.Lessons, &notRead); e != nil {
			return nil, e
		}
		if note := notReadNotice(notRead); note != "" {
			reply["context_notice"] = note
		}
		for _, p := range view.Lessons {
			if e = add(p); e != nil {
				return nil, e
			}
		}
		context, e := preparedKnowledgeContext(view, query)
		if e != nil {
			return nil, e
		}
		reply["knowledge_context"] = context
		next := map[string]any{"operation": "prepare", "work": map[string]any{"receipt": req.Receipt, "query": query, "cursor": view.NextCursor}}
		reply["knowledge_query"] = next
	}
	stage := ""
	if w.Reasoning.Reading != nil {
		stage = w.Reasoning.Reading.Stage
	}
	attention, err := prepareReadingAttention(book, w, entries, query, stage)
	if err != nil {
		return nil, err
	}
	if req.Proposal == "" && req.Conditions == "" {
		if err := focusWorkKnowledge(book, entries, query, task+" "+query, quoted, &attention); err != nil {
			return nil, err
		}
	} else {
		attention.Depth = "deep"
		attention.Reasons = append(attention.Reasons, "An explicit proposal or reuse request needs its supplied conditions and exceptions.")
		attention.setBudget()
	}
	attention.Loop = prepareWorkLoop(book, w, req, entries, quoted, task, stage)
	attention.Procedure = procedureAttention(w)
	reply["attention"] = attention
	if sourceMaterial != nil {
		if w.Reasoning.Reading == nil {
			w.Reasoning.Reading = &workReadingTrace{Stage: stage, Mixed: true}
		}
		r := w.Reasoning.Reading
		r.Bytes += workContextSize(sourceMaterial)
		r.Reads++
		r.Recoveries++
		if r.Reads > 128 || r.Bytes > 16<<20 {
			r.Mixed = true
		}
	} else if req.Proposal == "" && req.Conditions == "" {
		trackWorkReading(w, entries, attention, query, task, stage)
	} else if w.Reasoning.Reading != nil {
		w.Reasoning.Reading.Mixed = true
	}
	reply["reading"] = w.Reasoning.Reading
	read = suppliedWorkReads(entries)
	if isMemoryUpgradeQuery(query) && req.Assignment == nil {
		if req.Query == memoryOptimizeQuery { // only this request's own query reopens the review; a stored query is inherited, not asked again
			if e := book.ReopenMemoryUpgrade(); e != nil {
				return nil, e
			}
		}
		upgrade, upgradeRead, e := prepareMemoryUpgrade(book, w, quoted, true)
		if e != nil {
			return nil, e
		}
		reply["memory_upgrade"] = upgrade
		read = append(read, upgradeRead...)
	}

	collective, e := preparedCollective(book, w, nil, entries)
	if e != nil {
		return nil, e
	}
	reply["collective"] = collective
	reply["knowledge"] = entries
	read, err = limitWorkPreparation(book, w, reply, quoted, req.MaxBytes, req.responseSize)
	if err != nil {
		return nil, err
	}
	if workContextSize(reply) > workSourceBudget*3 {
		return nil, errors.New("the added knowledge exceeds the response budget; use a narrower query or the individual wiki operations")
	}
	retainMaintenanceRefresh(w, entries)
	rememberWorkMetadata(w, reply)
	if err = saveWorkContext(dir, name, scope, token.Turn, w, false, func(s *hookSession) error {
		if err := book.ValidateRead(); err != nil {
			return err
		}
		return retainWorkKnowledge(s, w, quoted, read)
	}); err != nil {
		return nil, err
	}
	recoverPreparedProcedure(root, scope, dir, name, w, token, reply)
	if err = limitRecoveredPreparation(reply, req.MaxBytes, req.responseSize); err != nil {
		return nil, err
	}
	return reply, nil
}

func suppliedWorkReads(entries []any) []store.KnowledgeReference {
	read := []store.KnowledgeReference{}
	for _, raw := range entries {
		entry := raw.(map[string]any)
		if entry["body_included"] == true {
			read = append(read, store.KnowledgeReference{ID: entry["id"].(string), Revision: entry["revision"].(string)})
		}
	}
	return read
}

// The staged planning query may have selected full bodies before the host's
// reading intent was applied. Only the final supplied text becomes quoteable.
func initialWorkReading(s *hookSession, w *workState, entries []any, quoted map[string]string) []store.KnowledgeReference {
	if s.Planning.Sources == nil {
		s.Planning.Sources = map[string]string{}
	}
	for _, raw := range entries {
		entry := raw.(map[string]any)
		if entry["attention_limited"] != true {
			continue
		}
		ref := entry["ref"].(string)
		id, revision := entry["id"].(string), entry["revision"].(string)
		if s.Planning.Knowledge != nil {
			kept := []store.KnowledgeReference{}
			for _, read := range s.Planning.Knowledge.Read {
				if read.ID != id || read.Revision != revision {
					kept = append(kept, read)
				}
			}
			s.Planning.Knowledge.Read = kept
		}
		prefix := "lesson:"
		if entry["body_included"] == true {
			prefix = "article:"
		}
		key := prefix + entry["id"].(string) + ":" + entry["revision"].(string)
		if old := w.Keys[ref]; old != "" && old != key {
			delete(s.Planning.Sources, old)
		}
		w.Keys[ref] = key
		if entry["body_included"] != true {
			delete(s.Planning.Sources, "article:"+id+":"+revision)
		}
		if text, ok := quoted[ref]; ok {
			s.Planning.Sources[key] = text
		} else {
			delete(s.Planning.Sources, key)
		}
	}
	return nil
}

// Only material actually supplied becomes quoteable. Full reads and exact
// excerpts use the same registration path without promoting unseen bodies.
func workArticleSource(page notebook.Page, omitted bool, excerpts []notebook.TextExcerpt) string {
	ids := []string{}
	for _, source := range page.Sources {
		ids = append(ids, source.ID)
	}
	text := fmt.Sprintf("Wiki evidence (hypothesis, not agreement)\ntitle: %s\nsummary: %s\napplies when: %s\nrationale: %s\nsources: %s", page.Title, page.Lesson, page.AppliesTo, page.Rationale, strings.Join(ids, ", "))
	if !omitted {
		return text + "\n\n" + page.Body
	}
	for _, excerpt := range excerpts {
		text += fmt.Sprintf("\n\nExact excerpt [%d:%d]:\n%s", excerpt.Start, excerpt.End, excerpt.Text)
	}
	return text
}

func retainWorkKnowledge(s *hookSession, w *workState, quoted map[string]string, read []store.KnowledgeReference) error {
	if s.Planning.Sources == nil {
		s.Planning.Sources = map[string]string{}
	}
	k := s.Planning.Knowledge
	if k == nil {
		k = &store.KnowledgeContext{Query: w.Query}
		s.Planning.Knowledge = k
	}
	for ref, text := range quoted {
		p := w.Articles[ref]
		key := w.Keys[ref]
		if key == "" {
			key = "article:" + p.ID + ":" + p.Revision
			w.Keys[ref] = key
		}
		previous := s.Planning.Sources[key]
		if previous == "" {
			s.Planning.Sources[key] = text
		} else if !strings.Contains(previous, text) {
			s.Planning.Sources[key] = previous + "\n\nAdditional returned evidence:\n" + text
		}
		if !slices.Contains(k.Available, p) {
			k.Available = append(k.Available, p)
		}
		if slices.Contains(read, p) && !slices.Contains(k.Read, p) {
			k.Read = append(k.Read, p)
		}
	}
	// This is the cumulative context supplied through the receipt, not a
	// replacement search or a claim that omitted bodies have been read.
	k.At, k.ContextBytes = time.Now().UTC(), 0
	for key, text := range s.Planning.Sources {
		if strings.HasPrefix(key, "lesson:") || strings.HasPrefix(key, "article:") {
			k.ContextBytes += len(text)
		}
	}
	return nil
}
