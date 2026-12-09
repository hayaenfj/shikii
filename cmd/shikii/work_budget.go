package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

const compactWorkHowTo = "Preparation registered this task's start. At the end, record once with this receipt and result:{changed,checked?,evidence?:[refs],remaining?}. evidence takes references (current, newN for observation N of this call, knowledgeN), never text: what you checked goes in checked. Save checked evidence once; observations give source refs for notes and outcomes, as does result when it cites its own evidence. Optional result.sufficient (needs evidence) reports an actual quality check; omission stays unknown. Add only new or changed knowledge or corrections to the matching article; otherwise no wiki draft. Keep decisions, observations and proposals distinct, with conditions and exceptions. Combine supplied reviews, memory and reviewed refs in that call; memory also assesses a lesson delivered during this request: {ref:<its key>,result,decision,evidence}. unknown/unused need no narrative. Check complete, storage, errors, pending and next_action; retry only failed refs. Read omitted originals before assessing them. Explicit reasoning updates or trials only when useful. Read `## Prepare once; record the result` in the skill's recording.md, not the whole file."

const continuedWorkHowTo = "Use this receipt and its initial recording contract. Report once; keep evidence refs. A pending procedure index recovers automatically on prepare."

// cliPrepareBytes bounds a prepare reply on the CLI when the request names no max_bytes. An agent reads the CLI's reply through its
// shell tool, which shows a bounded part of a command's output and cuts the middle of a longer one: Claude Code shows 30,000
// characters, Codex 10,000 tokens (about 40,000 bytes). The general default below is twice what the MCP server sends (its bound
// counts the text and the structured copy of one reply), and with it 14 to 28% of the prepare replies an agent read directly were
// cut by the tool (measured on 2026-11-11). What does not fit 28 KiB is left out by limitWorkPreparation, which names it in output
// and keeps the way back to it; max_bytes asks for another size.
const cliPrepareBytes = 28 << 10

// workTaskReserve is what the largest reply keeps free of the task: the receipt, how_to_record, output and the references.
const workTaskReserve = 16 << 10

// workMinBudget is the smallest max_bytes a prepare takes; the largest is workSourceBudget*3. The help names both from here.
const workMinBudget = 8192

func workOutputBudget(n int) (int, error) {
	if n == 0 {
		return 64 << 10, nil
	}
	if n < workMinBudget || n > workSourceBudget*3 {
		return 0, fmt.Errorf("max_bytes must be between %d and %d UTF-8 JSON bytes", workMinBudget, workSourceBudget*3)
	}
	return n, nil
}

// Bound the complete JSON response, rather than each nested component alone.
// Omitted bodies keep exact recovery queries. Never register unseen text as a
// delivered quote or teach a reading preference from a shortened response.
func limitWorkPreparation(book notebook.Book, w *workState, reply map[string]any, quoted map[string]string, requested int, sizing ...func(any) int) ([]store.KnowledgeReference, error) {
	// The candidates of the search are written against the knowledge of this reply, from the first measure on (work_candidates.go).
	bindCandidates(reply)
	// Reserve the newline added by CLI and HTTP JSON encoders.
	rawSize := workPreparationSizer(sizing)
	before := suppliedPreparationBytes(reply)
	var reading *workReadingTrace
	if w.Reasoning != nil {
		reading = w.Reasoning.Reading
	}
	readingBytes, readingMixed := 0, false
	if reading != nil {
		readingBytes, readingMixed = reading.Bytes, reading.Mixed
	}
	limited := false
	// Sharing and shortening change the reading metadata too. Include those
	// changes in both the sharing decision and every pre-save budget check.
	actualSize := func(v any) int {
		if reading != nil {
			reading.Mixed = readingMixed || limited || reply["reading_notices"] != nil || reusedWorkMetadata(reply) || reusedWorkNotice(reply)
			reading.Bytes = max(0, readingBytes-max(0, before-suppliedPreparationBytes(reply)))
		}
		if limited && w.Reasoning != nil && w.Reasoning.Procedure != nil {
			if _, delivered := reply["attention"]; !delivered {
				w.Reasoning.Procedure.Mixed = true
			}
		}
		return rawSize(v)
	}
	size := func(v any) int {
		shareWorkExplanations(reply, actualSize)
		return actualSize(v)
	}
	budget, err := workOutputBudget(requested)
	if err != nil {
		return nil, err
	}
	responseBudget := budget
	budget--
	// Reserve bounded recovery metadata before committing any quote/read state.
	if pendingWorkProcedure(w) || w.Reasoning != nil && w.Reasoning.Procedure != nil && w.Reasoning.Procedure.CloseReport {
		reserve := 512
		if len(sizing) > 0 && sizing[0] != nil {
			reserve = 2048
		}
		budget -= reserve
	}
	entries, _ := reply["knowledge"].([]any)
	reuseWorkMetadata(w, reply, actualSize)
	// fitsAsWritten is the reply as it was written, without a word left out, or with fewer coverage rows named.
	fitsAsWritten := func() bool { return size(reply) <= budget || nameFewerCoverageRows(reply, budget, size) }
	if fitsAsWritten() {
		return suppliedPreparationReads(reply), nil
	}
	limited = true
	omitted := []string{}
	howToAsWritten := reply["how_to_record"]
	shortHowTo := func() {
		if howToAsWritten != continuedWorkHowTo {
			reply["how_to_record"] = compactHowToRecord(w)
		}
	}
	shortHowTo()
	// output names what was left out. It is part of the reply, so it is made again each time a name is added.
	update := func(names []string) bool {
		omitted = names
		reply["output"] = workPreparationOutput(responseBudget, omitted)
		if hinted := workPreparationHint(reply["output"].(map[string]any)); size(reply) > budget {
			hinted["next_action"] = workPreparationNext // the hint is the first thing a tight bound leaves out
		}
		return size(reply) <= budget
	}
	// The links an entry names (related_articles) go before anything an article says: the text of every article stays while the reply
	// fits without the links. Only a reply that still does not fit goes on to the short forms.
	var linksFit bool
	omitted, linksFit = dropKnowledgeLinks(entries, omitted, update)
	if !linksFit && len(omitted) > 0 {
		// Every link is out and the reply does not fit with output, whose sentence about the links costs room too. What the articles say
		// comes before that sentence: the reply that a wiki without links would have written (no output, how_to_record as written) is
		// the one to send when it fits, so that a link never costs an article its text.
		delete(reply, "output")
		reply["how_to_record"], limited = howToAsWritten, false
		if fitsAsWritten() {
			return suppliedPreparationReads(reply), nil
		}
		limited = true
		shortHowTo()
	}
	if !linksFit {
		delete(reply, "output") // update made it to measure; the steps below measure the reply as it was
		for _, raw := range entries {
			e := raw.(map[string]any)
			if e["reused"] == true {
				continue
			}
			p, ok := e["article"].(notebook.Page)
			if !ok {
				v, err := book.Query("lesson:" + e["id"].(string) + "@" + e["revision"].(string))
				if err != nil || len(v.Lessons) != 1 {
					return nil, errors.New("recover the pinned article before shortening its response")
				}
				p = v.Lessons[0]
			}
			orientation := notebook.Orient(p, w.Query, 300)
			ref := e["ref"].(string)
			if w.Loop != nil {
				delete(w.Loop.Bodies, p.ID+"@"+p.Revision)
				delete(w.Loop.Excerpts, p.ID+"@"+p.Revision)
			}
			short := map[string]any{"ref": ref, "id": p.ID, "revision": p.Revision, "title": p.Title, "summary": p.Lesson, "applies_to": p.AppliesTo, "rationale": p.Rationale, "body_included": false, "attention_limited": true, "query": e["query"], "reading_notice": "Incomplete original text. Check conditions, history, counterexamples and changed premises through this exact revision query before relying on missing material."}
			for key := range e {
				delete(e, key)
			}
			for key, value := range short {
				e[key] = value
			}
			// The orientation is written against the candidate as it is when written: the summary, conditions, id and revision it
			// repeats stay out only while the candidate holds them (workOrientation).
			bindOrientation(e, orientation)
			quoted[ref] = workArticleSource(p, true, orientation.Excerpts())
		}
		// Original conversations, evidence and reflection remain recoverable by
		// their source IDs. Do not return shortened text with a scoring reference.
		for _, field := range []string{"pending", "observations"} {
			list, _ := reply[field].([]any)
			for i, raw := range list {
				e, ok := raw.(map[string]any)
				if !ok || workContextSize(e) < 1500 {
					continue
				}
				// An initial partial source has no writable alias. Fit its first
				// part inside this complete response instead of relying on unused
				// space left by the notebook's independent paging algorithm.
				if fitPreparedSource(book, reply, e, budget, size) {
					continue
				}
				ref, _ := e["ref"].(string)
				id := w.Sources[ref]
				if id == "" {
					continue
				}
				list[i] = map[string]any{"incomplete": true, "source_query": map[string]any{"operation": "prepare", "work": map[string]any{"receipt": reply["receipt"], "query": id}}, "next_action": "Read the original source before assessing it; no full-text assessment ref is supplied here."}
			}
		}
		for _, field := range []string{"reflection_context", "collective", "knowledge_context", "context_notice", "memory_upgrade", "conversation", "conversation_context"} {
			if size(reply) <= budget {
				break
			}
			if field == "knowledge_context" {
				// the search candidates go in steps, the top of the ranking last; the whole list only when even that does not fit
				if taken, fits := trimKnowledgeCandidates(w, reply, budget-1000, size); fits {
					omitted = append(omitted, taken...)
					continue
				}
			}
			if field == "memory_upgrade" {
				// the pages of the batch go without their bodies before the batch goes whole
				if taken, fits := trimMemoryUpgrade(reply, quoted, budget-1000, size); fits {
					omitted = append(omitted, taken...)
					continue
				}
			}
			if reply[field] != nil {
				delete(reply, field)
				omitted = append(omitted, field)
			}
		}
		if size(reply) > budget {
			omitted = lightenKnowledge(entries, quoted, omitted, func() bool { return size(reply) <= budget })
		}
		// The last fields go until the reply, measured without output, has 1000 bytes of room under the bound: room for output. That
		// room is a guess. The reply with its real output (the names of what went, the hint, and what the caller's count makes of
		// it: an MCP client counts the reply twice) may still not fit, and then the fields go on until it does or none is left.
		// Without this a reply that needed only a few bytes more was refused, and the size the refusal named was not enough.
		lastFields := []string{"reasoning", "reading", "attention", "coverage", "earlier_search", "found_alone", "pending", "observations"}
		leaveOut := func(field string) {
			if _, exists := reply[field]; exists {
				delete(reply, field)
				omitted = append(omitted, field)
			}
		}
		if size(reply) > budget-1000 {
			for _, field := range lastFields {
				if size(reply) <= budget-1000 {
					break
				}
				leaveOut(field)
			}
		}
		for _, field := range lastFields {
			if update(omitted) {
				break
			}
			leaveOut(field)
		}
	}
	if !update(omitted) {
		// The fields it could not shrink go too (work_budget_tail.go), but only when the caller says its other ways are used up: a
		// refusal is the sign for the hook to try the head of the request and for the CLI to widen its bound, and both give the
		// agent more than a reply without its last fields.
		if !w.leaveOutLast || !leaveOutLastFields(reply, quoted, omitted, update) {
			// The reply is as small as it gets here: the least max_bytes that fits is its size plus what the budget set aside (the newline
			// and the recovery metadata). Naming it saves the agent from guessing larger and larger bounds. The reply names its own
			// max_bytes (output), so the bound it is asked again with changes its size by the digits it gains, and by how many bytes
			// each digit costs in the count of the caller (an MCP client counts the reply twice, the CLI once): the number is put in
			// the reply and the reply measured again with the caller's own count, until the number settles (settleLeastBound).
			smallest := size(reply)
			extra := responseBudget - budget
			least := smallest + extra
			if output, ok := reply["output"].(map[string]any); ok {
				asked := output["max_bytes"]
				least = settleLeastBound(least, extra, func(candidate int) int {
					output["max_bytes"] = candidate
					return size(reply)
				})
				output["max_bytes"] = asked
			}
			// The first words stay as they are: the CLI (work.go) and the hook (work_hook_prepare.go) tell this refusal by "exceed max_bytes"
			// to widen the bound or to try the head of the request, and the hook's log and agents that look for the words read them.
			return nil, fmt.Errorf("the task and reference inventory exceed max_bytes (%d); prepare again with a larger max_bytes (up to %d); the smallest reply here takes %d bytes, so max_bytes %d or more fits", responseBudget, workSourceBudget*3, smallest, least)
		}
	}
	entries, _ = reply["knowledge"].([]any) // the entries still in the reply: the last fields may have left some out
	for ref := range quoted {
		visible := false
		for _, raw := range entries {
			visible = visible || raw.(map[string]any)["ref"] == ref
		}
		if upgrade, ok := reply["memory_upgrade"].(map[string]any); ok {
			if pages, ok := upgrade["pages"].([]any); ok {
				for _, raw := range pages {
					visible = visible || raw.(map[string]any)["ref"] == ref
				}
			}
		}
		if !visible {
			delete(quoted, ref)
		}
	}
	return suppliedPreparationReads(reply), nil
}

// nameFewerCoverageRows makes a reply fit by naming fewer open coverage rows, the oldest first: it keeps the newest rows that still
// fit, one row at the least, and reports whether the reply fits then. The rows that are not named stay open in the ledger (open
// still counts them, as when more than workCoverageShown areas are open), and reach a later preparation; the text of an article is
// what the agent needs now, and before this a few rows of open areas cost every article its text. When even one row does not fit,
// all the rows are back as they were and limitWorkPreparation goes on with its own order (coverage goes after attention).
func nameFewerCoverageRows(reply map[string]any, budget int, size func(any) int) bool {
	coverage, _ := reply["coverage"].(map[string]any)
	rows, _ := coverage["rows"].([]any)
	for keep := len(rows) - 1; keep >= 1; keep-- {
		coverage["rows"] = rows[:keep]
		if size(reply) <= budget {
			return true
		}
	}
	if len(rows) > 1 {
		coverage["rows"] = rows
	}
	return false
}

// trimKnowledgeCandidates makes the search candidates of a reply fit, the least useful part first: the heads of other pending
// conversations (pending carries them), each candidate's applies_to (its title or knowledge_ref, its id and revision, and the search's
// candidate_query stay), then the candidates at
// the end of the ranking, with a cursor in knowledge_query that continues right after the last one shown. It returns what it took
// off, as output names it, and whether the reply now fits. When it does not, the reply is as it was and the caller leaves the list
// out whole. Candidates whose lessons are in knowledge are never cut (the next page would send those lessons again).
func trimKnowledgeCandidates(w *workState, reply map[string]any, budget int, size func(any) int) (taken []string, fits bool) {
	context, _ := reply["knowledge_context"].(map[string]any)
	search, _ := context["search"].(map[string]any)
	candidates, _ := search["candidates"].([]any)
	if len(candidates) == 0 {
		return nil, false
	}
	pending, hadPending := context["pending_sources"]
	applies := make([]any, len(candidates))
	for i, raw := range candidates {
		applies[i] = candidateFields(raw)["applies_to"]
	}
	query, _ := reply["knowledge_query"].(map[string]any)
	holder := query // the object that holds the cursor: knowledge_query itself, or its work for a search added to a receipt
	if work, ok := query["work"].(map[string]any); ok {
		holder = work
	}
	cursor, hadCursor := holder["cursor"]
	restore := func() {
		if hadPending {
			context["pending_sources"] = pending
		}
		for i, raw := range candidates {
			if applies[i] != nil {
				candidateFields(raw)["applies_to"] = applies[i]
			}
		}
		search["candidates"] = candidates
		if holder != nil {
			if hadCursor {
				holder["cursor"] = cursor
			} else {
				delete(holder, "cursor")
			}
		}
	}
	if hadPending {
		delete(context, "pending_sources")
		taken = append(taken, "knowledge_context.pending_sources")
		if size(reply) <= budget {
			return taken, true
		}
	}
	for _, raw := range candidates {
		delete(candidateFields(raw), "applies_to")
	}
	taken = append(taken, "knowledge_context.search.candidates[].applies_to")
	if size(reply) <= budget {
		return taken, true
	}
	if w == nil || w.candidateCursor == nil || holder == nil {
		restore()
		return nil, false
	}
	delivered := map[string]bool{}
	if entries, ok := reply["knowledge"].([]any); ok {
		for _, raw := range entries {
			if e, ok := raw.(map[string]any); ok {
				if id, ok := e["id"].(string); ok {
					delivered[id] = true
				}
			}
		}
	}
	least := 1
	for i, raw := range candidates {
		if id, _ := candidateFields(raw)["id"].(string); delivered[id] {
			least = i + 1
		}
	}
	nextCursor, hadNext := context["next_cursor"]
	show := func(keep int) bool {
		search["candidates"] = candidates[:keep]
		holder["cursor"] = w.candidateCursor(keep)
		context["next_cursor"] = holder["cursor"] // the context says to read on when next_cursor is present: the same cursor
		return size(reply) <= budget
	}
	if least >= len(candidates) || !show(least) {
		restore()
		if hadNext {
			context["next_cursor"] = nextCursor
		} else {
			delete(context, "next_cursor")
		}
		return nil, false
	}
	low, high := least, len(candidates)-1 // the most candidates that fit: low fits
	for low < high {
		middle := (low + high + 1) / 2
		if show(middle) {
			low = middle
		} else {
			high = middle - 1
		}
	}
	show(low)
	return append(taken, "knowledge_context.search.candidates after the first "+strconv.Itoa(low)+" (knowledge_query continues)"), true
}

func fitPreparedSource(book notebook.Book, reply, entry map[string]any, budget int, size func(any) int) bool {
	if entry["incomplete"] != true {
		return false
	}
	query, ok := entry["source_query"].(map[string]any)
	if !ok {
		return false
	}
	ids, ok := query["sources"].([]string)
	if !ok || len(ids) != 1 {
		return false
	}
	original, oldQuery := entry["source"], entry["source_query"]
	measure := func(value any) int {
		part := value.(map[string]any)
		next := maps.Clone(query)
		delete(next, "cursor")
		if cursor, ok := part["next_cursor"].(string); ok && cursor != "" {
			next["cursor"] = cursor
		}
		entry["source"], entry["source_query"] = part, next
		// Leave room for the omission envelope added after source fitting.
		return size(reply) + 1024
	}
	_, err := book.ReadSourcesPageMeasured(ids, "", budget, measure)
	if err != nil || size(reply)+1024 > budget {
		entry["source"], entry["source_query"] = original, oldQuery
		return false
	}
	return true
}

const workPreparationNext = "Read exact article/source queries only as needed. Use the original host conversation for omitted task/history. reflect query recovers supporting reflection; memory-upgrade returns the current maintenance batch. No omitted body or evaluation is complete."

func workPreparationOutput(budget int, omitted []string) map[string]any {
	return map[string]any{"limited": true, "max_bytes": budget, "omitted": omitted, "next_action": workPreparationNext}
}

// settleLeastBound returns the least max_bytes that holds a reply: the bound is part of the reply (output names it), so the size of the
// reply depends on the bound it is asked again with. start is the first guess, extra what the budget sets aside beside the reply (the
// newline and the recovery metadata), and replyAt the size of the reply when its output names the candidate, as the caller counts it.
// The guess is put in the reply and the reply measured again until the number settles. A try measures the reply with the digits of the
// guess it was given, so a settled number that has more digits than the bound the reply was asked with (8192 asking for 100001) is
// reached one count of digits at a time, and four tries cover it.
func settleLeastBound(start, extra int, replyAt func(candidate int) int) int {
	least := start
	for range 4 {
		next := replyAt(least) + extra
		if next == least {
			break
		}
		least = next
	}
	return least
}

// workPreparationHint adds, to the output of a shortened reply, how to get more in one call: the search that finds the candidates
// left out, and the bound itself. The caller takes it back when the reply would not fit with it.
func workPreparationHint(output map[string]any) map[string]any {
	output["next_action"] = workPreparationNext + " knowledge_query, when the reply has one, continues the search after the candidates shown, or repeats it when none is; a larger max_bytes returns more in one reply."
	return output
}

// trimMemoryUpgrade keeps the upgrade batch when its pages do not fit: first without the orientation of each page (passages of
// the body that comes with it), then without the bodies. A page without its body keeps its reference, its maintenance reference,
// its task, the head of the article and the exact query that reads it, and is not counted as read or quotable. Before, the batch
// went whole, also in answer to the query memory-upgrade, and the agent had to guess a larger max_bytes (2026-11-12). It returns
// what it took and whether the reply fits now.
func trimMemoryUpgrade(reply map[string]any, quoted map[string]string, budget int, size func(any) int) ([]string, bool) {
	upgrade, _ := reply["memory_upgrade"].(map[string]any)
	pages, _ := upgrade["pages"].([]any)
	if len(pages) == 0 {
		return nil, false
	}
	for _, raw := range pages {
		delete(raw.(map[string]any), "orientation")
	}
	taken := []string{"memory_upgrade.pages[].orientation"}
	if size(reply) <= budget {
		return taken, true
	}
	for _, raw := range pages {
		e := raw.(map[string]any)
		p, ok := e["article"].(notebook.Page)
		if !ok {
			return nil, false
		}
		e["article"] = map[string]any{"id": p.ID, "revision": p.Revision, "title": p.Title, "kind": p.Kind, "lesson": p.Lesson}
		e["body_included"] = false
		e["query"] = map[string]any{"operation": "query", "query": "lesson:" + p.ID + "@" + p.Revision}
		e["next_action"] = "Read the page with its query before reviewing it; its ref and maintenance_ref stay valid with this receipt."
		if ref, _ := e["ref"].(string); ref != "" {
			delete(quoted, ref)
		}
	}
	taken = append(taken, "memory_upgrade.pages[].article (each query reads its page whole)")
	if size(reply) <= budget {
		return taken, true
	}
	// the smallest form: without the lesson too (a lesson can be 2,000 bytes, and two of them left no room at the smallest bound,
	// so the batch went whole again: audit of 0.31.0). The references, the title, the task and the query stay.
	for _, raw := range pages {
		if head, ok := raw.(map[string]any)["article"].(map[string]any); ok {
			delete(head, "lesson")
		}
	}
	taken = append(taken, "memory_upgrade.pages[].article.lesson")
	if size(reply) <= budget {
		return taken, true
	}
	// A batch of MemoryUpgradeBatch pages can be larger than the smallest bound even in this form (about 700 bytes a page). The last
	// pages go, one at a time, until the rest fits: they were not reviewed, so the next prepare returns them first. Before, such a
	// bound dropped the whole batch (the first page at least stays; when even one does not fit, the caller drops the batch).
	for len(pages) > 1 {
		pages = pages[:len(pages)-1]
		upgrade["pages"] = pages
		if size(reply) <= budget {
			return append(taken, fmt.Sprintf("memory_upgrade.pages[] after the first %d (the next prepare returns the pages not reviewed)", len(pages))), true
		}
	}
	return taken, false
}

func suppliedPreparationReads(reply map[string]any) []store.KnowledgeReference {
	entries, _ := reply["knowledge"].([]any)
	read := suppliedWorkReads(entries)
	if upgrade, ok := reply["memory_upgrade"].(map[string]any); ok {
		if pages, ok := upgrade["pages"].([]any); ok {
			for _, raw := range pages {
				e := raw.(map[string]any)
				if p, ok := e["article"].(notebook.Page); ok && e["body_included"] == true {
					read = append(read, store.KnowledgeReference{ID: p.ID, Revision: p.Revision})
				}
			}
		}
	}
	return read
}

func suppliedPreparationBytes(reply map[string]any) int {
	n := workContextSize(reply["knowledge"])
	if notices := reply["reading_notices"]; notices != nil {
		n += len(`,"reading_notices":`) + workContextSize(notices)
	}
	if u, ok := reply["memory_upgrade"].(map[string]any); ok && u["pages"] != nil {
		n += workContextSize(u)
	}
	return n
}

// Recovery may update status after the atomic context save. It cannot change
// delivered knowledge: only its newly produced judgment details can be reduced.
func limitRecoveredPreparation(reply map[string]any, requested int, sizing ...func(any) int) error {
	size := workPreparationSizer(sizing)
	budget, err := workOutputBudget(requested)
	if err != nil {
		return err
	}
	if size(reply)+1 <= budget {
		return nil
	}
	if r, ok := reply["reasoning"].(reasoningStatus); ok {
		reply["reasoning"] = map[string]any{"required": r.Required, "started": r.Started, "complete": r.Complete, "wiki_pending": r.WikiPending, "details_omitted": true, "next_action": "Prepare with a larger max_bytes to read saved judgment and trial details."}
	}
	if size(reply)+1 > budget {
		return fmt.Errorf("recovery metadata exceeds max_bytes (%d); prepare again with a larger max_bytes (up to %d)", budget, workSourceBudget*3)
	}
	return nil
}

func workPreparationSizer(sizing []func(any) int) func(any) int {
	if len(sizing) > 0 && sizing[0] != nil {
		// A generation is the complete encoded value, including mutable nested
		// maps, reading accounting and rejected metadata candidates. Comparing
		// bytes avoids mutation hooks and never trusts size/mtime or a hash.
		// Keep this cache local to one reduction pass; post-save recovery gets a
		// fresh host measurement through its separate preparation sizer.
		var previous []byte
		var generation uint64
		measuredGeneration, measured := uint64(0), 0
		return func(value any) int {
			encoded, err := json.Marshal(value)
			if err != nil {
				previous = nil
				generation++
				return sizing[0](value)
			}
			if generation == 0 || !bytes.Equal(previous, encoded) {
				generation++
				previous = encoded
			}
			if measuredGeneration != generation {
				measured = sizing[0](value)
				measuredGeneration = generation
			}
			return measured
		}
	}
	return workContextSize
}
