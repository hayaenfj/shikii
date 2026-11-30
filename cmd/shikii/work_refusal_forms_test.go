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

// A receipt that goes on with a proposal only carries the query the work was started with (memory-upgrade or memory-optimize), and that is
// the query in force when the 64-article limit refuses it. The refusal shows the prepare that goes on with the upgrade whichever of the two
// the work was started with: with the query this call sent (none) it would show <topic words>, and with the work's own query as it is it
// would show memory-optimize, which reviews every article again. Both are the sandbox's prepare, sent as the refusal shows it.
func TestTheArticleLimitRefusalOfAProposalOnlyCallShowsThePrepareThatContinuesTheUpgrade(t *testing.T) {
	for _, started := range []string{"memory-upgrade", "memory-optimize"} {
		t.Run(started, func(t *testing.T) {
			repo, root, b := upgradeBatchFixture(t, 70)
			runHook(t, "user-prompt-submit", map[string]any{"session_id": "limit", "cwd": repo, "prompt": "Check the routing implementation."})
			v, err := workCall(t, b, "prepare", map[string]any{"session_id": "limit", "turn_id": loadSession(root, "limit").TurnID, "query": started})
			if err != nil {
				t.Fatal(err)
			}
			receipt, refusal := v["receipt"], ""
			for batch := 1; batch <= 9 && refusal == ""; batch++ {
				items := []any{}
				for _, raw := range v["memory_upgrade"].(map[string]any)["pages"].([]any) {
					items = append(items, map[string]any{"ref": raw.(map[string]any)["maintenance_ref"], "reason": "Checked the article against its sources."})
				}
				if r, err := workCall(t, b, "record", map[string]any{"receipt": receipt, "maintenance": items}); err != nil || r["complete"] != true {
					t.Fatalf("batch %d is recorded: %v %v", batch, r, err)
				}
				next, err := workCall(t, b, "prepare", map[string]any{"receipt": receipt, "proposal": "Check the routing implementation before changing it."})
				if err != nil {
					refusal = err.Error()
					break
				}
				v = next
			}
			if !strings.Contains(refusal, "64 article-revision limit") {
				t.Fatalf("batches of a proposal-only receipt reach the limit of 64 article revisions: %q", refusal)
			}
			if len(refusal) > refusalFormMax {
				t.Errorf("the refusal is %d bytes, over %d: %s", len(refusal), refusalFormMax, refusal)
			}
			form := refusedObject(t, refusal)
			if form["query"] != "memory-upgrade" || form["receipt"] != nil {
				t.Fatalf("the form goes on with the upgrade, whichever query the work was started with, and holds no receipt: %v", form)
			}
			fresh, err := workCall(t, b, "prepare", form)
			if err != nil {
				t.Fatalf("the prepare the refusal shows is accepted as shown: %v", err)
			}
			upgrade, _ := fresh["memory_upgrade"].(map[string]any)
			pages, _ := upgrade["pages"].([]any)
			if upgrade == nil || upgrade["reviewed"] != float64(60) || len(pages) != 10 {
				t.Errorf("sent as shown, the upgrade takes up where it stopped: %v", upgrade)
			}
		})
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

// The refusals repeat the query the agent sent, and JSON makes some characters longer (a control character is six bytes, a quote or a
// backslash two), so a query that is short as sent can make a refusal that is long. The length that counts is the query as the form shows
// it. Each query is sent to both refusals: the one for a call that gives only one id, and the one for a work at its limit.
func TestARefusalThatShowsAPrepareStaysShortWhateverTheQueryIsMadeOf(t *testing.T) {
	b, _ := loopBook(t)
	for _, c := range []struct {
		name     string
		query    string
		repeated bool // the form repeats the query (at most 100 bytes as JSON shows it), else it leaves the query for the agent to write
		direct   bool // only the refusal built from the request, not the one a call reaches (the call's JSON replaces a byte that is not UTF-8)
	}{
		{"control characters, 100 of them", strings.Repeat("\x01", 100), false, false},
		{"control characters, 96 bytes as JSON", strings.Repeat("\x01", 16), true, false},
		{"control characters, 102 bytes as JSON", strings.Repeat("\x01", 17), false, false},
		{"quotes, 100 bytes as JSON", strings.Repeat(`"`, 50), true, false},
		{"quotes, 200 bytes as JSON", strings.Repeat(`"`, 100), false, false},
		{"backslashes, 200 bytes as JSON", strings.Repeat(`\`, 100), false, false},
		{"line separators between letters, 139 bytes as JSON", strings.Repeat("x\u2028", 20) + "x", false, false},
		{"characters HTML would escape, left as they are", strings.Repeat("<&>", 33), true, false},
		{"Japanese, 99 bytes", strings.Repeat("\u3042", 33), true, false},
		{"bytes that are not UTF-8", strings.Repeat("\xff", 100), false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			refusals := map[string]string{"limit": withPrepareForm(errWorkArticleLimit, workRequest{Query: c.query}).Error()}
			if !c.direct {
				_, err := workCall(t, b, "prepare", map[string]any{"session_id": "subagent", "query": c.query})
				if err == nil {
					t.Fatal("a session_id without a turn_id is refused")
				}
				refusals["ids"] = err.Error()
			}
			for which, refusal := range refusals {
				if len(refusal) > refusalFormMax {
					t.Errorf("the %s refusal is %d bytes, over %d: %.200s", which, len(refusal), refusalFormMax, refusal)
				}
				form := refusedObject(t, refusal)
				want := "<topic words>"
				if c.repeated {
					want = c.query
				}
				if form["query"] != want {
					t.Errorf("the %s refusal shows the query %q, want %q", which, form["query"], want)
				}
			}
			if form := refusedObject(t, refusals["limit"]); !c.direct {
				if form["request"] == "<the task>" {
					form["request"] = "Check the form that was sent."
				}
				if v, err := workCall(t, b, "prepare", form); err != nil || v["receipt"] == nil {
					t.Errorf("the prepare the limit refusal shows is accepted as shown once its task is written: %v %v", v, err)
				}
			}
		})
	}
}
