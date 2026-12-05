package main

import (
	"encoding/json"
	"strings"
	"time"
)

// A guard the person enabled stops a command right before it runs (PreToolUse Bash, 0.11): a command matching a forbidden-commands
// pattern is refused with the reason, so the agent runs a corrected command in the same breath instead of hearing about it at the end
// of the turn. File edits are not judged before they happen. File/body guards run at Stop and before observed publication calls. A pre-tool check of the
// lines a file edit adds was built and removed in 0.11: three audits in a row found a way to miss a line or to refuse an excepted file
// (the order of a MultiEdit's edits, paths through links or in another spelling, folders that do not exist yet, CRLF), and the rule for
// a property broken again is to simplify or remove, not to patch (wiki 325c0267cfe4ce6d).

// guardToolCall applies the enabled forbidden-commands guards to the command about to run. A hit refuses the call (Deny) with the
// reason and records the stop for the turn (marked Tool); the Stop check closes it as fixed when the guard passes there (commands are
// not observed at Stop, so a refused command, which never ran, counts as fixed).
func guardToolCall(root string, in *hookInput, snapshot *hookSession) (hookOut, error) {
	if in.ToolName != "Bash" {
		return hookOut{}, nil
	}
	var raw map[string]json.RawMessage
	var command string
	if json.Unmarshal(in.ToolInput, &raw) != nil || json.Unmarshal(raw["command"], &command) != nil || strings.TrimSpace(command) == "" {
		return hookOut{}, nil
	}
	guards, err := enabledGuards(root)
	if err != nil || len(guards) == 0 {
		return hookOut{}, err
	}
	input := guardInput{Commands: []string{command}, CommandsKnown: true}
	loc := hookLoc{Lang: hookLang()}
	now := time.Now().UTC()
	var recs []guardRecord
	var failed []guardResult
	for _, g := range guards {
		if g.Kind != guardKindForbiddenCommands {
			continue
		}
		r := evalGuard(g, input)
		if r.Pass {
			continue
		}
		failed = append(failed, r)
		recs = append(recs, guardRecord{At: now, Session: in.SessionID, Turn: guardBaselineOf(root, in.SessionID, snapshot).Turn, Guard: r.ID, Pass: false, Reason: bi(r.Reason, r.ReasonJA, loc), Tool: true})
	}
	if len(failed) == 0 {
		return guardPublication(root, in, snapshot, command, guards)
	}
	if err := appendGuardRecords(root, recs); err != nil {
		return hookOut{}, err
	}
	var b strings.Builder
	b.WriteString("shikii: a check the person set stops this command. Run a corrected command instead.\n")
	ids := make([]string, 0, len(failed))
	for _, f := range failed {
		b.WriteString("- " + f.ID + ": " + f.Reason + "\n")
		ids = append(ids, f.ID)
	}
	b.WriteString("Removing a check itself is the person's decision: shikii guard disable <id>")
	return hookOut{Deny: true, Reason: b.String(), System: bi(
		"shikii: the check that stops ("+strings.Join(ids, ", ")+") refused a command before it ran, so the agent was told to run a corrected one",
		"shikii: \u6b62\u3081\u308b\u691c\u67fb("+strings.Join(ids, ", ")+")\u304c\u3001\u5b9f\u884c\u3059\u308b\u524d\u306e\u30b3\u30de\u30f3\u30c9\u3092\u6b62\u3081\u307e\u3057\u305f\u3002\u76f4\u3057\u305f\u30b3\u30de\u30f3\u30c9\u3092\u5b9f\u884c\u3059\u308b\u3088\u3046\u3001\u30a8\u30fc\u30b8\u30a7\u30f3\u30c8\u306b\u4f1d\u3048\u307e\u3057\u305f\u3002", loc)}, nil
}

// turnStoppedGuards returns the guards that already stopped this turn: stop are the ones that stopped an earlier Stop (a failure
// that is not a recheck), tool the ones that stopped a command or a publication before it ran (records marked Tool).
func turnStoppedGuards(root, session, turn string) (stop, tool map[string]bool) {
	stop, tool = map[string]bool{}, map[string]bool{}
	for _, r := range readGuardRecords(root) {
		if r.Session != session || r.Turn != turn {
			continue
		}
		switch {
		case r.Tool:
			tool[r.Guard] = true
		case !r.Pass && !r.Recheck && !r.Unverified: // a check that could not be verified stopped nothing
			stop[r.Guard] = true
		}
	}
	return stop, tool
}
