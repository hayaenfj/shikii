package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"sort"
	"strings"

	"github.com/hayaenfj/shikii/internal/store"
)

func fmtCounts(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, m[k]))
	}
	return strings.Join(parts, " ")
}

func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// parseSpecPath accepts both "<spec.yaml> flags..." and "flags... <spec.yaml>".
func parseSpecPath(fs *flag.FlagSet, args []string) (string, error) {
	pos, err := parseMixed(fs, args)
	if err != nil {
		return "", err
	}
	if len(pos) != 1 {
		return "", fmt.Errorf("spec path is required")
	}
	return pos[0], nil
}

// parseMixed lets flags come before or after positional arguments (`shikii status spec.yaml --store DIR` and
// `shikii status --store DIR spec.yaml` are the same). Go's flag stops at the first positional argument, so keep reading the rest.
func parseMixed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if endedByTerminator(fs, args[:len(args)-len(rest)]) {
			pos = append(pos, rest...) // after "--" everything is positional, a word that looks like a flag included
			rest = nil
		}
		if len(rest) == 0 {
			if err := resolveStoreFlag(fs); err != nil {
				return nil, err
			}
			return pos, nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// noArguments refuses a word left over after the flags, for the commands that take flags only. They read their arguments with fs.Parse,
// which stops at the first word that is not a flag: the word was ignored, and the flags after it were never read.
func noArguments(fs *flag.FlagSet, command string) error {
	if fs.NArg() > 0 {
		return fmt.Errorf("%s takes no arguments, only flags (got %q; a flag after it would not be read either)", command, fs.Arg(0))
	}
	return nil
}

// endedByTerminator reports whether the flags ended at a "--" (consumed is what Parse read: the last word is "--") and not because "--" was
// the value of the flag before it (`--spec-id -- x` gives spec-id the value "--"). A "--" that follows a value-taking flag which itself was
// the value of another one cannot be told from its spelling; that is not a case worth the guess.
func endedByTerminator(fs *flag.FlagSet, consumed []string) bool {
	n := len(consumed)
	if n == 0 || consumed[n-1] != "--" {
		return false
	}
	if n >= 2 {
		prev := consumed[n-2]
		if prev != "--" && strings.HasPrefix(prev, "-") && !strings.Contains(prev, "=") {
			if f := fs.Lookup(strings.TrimLeft(prev, "-")); f != nil {
				if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
					return false
				}
			}
		}
	}
	return true
}

func fmtDist(m map[string]float64) string {
	b, _ := json.Marshal(m)
	return string(b)
}

// outcomeCheckLine is the status line on how often an outcome's truths agreed with a person who checked them, by the outcome's
// answer (0.11): each answer is measured, used or not, on its own.
func outcomeCheckLine(r store.OutcomeReport, act float64) string {
	truths := make([]string, 0, len(r.Sides))
	for truth := range r.Sides {
		truths = append(truths, truth)
	}
	sort.Strings(truths)
	parts := make([]string, 0, len(truths))
	for _, truth := range truths {
		c := r.Sides[truth]
		state := fmt.Sprintf("still measuring (%s shown)", map[bool]string{true: "all", false: fmt.Sprintf("1 in %d", store.OutcomeCheckEvery)}[c.Truths <= store.OutcomeCheckAll])
		switch {
		case c.Checked == 0:
			state = "none checked yet; " + state
		case c.OutcomeCheck.Untrusted(act):
			state = fmt.Sprintf("below act %.2f, not used to draw lines", act)
		case c.OutcomeCheck.Settled(act):
			state = fmt.Sprintf("at or above act %.2f, used; no more checks", act)
		}
		parts = append(parts, fmt.Sprintf("%q of %d: checked %d, agreed %d (95%% %.2f-%.2f), %s", truth, c.Truths, c.Checked, c.Agree, c.Low, c.High, state))
	}
	return "  outcome truths checked by a person, by the outcome's answer: " + strings.Join(parts, "; ")
}
