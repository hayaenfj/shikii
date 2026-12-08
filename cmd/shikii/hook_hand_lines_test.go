package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// The lines hook install prints for a settings file it left as written are meant to be put under "hooks" by hand. They were one event
// per line with no comma between the lines, so what the person copied was not JSON.
func TestHandHookLinesAreJSONOnceTheyAreUnderHooks(t *testing.T) {
	for _, who := range []string{"Claude Code", "Codex"} {
		evs := hookEventsFor(who)
		out := handHookLines(evs)
		var hooks map[string][]map[string]any
		if err := json.Unmarshal([]byte("{"+out+"}"), &hooks); err != nil {
			t.Fatalf("%s: the lines put between { and } are not JSON: %v\n%s", who, err, out)
		}
		if len(hooks) != len(evs) {
			t.Errorf("%s: %d events are shown, want %d\n%s", who, len(hooks), len(evs), out)
		}
		for _, ev := range evs {
			if len(hooks[ev.event]) != 1 {
				t.Errorf("%s: the event %s has %d groups, want 1", who, ev.event, len(hooks[ev.event]))
			}
		}
		if strings.Count(strings.TrimRight(out, "\n"), "\n")+1 != len(evs) {
			t.Errorf("%s: the output is one event per line:\n%s", who, out)
		}
	}
}
