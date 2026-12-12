package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// A lesson that the reflection found unused many times through one door, for one audience (the conversation's own agent, or the
// subagents), is not delivered there to that audience again, even when the other audience found it helpful. Recorded effects of
// 2026-12 (2955 tool-call assessments): one lesson was delivered 352 times at git log, 270 of them to subagents, and the subagents
// found it helpful 0 times; the pooled count (7 helpful, all by the conversation's agent) kept it from ever going silent.

// seedAudience saves n assessments of key through the door of template, each for its own delivery: to subagents (child) or to the
// conversation's own agent. first is the first delivery id number used (the ids must not repeat across calls).
func seedAudience(t *testing.T, st store.Store, scope string, template store.MemoryDelivery, key string, child bool, result string, n, first int) {
	t.Helper()
	for i := 0; i < n; i++ {
		d := template
		d.ID = fmt.Sprintf("%016x", 0x700000+first+i)
		d.Agent, d.Session = "", ""
		a := store.MemoryAssessment{SourceID: d.ID, Key: key, Result: result, Decision: "test", Evidence: "test"}
		if child {
			d.Agent, d.Session = fmt.Sprintf("sub-%d", first+i), "a"
			a.Agent = d.Agent
		} else {
			a.InRequest = true
		}
		if err := st.SaveMemoryDelivery(d); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveMemoryAssessment(scope, a); err != nil {
			t.Fatal(err)
		}
	}
}

// subagentToolHook runs the PreToolUse hook of a subagent of session (agent_id set), without starting a request.
func subagentToolHook(t *testing.T, scope, session, agentID, command string) string {
	t.Helper()
	out := runHook(t, "tool-lesson", map[string]any{"session_id": session, "cwd": scope, "agent_id": agentID, "agent_type": "general-purpose", "hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": map[string]any{"command": command}})
	assertOnlyContext(t, out)
	return out
}

// audienceFixture delivers the commit lesson once at git commit (the template of the seeded deliveries) and returns its key.
func audienceFixture(t *testing.T) (st store.Store, scope string, template store.MemoryDelivery, key string) {
	t.Helper()
	st, scope, _, ids := toolLessonFixture(t)
	if ctx := feedbackContext(t, toolHook(t, scope, "a", toolPrompt, "Bash", map[string]any{"command": "git commit -m x"})); !strings.Contains(ctx, ids["commit"]) {
		t.Fatalf("precondition: the lesson is delivered at git commit:\n%s", ctx)
	}
	template = lastToolDelivery(t, st, scope)
	if template.Phrase != "git commit" {
		t.Fatalf("precondition: the door is recorded: %q", template.Phrase)
	}
	return st, scope, template, ids["commit"]
}

// Subagents found the lesson unused 20 times through git commit and never helpful; the conversation's own agent found it helpful once
// (so the pooled count never goes silent). The subagents are not given it again, and the conversation's own agent still is.
func TestALessonUnusedByTwentySubagentsIsNotDeliveredToSubagentsAgain(t *testing.T) {
	st, scope, template, key := audienceFixture(t)
	seedAudience(t, st, scope, template, key, false, "helpful", 1, 0)
	seedAudience(t, st, scope, template, key, true, "unused", 20, 100)
	if out := subagentToolHook(t, scope, "a", "sub-new", "git commit -m y"); out != "" {
		t.Fatalf("subagents found it unused 20 times and never helpful at git commit: not delivered to a subagent again:\n%s", out)
	}
	ctx := feedbackContext(t, toolHook(t, scope, "b", toolPrompt, "Bash", map[string]any{"command": "git commit -m y"}))
	if !strings.Contains(ctx, key) {
		t.Fatalf("the conversation's own agent found it helpful once: it is still delivered to it:\n%s", ctx)
	}
}

// The line is 20: one fewer unused, or one helpful by a subagent among them, and the subagents are still given the lesson. The
// conversation's own agent found it helpful once in each case, so the pooled count (unused twice and never helpful) is not what
// decides here.
func TestTheSubagentSilenceNeedsTwentyUnusedAndNoHelpfulOfTheirs(t *testing.T) {
	for name, c := range map[string]struct{ unused, helpful int }{
		"nineteen unused":                  {19, 0},
		"twenty unused and one helpful":    {20, 1},
		"a helpful one among the nineteen": {19, 1},
	} {
		t.Run(name, func(t *testing.T) {
			st, scope, template, key := audienceFixture(t)
			seedAudience(t, st, scope, template, key, false, "helpful", 1, 0)
			seedAudience(t, st, scope, template, key, true, "unused", c.unused, 100)
			seedAudience(t, st, scope, template, key, true, "helpful", c.helpful, 200)
			ctx := feedbackContext(t, subagentToolHook(t, scope, "a", "sub-new", "git commit -m y"))
			if !strings.Contains(ctx, key) {
				t.Fatalf("not yet silent for subagents (%+v):\n%s", c, ctx)
			}
		})
	}
}

// The same holds for the conversation's own agent: 20 unused and none helpful of its own, and it is silent there, although a subagent
// found the lesson helpful; the subagents are still given it.
func TestALessonUnusedByTheConversationsAgentTwentyTimesIsSilentToItOnly(t *testing.T) {
	st, scope, template, key := audienceFixture(t)
	seedAudience(t, st, scope, template, key, true, "helpful", 1, 0)
	seedAudience(t, st, scope, template, key, false, "unused", 20, 100)
	if out := toolHook(t, scope, "b", toolPrompt, "Bash", map[string]any{"command": "git commit -m y"}); out != "" {
		t.Fatalf("the conversation's agent found it unused 20 times and never helpful: silent to it:\n%s", out)
	}
	ctx := feedbackContext(t, subagentToolHook(t, scope, "b", "sub-new", "git commit -m y"))
	if !strings.Contains(ctx, key) {
		t.Fatalf("a subagent found it helpful: it is still delivered to subagents:\n%s", ctx)
	}
}

// Silent for subagents at git commit, the lesson still comes to them through another door it names in the same command line.
func TestASubagentSilenceIsPerDoor(t *testing.T) {
	st, scope, template, key := audienceFixture(t)
	seedAudience(t, st, scope, template, key, false, "helpful", 1, 0)
	seedAudience(t, st, scope, template, key, true, "unused", 20, 100)
	if out := subagentToolHook(t, scope, "a", "sub-new", "git commit -m y"); out != "" {
		t.Fatalf("precondition: silent to subagents at git commit:\n%s", out)
	}
	ctx := feedbackContext(t, subagentToolHook(t, scope, "a", "sub-new", "git commit -m y && gh release create v0.12.0 --draft"))
	if !strings.Contains(ctx, key) {
		t.Fatalf("the lesson names gh release, which no subagent found unused: it arrives through that door:\n%s", ctx)
	}
}

// reviseLesson saves a new revision of the lesson key names, with a body added and the condition (applies_to) left alone, or changed
// when appliesTo is not empty, and returns its key.
func reviseLesson(t *testing.T, st store.Store, scope, key, appliesTo string) string {
	t.Helper()
	book := notebook.Book{Root: st.Dir, Scope: scope}
	id := strings.Split(key, ":")[1]
	current, err := book.Query("lesson:" + id)
	if err != nil || len(current.Lessons) != 1 {
		t.Fatalf("premise: the lesson is readable: %v", err)
	}
	p := current.Lessons[0]
	sources := []string{}
	for _, s := range p.Sources {
		sources = append(sources, s.ID)
	}
	if appliesTo == "" {
		appliesTo = p.AppliesTo
	}
	body := "A note added later; the condition is the same."
	revised, err := book.Ingest(notebook.Draft{ID: p.ID, Title: p.Title, Lesson: p.Lesson, AppliesTo: appliesTo, Kind: p.Kind, Scene: p.Scene, Body: &body, Sources: sources})
	if err != nil || revised.Page.Revision == p.Revision {
		t.Fatalf("premise: the edit makes a new revision: %v", err)
	}
	return "lesson:" + id + ":" + revised.Page.Revision
}

// The count of each audience goes with the lesson, not with one revision of it: an edit that leaves the title, the lesson and
// applies_to alone makes a new revision and the subagents are still not given it, and an edit of the condition starts the count
// again (as for the pooled count, TestSilenceAtADoorSurvivesAnEditThatLeavesTheConditionAlone).
func TestASubagentSilenceSurvivesABodyEditAndARepairedConditionLiftsIt(t *testing.T) {
	st, scope, template, key := audienceFixture(t)
	seedAudience(t, st, scope, template, key, false, "helpful", 1, 0)
	seedAudience(t, st, scope, template, key, true, "unused", 20, 100)
	if out := subagentToolHook(t, scope, "a", "sub-before", "git commit -m y"); out != "" {
		t.Fatalf("precondition: silent to subagents at git commit:\n%s", out)
	}
	reviseLesson(t, st, scope, key, "")
	if out := subagentToolHook(t, scope, "a", "sub-edited", "git commit -m y"); out != "" {
		t.Fatalf("a body edit does not start the count again: still silent to subagents at git commit:\n%s", out)
	}
	repaired := reviseLesson(t, st, scope, key, "right before git commit in shikii")
	if ctx := feedbackContext(t, subagentToolHook(t, scope, "a", "sub-repaired", "git commit -m y")); !strings.Contains(ctx, repaired) {
		t.Fatalf("a repaired condition gets a new start for subagents:\n%s", ctx)
	}
}

// The same for the conversation's own agent: its silence at a door goes with the lesson through a body edit.
func TestAConversationAgentSilenceSurvivesABodyEdit(t *testing.T) {
	st, scope, template, key := audienceFixture(t)
	seedAudience(t, st, scope, template, key, true, "helpful", 1, 0)
	seedAudience(t, st, scope, template, key, false, "unused", 20, 100)
	if out := toolHook(t, scope, "b", toolPrompt, "Bash", map[string]any{"command": "git commit -m y"}); out != "" {
		t.Fatalf("precondition: silent to the conversation's agent at git commit:\n%s", out)
	}
	reviseLesson(t, st, scope, key, "")
	if out := toolHook(t, scope, "c", toolPrompt, "Bash", map[string]any{"command": "git commit -m y"}); out != "" {
		t.Fatalf("a body edit does not start the count again: still silent to the conversation's agent:\n%s", out)
	}
}
