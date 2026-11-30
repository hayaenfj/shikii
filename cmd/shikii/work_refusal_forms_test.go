package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// refusedObject returns the JSON object a refusal shows: from its first brace to the brace that closes it (strings are skipped).
func refusedObject(t *testing.T, refusal string) map[string]any {
	t.Helper()
	start := strings.Index(refusal, "{")
	if start < 0 {
		t.Fatalf("the refusal shows no JSON object to send: %s", refusal)
	}
	depth, inString := 0, false
	for i := start; i < len(refusal); i++ {
		switch c := refusal[i]; {
		case inString && c == '\\':
			i++
		case c == '"':
			inString = !inString
		case inString:
		case c == '{':
			depth++
		case c == '}':
			if depth--; depth == 0 {
				var object map[string]any
				if err := json.Unmarshal([]byte(refusal[start:i+1]), &object); err != nil {
					t.Fatalf("the object the refusal shows is not JSON (%v): %s", err, refusal)
				}
				return object
			}
		}
	}
	t.Fatalf("the object the refusal shows is never closed: %s", refusal)
	return nil
}

// refusalFormMax fixes the length of the refusals that show a prepare to send: the form with its values, and the words around it.
const refusalFormMax = 400

// A work that has registered 64 article revisions is refused with the prepare that goes on with the memory upgrade, values filled in. The
// test reaches the refusal the way a nap does (seven batches of ten articles on one receipt), then sends the object the refusal shows.
func TestTheArticleLimitRefusalShowsThePrepareThatContinuesTheUpgrade(t *testing.T) {
	repo, root, b := upgradeBatchFixture(t, 70)
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "limit", "cwd": repo, "prompt": "Check the routing implementation."})
	v, err := workCall(t, b, "prepare", map[string]any{"session_id": "limit", "turn_id": loadSession(root, "limit").TurnID, "query": "memory-upgrade"})
	if err != nil {
		t.Fatal(err)
	}
	receipt, refusal := v["receipt"], ""
	for batch := 1; batch <= 8 && refusal == ""; batch++ {
		items := []any{}
		for _, raw := range v["memory_upgrade"].(map[string]any)["pages"].([]any) {
			items = append(items, map[string]any{"ref": raw.(map[string]any)["maintenance_ref"], "reason": "Checked the article against its sources."})
		}
		if r, err := workCall(t, b, "record", map[string]any{"receipt": receipt, "maintenance": items}); err != nil || r["complete"] != true {
			t.Fatalf("batch %d is recorded: %v %v", batch, r, err)
		}
		next, err := workCall(t, b, "prepare", map[string]any{"receipt": receipt, "query": "memory-upgrade"})
		if err != nil {
			refusal = err.Error()
			break
		}
		v = next
	}
	if !strings.Contains(refusal, "64 article-revision limit") {
		t.Fatalf("seven batches on one receipt reach the limit of 64 article revisions: %q", refusal)
	}
	if len(refusal) > refusalFormMax {
		t.Errorf("the refusal is %d bytes, over %d: %s", len(refusal), refusalFormMax, refusal)
	}
	form := refusedObject(t, refusal)
	if form["query"] != "memory-upgrade" || form["receipt"] != nil {
		t.Errorf("the form goes on with the upgrade and holds no receipt: %v", form)
	}
	fresh, err := workCall(t, b, "prepare", form)
	if err != nil {
		t.Fatalf("the prepare the refusal shows is accepted as shown: %v", err)
	}
	upgrade := fresh["memory_upgrade"].(map[string]any)
	if fresh["receipt"] == receipt || upgrade["reviewed"] != float64(60) || len(upgrade["pages"].([]any)) != 10 {
		t.Errorf("a new context holds the ten articles that are left: reviewed %v, %d pages", upgrade["reviewed"], len(upgrade["pages"].([]any)))
	}
}

// A call that passes only one of the hook's ids is refused with the prepare that needs none, with the query it sent.
func TestTheIdsRefusalShowsThePrepareThatNeedsNoIds(t *testing.T) {
	b, _ := loopBook(t)
	for _, query := range []string{"memory-upgrade", "memory-optimize", "invoice routing"} {
		_, err := workCall(t, b, "prepare", map[string]any{"session_id": "subagent", "query": query})
		if err == nil || !strings.Contains(err.Error(), "pass both session_id and turn_id from this request's hook") {
			t.Fatalf("a session_id without a turn_id is refused: %v", err)
		}
		if len(err.Error()) > refusalFormMax {
			t.Errorf("the refusal is %d bytes, over %d: %s", len(err.Error()), refusalFormMax, err)
		}
		form := refusedObject(t, err.Error())
		if form["query"] != query || form["session_id"] != nil || form["turn_id"] != nil {
			t.Errorf("the form carries the query that was sent and no ids: %v", form)
		}
		// the task of the memory upgrade is known and written in; any other is left for the agent
		want := "<the task>"
		if query != "invoice routing" {
			want = "Review the next batch of the memory upgrade."
		}
		if form["request"] != want {
			t.Errorf("the form holds the task %q: %v", want, form)
		}
		if form["request"] == "<the task>" {
			form["request"] = "Review the next batch of the memory."
		}
		if v, err := workCall(t, b, "prepare", form); err != nil || v["receipt"] == nil {
			t.Fatalf("the prepare the refusal shows is accepted once its task is written: %v %v", v, err)
		}
	}
	// a query that is too long to repeat is not repeated: the refusal stays as short as it is
	_, err := workCall(t, b, "prepare", map[string]any{"session_id": "subagent", "query": strings.Repeat("long ", 300)})
	if err == nil || len(err.Error()) > refusalFormMax || !strings.Contains(err.Error(), `"query":"<topic words>"`) {
		t.Fatalf("a long query is left for the agent to write: %v", err)
	}
}
