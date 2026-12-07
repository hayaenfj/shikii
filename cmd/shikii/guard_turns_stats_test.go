package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// turnRec is one line of records/guards.jsonl for the tests of the per-check turn counts.
func turnRec(session, turn, id string, pass bool, checked *bool, opts ...func(*guardRecord)) guardRecord {
	r := guardRecord{At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Session: session, Turn: turn, Guard: id, Pass: pass, Checked: checked}
	for _, o := range opts {
		o(&r)
	}
	return r
}

func asRecheck(r *guardRecord)    { r.Recheck = true }
func asUnverified(r *guardRecord) { r.Unverified = true }
func asTool(r *guardRecord)       { r.Tool = true }

func turnGuards() []guard {
	return append(builtinGuards(),
		guard{ID: "words", Kind: guardKindForbiddenWords, Title: "t", Words: []string{"X"}, Enabled: true},
		guard{ID: "pair", Kind: guardKindPairedFiles, Title: "t", Pairs: [][]string{{"a", "b"}}, Enabled: true},
		guard{ID: "body", Kind: guardKindCommitBody, Title: "t", Required: []string{"Problem"}, Enabled: true},
		guard{ID: "cmds", Kind: guardKindForbiddenCommands, Title: "t", Patterns: []string{"x"}, Example: "x", Enabled: true},
	)
}

// A check's turns are told by the records the turn has for it. The turn is checked when any record says it had something to look at
// (a stop that had it, and a later recheck that found nothing left, is a checked turn), empty when records say it had nothing and none
// says it had, and unknown otherwise (records from before the field, a check that could not observe, and a record marked unverified
// whatever it says). A stopped turn is counted as stopped whichever of the three it is.
func TestCountGuardTurnsTellsACheckedTurnFromAnEmptyAndAnUnknownOne(t *testing.T) {
	yes, no := boolRef(true), boolRef(false)
	for _, c := range []struct {
		name string
		recs []guardRecord
		want guardTurnStats
	}{
		{"every record says nothing to look at", []guardRecord{turnRec("s", "t", "words", true, no), turnRec("s", "t", "words", true, no, asRecheck), turnRec("s", "t", "words", true, no, asTool)}, guardTurnStats{Empty: 1}},
		{"one record says it had something, the others nothing", []guardRecord{turnRec("s", "t", "words", true, no), turnRec("s", "t", "words", true, yes, asRecheck), turnRec("s", "t", "words", true, no, asTool)}, guardTurnStats{Checked: 1}},
		{"one record says it had something, the others do not tell", []guardRecord{turnRec("s", "t", "words", true, nil), turnRec("s", "t", "words", true, yes)}, guardTurnStats{Checked: 1}},
		{"a record from before the field", []guardRecord{turnRec("s", "t", "words", true, nil)}, guardTurnStats{Unknown: 1}},
		{"several records, none tells", []guardRecord{turnRec("s", "t", "words", true, nil), turnRec("s", "t", "words", true, nil, asRecheck), turnRec("s", "t", "words", true, nil, asTool)}, guardTurnStats{Unknown: 1}},
		{"an unverified record, whatever it says", []guardRecord{turnRec("s", "t", "body", false, yes, asUnverified)}, guardTurnStats{Unknown: 1}},
		{"an unverified record is left out of the reading", []guardRecord{turnRec("s", "t", "body", false, yes, asUnverified), turnRec("s", "t", "body", true, no)}, guardTurnStats{Empty: 1}},
		{"a stop that had something to look at", []guardRecord{turnRec("s", "t", "pair", false, yes)}, guardTurnStats{Checked: 1, Stopped: 1}},
		{"a stop, then the fix", []guardRecord{turnRec("s", "t", "pair", false, yes), turnRec("s", "t", "pair", true, no, asRecheck)}, guardTurnStats{Checked: 1, Stopped: 1}},
		{"a stop from before the field is still a stop", []guardRecord{turnRec("s", "t", "pair", false, nil)}, guardTurnStats{Unknown: 1, Stopped: 1}},
		{"a failing recheck alone is not a stop", []guardRecord{turnRec("s", "t", "pair", false, yes, asRecheck)}, guardTurnStats{Checked: 1}},
		{"an unverified record is not a stop", []guardRecord{turnRec("s", "t", "body", false, nil, asUnverified)}, guardTurnStats{Unknown: 1}},
		{"a refusal before a publication is a stop", []guardRecord{turnRec("s", "t", "body", false, yes, asTool)}, guardTurnStats{Checked: 1, Stopped: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			id := c.recs[0].Guard
			if got := countGuardTurns(turnGuards(), c.recs)[id]; got != c.want {
				t.Fatalf("turns = %+v, want %+v", got, c.want)
			}
		})
	}
}

// The records of one turn are one turn: a Stop, the recheck after it, the check before a publication and a refused command all carry
// the same session and turn.
func TestCountGuardTurnsCountsATurnOnceHoweverManyRecordsItHas(t *testing.T) {
	no := boolRef(false)
	recs := []guardRecord{
		turnRec("s", "t1", "words", true, no),
		turnRec("s", "t1", "words", true, no, asRecheck),
		turnRec("s", "t1", "words", true, no, asTool),
		turnRec("s", "t2", "words", true, no),
		turnRec("s", "t2", "words", true, no),
	}
	if got := countGuardTurns(turnGuards(), recs)["words"]; got != (guardTurnStats{Empty: 2}) {
		t.Fatalf("five records of two turns are two turns: %+v", got)
	}
}

// A turn is a session and a turn id together: the same turn id in another session is another turn, and a session and a turn id that
// join to the same text are not the same turn.
func TestCountGuardTurnsKeepsSessionsAndTurnsApart(t *testing.T) {
	no := boolRef(false)
	recs := []guardRecord{
		turnRec("s1", "t", "words", true, no),
		turnRec("s2", "t", "words", true, no),
		turnRec("a/b", "c", "words", true, no),
		turnRec("a", "b/c", "words", true, no),
	}
	if got := countGuardTurns(turnGuards(), recs)["words"]; got != (guardTurnStats{Empty: 4}) {
		t.Fatalf("four different (session, turn) pairs are four turns: %+v", got)
	}
}

// Only the checks that tell are counted: the built-in ritual checks (counted in their own way), forbidden-commands (it tells nothing about
// a turn), and records of a check that is no longer there. A check that has no record has no entry.
func TestCountGuardTurnsLeavesOutWhatDoesNotTell(t *testing.T) {
	yes := boolRef(true)
	recs := []guardRecord{
		turnRec("s", "t", ritualPlan, true, yes),
		turnRec("s", "t", ritualReflect, false, yes),
		turnRec("s", "t", "cmds", false, yes, asTool),
		turnRec("s", "t", "cmds", true, yes),
		turnRec("s", "t", "removed-check", true, yes),
		turnRec("s", "t", "words", true, yes),
	}
	got := countGuardTurns(turnGuards(), recs)
	if len(got) != 1 || got["words"] != (guardTurnStats{Checked: 1}) {
		t.Fatalf("only the check that tells is counted: %+v", got)
	}
}

// Records written before the field existed are read from the file as they are: no turn of them is empty.
func TestCountGuardTurnsDoesNotReadOldRecordsAsEmpty(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".shikii")
	if err := os.MkdirAll(filepath.Dir(guardRecordsPath(root)), 0o700); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"at":"2026-11-09T01:00:00Z","session_id":"s","turn_id":"old1","guard":"words","pass":true}`,
		`{"at":"2026-11-09T01:00:01Z","session_id":"s","turn_id":"old1","guard":"words","pass":true,"recheck":true}`,
		`{"at":"2026-11-09T02:00:00Z","session_id":"s","turn_id":"old2","guard":"words","pass":false,"reason":"added lines contain a word not to use"}`,
		`{"at":"2026-12-01T02:00:00Z","session_id":"s","turn_id":"new1","guard":"words","pass":true,"checked":false}`,
	}
	if err := os.WriteFile(guardRecordsPath(root), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := countGuardTurns(turnGuards(), readGuardRecords(root))["words"]; got != (guardTurnStats{Unknown: 2, Empty: 1, Stopped: 1}) {
		t.Fatalf("two old turns are unknown (one stopped), the one with checked false is empty: %+v", got)
	}
}

// turnsFixture is a store with the three checks that tell, one forbidden-commands check, and the records of five turns of "words":
// 1 checked (it stopped), 2 empty, 3 unknown. "pair" has one empty turn; "body" and "cmds" have no record that counts.
func turnsFixture(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), ".shikii")
	red := &guardRed{At: time.Date(2026, 11, 16, 3, 4, 5, 0, time.UTC), Negative: "a turn that added a line containing X"}
	for _, g := range turnGuards() {
		if isBuiltinGuard(g.ID) {
			continue
		}
		if g.ID == "words" {
			g.Red = red
		}
		if err := saveGuard(root, g); err != nil {
			t.Fatal(err)
		}
	}
	yes, no := boolRef(true), boolRef(false)
	recs := []guardRecord{
		turnRec("s", "t1", "words", false, yes, func(r *guardRecord) { r.Reason = "added lines contain a word not to use: README.md: \"X\"" }),
		turnRec("s", "t1", "words", true, no, asRecheck),
		turnRec("s", "t2", "words", true, no),
		turnRec("s", "t3", "words", true, no),
		turnRec("s", "t4", "words", true, nil),
		turnRec("s", "t5", "words", true, nil),
		turnRec("s", "t6", "words", true, nil),
		turnRec("s", "t2", "pair", true, no),
		turnRec("s", "t1", "cmds", false, yes, asTool),
		turnRec("s", "t1", ritualPlan, true, yes),
	}
	if err := appendGuardRecords(root, recs); err != nil {
		t.Fatal(err)
	}
	return root
}

// guard list adds the counts to the line of each check that tells, after the last result, and to no other line.
func TestGuardListAppendsTheTurnCountsToTheChecksThatTell(t *testing.T) {
	root := turnsFixture(t)
	const counts = "  [turns: checked 1, nothing to check 2, not known 3; stopped 1]"
	words := guardListLine(t, root, "words")
	if !strings.HasSuffix(words, counts) || !strings.Contains(words, "(last: passed ") || strings.Index(words, "(last: ") > strings.Index(words, "[turns:") {
		t.Fatalf("the counts end the line, after the last result that is kept as it was: %q", words)
	}
	if line := guardListLine(t, root, "pair"); !strings.HasSuffix(line, "  [turns: checked 0, nothing to check 1, not known 0; stopped 0]") {
		t.Fatalf("a check with one empty turn: %q", line)
	}
	for _, id := range []string{"body", "cmds", ritualPlan} {
		if line := guardListLine(t, root, id); strings.Contains(line, "[turns:") {
			t.Fatalf("%s has nothing to add (no record of its own that counts): %q", id, line)
		}
	}
}

// The status JSON carries the counts in the item of each check that tells and has records, with the day the check was enabled after its
// negative example stopped when there is one. Nothing else in the item changes, and no other item gets either key.
func TestGuardSummaryJSONCarriesTheTurnCountsAndSince(t *testing.T) {
	root := turnsFixture(t)
	b, err := json.Marshal(guardSummaryJSON(root))
	if err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Stopped, Fixed int
		Items          []map[string]any
	}
	if err := json.Unmarshal(b, &summary); err != nil {
		t.Fatal(err)
	}
	items := map[string]map[string]any{}
	for _, it := range summary.Items {
		items[it["id"].(string)] = it
	}
	words := items["words"]
	turns, _ := words["turns"].(map[string]any)
	if len(turns) != 4 || turns["checked"] != 1.0 || turns["empty"] != 2.0 || turns["unknown"] != 3.0 || turns["stopped"] != 1.0 {
		t.Fatalf("words has its turns: %s", b)
	}
	if since, _ := words["since"].(string); since != "2026-11-16T03:04:05Z" {
		t.Fatalf("since is the day the negative example was seen to stop (red.at): %v", words["since"])
	}
	for _, key := range []string{"id", "kind", "title", "enabled", "reason", "builtin", "last"} {
		if _, ok := words[key]; !ok {
			t.Fatalf("the keys that were there stay: no %q in %s", key, b)
		}
	}
	if last, _ := words["last"].(map[string]any); last["pass"] != true || last["recheck"] != false {
		t.Fatalf("last is as it was: %v", words["last"])
	}
	pair := items["pair"]
	if turns, _ = pair["turns"].(map[string]any); turns["empty"] != 1.0 || turns["checked"] != 0.0 {
		t.Fatalf("pair has its turns, all four keys: %v", pair["turns"])
	}
	if _, ok := pair["since"]; ok {
		t.Fatalf("a check that was never enabled through enable has no since: %v", pair)
	}
	for _, id := range []string{"body", "cmds", ritualPlan} {
		for _, key := range []string{"turns", "since"} {
			if _, ok := items[id][key]; ok {
				t.Fatalf("%s has no %s: %v", id, key, items[id])
			}
		}
	}
	if summary.Stopped != 1 {
		t.Fatalf("the totals are as they were: %s", b)
	}
}
