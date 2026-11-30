package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/store"
)

// 0.46.2: three sentences that go back to the agent said too little, and agents sent the same thing again (found with real agents on
// 0.46.0 and 0.46.1).
//   - The error of a work record's reflection said only that some items remain; what remained (scores, lessons to assess, which
//     conversation) was in reflection.left, left_memory and left_error, which the agent did not read.
//   - A score sent without a usable source_id was refused with one sentence for three different mistakes.
//   - reflect query's targets[] items had no source_id, so copying one into reviews[] made the second mistake.

// workErrors are the errors of a work record's reply, as {kind, ref, error} items.
func workErrors(t *testing.T, result map[string]any, kind string) []string {
	t.Helper()
	var out []string
	for _, e := range asList(result["errors"]) {
		item, _ := e.(map[string]any)
		if item["kind"] == kind {
			text, _ := item["error"].(string)
			out = append(out, text)
		}
	}
	return out
}

// remainingAfterNote records a note that names the first pending conversation of a preparation, which leaves that conversation's
// provisional score unsent, and returns the record's reply.
func remainingAfterNote(t *testing.T, b notebook.Book, query string) map[string]any {
	t.Helper()
	prepared, err := workCall(t, b, "prepare", map[string]any{"query": query})
	if err != nil {
		t.Fatal(err)
	}
	pending := asList(prepared["pending"])
	if len(pending) == 0 {
		t.Fatalf("precondition: the preparation lists a conversation: %v", prepared)
	}
	source, _ := pending[0].(map[string]any)["ref"].(string)
	result, err := workCall(t, b, "record", map[string]any{"receipt": prepared["receipt"], "notes": []any{map[string]any{"title": "README language procedure", "lesson": "Verify requested languages before completing README work.", "applies_to": "README language", "kind": "howto", "scene": "updating README", "sources": []string{source}}}})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestTheReflectionErrorOfAWorkRecordNamesTheScoresThatRemain(t *testing.T) {
	st, scope, _ := reviewFixture(t)
	id, _ := reviewSeed(t, st, scope, 1)
	result := remainingAfterNote(t, notebook.Book{Root: st.Dir, Scope: scope}, "README language")
	errs := workErrors(t, result, "reflection")
	if len(errs) != 1 {
		t.Fatalf("a record that leaves a score unsent says so in one reflection error: %v", result["errors"])
	}
	left := asList(asList(result["reflection"].(map[string]any)["left"]))
	if len(left) != 1 {
		t.Fatalf("precondition: the reflection lists the conversation as left: %v", result["reflection"])
	}
	if !strings.Contains(errs[0], id) || !strings.Contains(errs[0], "provisional scores 1") || !strings.Contains(errs[0], "reviews") {
		t.Fatalf("the error names the conversation and what it still needs (the left line), so it can be answered without reading reflection:\n%s", errs[0])
	}
	if len(errs[0]) > workRemainMax {
		t.Fatalf("the error stays within %d bytes: %d", workRemainMax, len(errs[0]))
	}
}

// A lesson delivered right before a command is assessed with its own source_id; left names the conversation and left_memory the
// delivery. The error names the key to send.
func TestTheReflectionErrorOfAWorkRecordNamesTheLessonsStillToAssess(t *testing.T) {
	st, scope, _, _ := sessionDelivery(t)
	prepared := hookPrepared(t, scope, "owner", "Adjust the size of the screen text.")
	var source string
	var reviews []any
	for _, p := range asList(prepared["pending"]) {
		item := p.(map[string]any)
		if len(asList(item["memory"])) == 0 {
			continue
		}
		source, _ = item["ref"].(string)
		for _, r := range asList(item["reviews"]) {
			reviews = append(reviews, map[string]any{"ref": r.(map[string]any)["ref"], "answer": "unknown", "reason": "The synthetic conversation does not show the answer."})
		}
	}
	if source == "" {
		t.Fatalf("precondition: a pending conversation holds the delivery: %v", prepared["pending"])
	}
	result, err := workCall(t, notebook.Book{Root: st.Dir, Scope: scope}, "record", map[string]any{"session_id": "owner", "turn_id": loadSession(st.Dir, "owner").TurnID, "result": map[string]any{"changed": "Adjusted the size of the screen text."}, "reviews": reviews, "reviewed": []any{source}})
	if err != nil {
		t.Fatal(err)
	}
	errs := workErrors(t, result, "reflection")
	reflection, _ := result["reflection"].(map[string]any)
	leftMemory := asList(reflection["left_memory"])
	if len(errs) != 1 || len(leftMemory) != 1 {
		t.Fatalf("precondition: only the lesson is left, and the record says so: %v", result)
	}
	key, _ := leftMemory[0].(map[string]any)["key"].(string)
	if !strings.Contains(errs[0], key) || !strings.Contains(errs[0], "delivered lessons to assess 1") {
		t.Fatalf("the error names the lesson to assess (its key) and the conversation:\n%s", errs[0])
	}
}

// When what is left cannot be worked out, the receipt says so in left_error; the error of the record carries it.
func TestTheReflectionErrorOfAWorkRecordCarriesWhyWhatIsLeftIsUnknown(t *testing.T) {
	st, scope, _ := reviewFixture(t)
	id, _ := reviewSeed(t, st, scope, 1)
	leftDelivery(t, st, scope, id, "")
	b := notebook.Book{Root: st.Dir, Scope: scope}
	prepared, err := workCall(t, b, "prepare", map[string]any{"query": "README language"})
	if err != nil {
		t.Fatal(err)
	}
	source, _ := asList(prepared["pending"])[0].(map[string]any)["ref"].(string)
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	deliveries := filepath.Join(st.Dir, "records", "memories", sum(scope)+".jsonl")
	if err := os.Chmod(deliveries, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(deliveries, 0o600) })
	result, err := workCall(t, b, "record", map[string]any{"receipt": prepared["receipt"], "reviewed": []any{source}})
	if err != nil {
		t.Fatal(err)
	}
	reflection, _ := result["reflection"].(map[string]any)
	leftError, _ := reflection["left_error"].(string)
	errs := workErrors(t, result, "reflection")
	if leftError == "" || len(errs) != 1 {
		t.Fatalf("precondition: the reflection says it could not work out what is left: %v", result)
	}
	if !strings.Contains(errs[0], "could not work out what is left") || !strings.Contains(errs[0], "query") {
		t.Fatalf("the error says why (left_error), not only that something remains:\n%s", errs[0])
	}
	if len(errs[0]) > workRemainMax {
		t.Fatalf("the error stays within %d bytes: %d", workRemainMax, len(errs[0]))
	}
}

// Many lessons left: the error keeps to its bound, names how many more there are, and reflection itself is not cut.
func TestTheReflectionErrorOfAWorkRecordStaysWithinItsBound(t *testing.T) {
	st, scope, _ := reviewFixture(t)
	ids := []string{}
	for n := 1; n <= 2; n++ {
		id, _ := reviewSeed(t, st, scope, n)
		ids = append(ids, id)
		for k := 0; k < 5; k++ { // five lessons delivered right before commands, each its own delivery
			d := store.MemoryDelivery{ID: fmt.Sprintf("%02d%014x", n, k), Scope: scope, Request: "fix the README", Parent: id, Tool: "Bash make test", At: time.Now(),
				Quotes: []store.MemoryQuote{{Key: fmt.Sprintf("feedback:%016x", n*100+k), ID: fmt.Sprintf("%016x", n*100+k), Request: "earlier request", Summary: "earlier summary", Reply: "earlier reply"}}}
			if err := st.SaveMemoryDelivery(d); err != nil {
				t.Fatal(err)
			}
		}
	}
	b := notebook.Book{Root: st.Dir, Scope: scope}
	prepared, err := workCall(t, b, "prepare", map[string]any{"query": "README language"})
	if err != nil {
		t.Fatal(err)
	}
	reviewed := []any{}
	for _, p := range asList(prepared["pending"]) {
		reviewed = append(reviewed, p.(map[string]any)["ref"])
	}
	result, err := workCall(t, b, "record", map[string]any{"receipt": prepared["receipt"], "reviewed": reviewed})
	if err != nil {
		t.Fatal(err)
	}
	errs := workErrors(t, result, "reflection")
	reflection, _ := result["reflection"].(map[string]any)
	if len(errs) != 1 || len(asList(reflection["left"])) != 2 || len(asList(reflection["left_memory"])) != 10 {
		t.Fatalf("precondition: two long-id conversations and ten lessons are left: %v", result)
	}
	if len(errs[0]) > workRemainMax {
		t.Fatalf("the error stays within %d bytes: %d\n%s", workRemainMax, len(errs[0]), errs[0])
	}
	if !strings.Contains(errs[0], "(+8 more)") {
		t.Fatalf("the error says how many lessons it leaves out:\n%s", errs[0])
	}
	if strings.Count(errs[0], "feedback:") > workRemainKeys {
		t.Fatalf("the error names at most %d keys:\n%s", workRemainKeys, errs[0])
	}
	if !strings.Contains(errs[0], ids[0]) || !strings.Contains(errs[0], ids[1]) {
		t.Fatalf("each conversation with lessons left is named:\n%s", errs[0])
	}
}

// A work record names at most the two conversations of its preparation (ids of 16 hex digits), so the rest of the bound is shown on
// the text itself: more conversations than workRemainLines are counted, not listed, and long ids, keys and reasons are cut to fit.
func TestAWorkRecordErrorIsBoundedWhateverTheReflectionHolds(t *testing.T) {
	line := " (provisional scores 1: send reviews with your own truth yes, no or unknown (unknown when you cannot tell; it is your provisional score, not the person's answer))"
	few := reflectResult{Complete: true}
	for i := 0; i < 5; i++ {
		few.Left = append(few.Left, fmt.Sprintf("%016x", i)+line)
	}
	if msg := workRemainError(few); strings.Count(msg, "(provisional scores 1") != workRemainLines || !strings.Contains(msg, "(+2 more)") || len(msg) > workRemainMax {
		t.Fatalf("three conversations are named and the other two counted, within %d bytes (%d):\n%s", workRemainMax, len(msg), msg)
	}
	huge := reflectResult{LeftError: "could not work out what is left (" + strings.Repeat("e", 3000) + "). Run query to see the conversations still pending"}
	for i := 0; i < 5; i++ {
		huge.Left = append(huge.Left, strings.Repeat(fmt.Sprint(i), 500)+line)
		huge.LeftMemory = append(huge.LeftMemory, reflectReceipt{SourceID: strings.Repeat("s", 300), Key: "lesson:" + strings.Repeat(fmt.Sprint(i), 300)})
	}
	msg := workRemainError(huge)
	if len(msg) > workRemainMax || strings.Contains(msg, "\n") {
		t.Fatalf("long ids, keys and reasons stay within %d bytes on one line (%d):\n%s", workRemainMax, len(msg), msg)
	}
	for i := 0; i < workRemainLines; i++ {
		if !strings.Contains(msg, strings.Repeat(fmt.Sprint(i), 20)) {
			t.Fatalf("every conversation that is named keeps its start, cut to its share (missing %d):\n%s", i, msg)
		}
	}
}

var scoringRefusalMax = 400 // what a refusal of a score may take: one sentence, ids and spec names only

func TestAScoreWithoutASourceIDSaysWhatToSend(t *testing.T) {
	st, scope, h := reviewFixture(t)
	_, trace := reviewSeed(t, st, scope, 1)
	out := reflectCall(t, h, map[string]any{"operation": "submit", "reviews": []map[string]string{{"trace_id": trace, "truth": "unknown", "reason": "not shown"}}})
	msg := reviewReceiptError(t, out)
	if !strings.Contains(msg, "needs source_id") || !strings.Contains(msg, "sources[].targets[].source_id") || strings.Contains(msg, "source_material") || strings.Contains(msg, "no scoring target") {
		t.Fatalf("a missing source_id is said as such, with where to read it (the targets[] item, as how_to_submit says):\n%s", msg)
	}
	if len(msg) > scoringRefusalMax {
		t.Fatalf("within %d bytes: %d", scoringRefusalMax, len(msg))
	}
}

// Every refusal that sends the agent to reflect query for the ids of a score points at the targets[] item (source_id and trace_id), the
// place how_to_submit names, and not at the conversation's source_material, which reads as a second place to take the id from.
func TestEveryScoreRefusalPointsAtTheTargetsItemForItsIDs(t *testing.T) {
	st, scope, h := reviewFixture(t)
	id, trace := reviewSeed(t, st, scope, 1)
	for _, tc := range []struct{ name, source, trace string }{
		{"neither", "", ""},
		{"no source_id", "", trace},
		{"a source_id the project does not have", "00000000000000ff", trace},
		{"no trace_id", id, ""},
		{"another trace_id", id, "00000000000000ee"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := reflectCall(t, h, map[string]any{"operation": "submit", "reviews": []map[string]string{{"source_id": tc.source, "trace_id": tc.trace, "truth": "unknown", "reason": "not shown"}}})
			msg := reviewReceiptError(t, out)
			if !strings.Contains(msg, "targets[]") || strings.Contains(msg, "source_material") {
				t.Fatalf("the refusal names the targets[] item the ids are copied from, and not source_material:\n%s", msg)
			}
			if len(msg) > scoringRefusalMax {
				t.Fatalf("within %d bytes: %d", scoringRefusalMax, len(msg))
			}
		})
	}
}

func TestAScoreForAConversationTheProjectDoesNotHaveNamesTheOnesThatWait(t *testing.T) {
	st, scope, h := reviewFixture(t)
	id1, trace := reviewSeed(t, st, scope, 1)
	id2, _ := reviewSeed(t, st, scope, 2)
	out := reflectCall(t, h, map[string]any{"operation": "submit", "reviews": []map[string]string{{"source_id": "00000000000000ff", "trace_id": trace, "truth": "unknown", "reason": "not shown"}}})
	msg := reviewReceiptError(t, out)
	for _, want := range []string{"00000000000000ff", id1, id2} {
		if !strings.Contains(msg, want) {
			t.Fatalf("the refusal names the id it was given and the conversations that wait for a score (missing %s):\n%s", want, msg)
		}
	}
	if len(msg) > scoringRefusalMax {
		t.Fatalf("within %d bytes: %d", scoringRefusalMax, len(msg))
	}
}

func TestAScoreForAnotherTraceNamesTheTargetsOfThatConversation(t *testing.T) {
	st, scope, h := reviewFixture(t)
	id, trace := reviewSeed(t, st, scope, 1)
	for _, tc := range []struct{ name, trace, want string }{
		{"a trace_id the conversation does not have", "00000000000000ee", `"00000000000000ee"`},
		{"no trace_id", "", "needs trace_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := reflectCall(t, h, map[string]any{"operation": "submit", "reviews": []map[string]string{{"source_id": id, "trace_id": tc.trace, "truth": "unknown", "reason": "not shown"}}})
			msg := reviewReceiptError(t, out)
			if !strings.Contains(msg, tc.want) || !strings.Contains(msg, trace) || !strings.Contains(msg, "done-as-asked") || !strings.Contains(msg, id) {
				t.Fatalf("the refusal names the conversation, the trace_id it was given, and the conversation's targets (trace_id and spec):\n%s", msg)
			}
			if len(msg) > scoringRefusalMax {
				t.Fatalf("within %d bytes: %d", scoringRefusalMax, len(msg))
			}
		})
	}
}

// What a refusal quotes of the request is cut and escaped, so a long or odd id cannot make it long, and it never holds the text of
// a conversation.
func TestARefusedScoreStaysWithinItsBoundWhateverIsSent(t *testing.T) {
	st, scope, h := reviewFixture(t)
	long := strings.Repeat("c", 150)
	id, trace := reviewSeedAs(t, st, scope, "1"+long, 1, 0)
	reviewSeedAs(t, st, scope, "2"+long, 2, 0)
	odd := strings.Repeat("\n\"\x01\u00e9", 2000)
	for _, tc := range []struct{ name, source, trace string }{
		{"a long unknown source_id", odd, trace},
		{"a long unknown trace_id", id, odd},
		{"neither", odd, odd},
		{"no source_id and a long trace_id", "", odd},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := reflectCall(t, h, map[string]any{"operation": "submit", "reviews": []map[string]string{{"source_id": tc.source, "trace_id": tc.trace, "truth": "unknown", "reason": "not shown"}}})
			msg := reviewReceiptError(t, out)
			if len(msg) > scoringRefusalMax || strings.Contains(msg, "README") || strings.Contains(msg, "\n") {
				t.Fatalf("the refusal is one line within %d bytes and holds ids only (%d):\n%q", scoringRefusalMax, len(msg), msg)
			}
		})
	}
}

// reviewReceiptError is the error of the only review in a reflect submit's reply.
func reviewReceiptError(t *testing.T, out map[string]any) string {
	t.Helper()
	reviews := asList(out["reviews"])
	if len(reviews) != 1 || out["complete"] == true {
		t.Fatalf("the refused score is reported in its receipt: %v", out)
	}
	msg, _ := reviews[0].(map[string]any)["error"].(string)
	if msg == "" {
		t.Fatalf("the receipt carries the refusal: %v", out)
	}
	return msg
}

// The agent copies a targets[] item into reviews[]: it must carry the source_id the score is sent with, in a conversation listed
// whole and in one listed as a head.
func TestReflectQueryTargetsCarryTheSourceIDToSend(t *testing.T) {
	st, scope, h := reviewFixture(t)
	ids, traces := []string{}, []string{}
	for n := 1; n <= 3; n++ {
		id, trace := reviewSeed(t, st, scope, n)
		ids, traces = append(ids, id), append(traces, trace)
	}
	// the first conversation is scored already: it is listed (its wiki is unsorted) without a target, so the next two are the ones
	// that wait for a score, and the third of the three is listed as a head
	if out := reflectCall(t, h, map[string]any{"operation": "submit", "reviews": []map[string]string{{"source_id": ids[0], "trace_id": traces[0], "truth": "unknown", "reason": "The synthetic conversation does not show the answer."}}}); out["complete"] != true {
		t.Fatalf("precondition: the first score is saved: %v", out)
	}
	q := reflectCall(t, h, map[string]any{"operation": "query"})
	sources := asList(q["sources"])
	if len(sources) != 3 || sources[2].(map[string]any)["head"] != true {
		t.Fatalf("precondition: three conversations are listed, the last as a head: %v", q["sources"])
	}
	reviews := []map[string]any{}
	for _, s := range sources {
		source := s.(map[string]any)
		id := source["source_material"].(map[string]any)["id"]
		for _, x := range asList(source["targets"]) {
			target := x.(map[string]any)
			if target["source_id"] != id {
				t.Fatalf("each target carries the source_id its score is sent with (the id of its conversation %v, head: %v): %v", id, source["head"], target)
			}
			review := map[string]any{"truth": "unknown", "reason": "The synthetic conversation does not show the answer."}
			for _, field := range []string{"source_id", "trace_id"} { // what the agent copies from the item
				review[field] = target[field]
			}
			reviews = append(reviews, review)
		}
	}
	if len(reviews) != 2 || reviews[1]["source_id"] != ids[2] {
		t.Fatalf("precondition: the targets of the second conversation and of the head are listed: %v", reviews)
	}
	out := reflectCall(t, h, map[string]any{"operation": "submit", "reviews": reviews})
	for _, r := range asList(out["reviews"]) {
		if e := r.(map[string]any)["error"]; e != nil {
			t.Fatalf("a score made of a copied target is accepted: %v", out)
		}
	}
}

func TestReviewQueryTargetsCarryTheSourceIDToSend(t *testing.T) {
	st, scope, h := reviewFixture(t)
	reviewSeed(t, st, scope, 1)
	q := reviewCall(t, h, map[string]any{"operation": "query"})
	pending := asList(q["pending"])
	if len(pending) != 1 {
		t.Fatalf("precondition: one conversation waits: %v", q)
	}
	task := pending[0].(map[string]any)
	for _, x := range asList(task["targets"]) {
		if x.(map[string]any)["source_id"] != task["source_material"].(map[string]any)["id"] {
			t.Fatalf("a target of the scoring query carries the source_id too: %v", x)
		}
	}
}

// how_to_submit says where the pair of a score is copied from, in the words of the memory part (a source_id as in a listed item).
func TestHowToSubmitSaysAScoreIsCopiedFromATargetsItem(t *testing.T) {
	if !regexp.MustCompile(`reviews:\[\{source_id,trace_id,truth,reason\}\][^;]*targets\[\]`).MatchString(reflectHowToSubmit) {
		t.Fatalf("how_to_submit says source_id and trace_id of a score come from a targets[] item:\n%s", reflectHowToSubmit)
	}
}
