package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// A labeled file is checked for the same key twice before encoding/json reads it, so the check meets JSON that is not valid. It must
// end (and the reader then names the syntax error), not turn forever: json.Decoder.More reports true after a failed Token, so a
// loop that only asks More never ended on a missing comma, a stray word, or nesting deeper than encoding/json allows. 0.46.5 had this
// only for calibrate and check; 0.46.6 read the file of correct answers of tune, bias and wiki verify the same way.
func TestDuplicateKeyCheckEndsOnJSONThatIsNotValid(t *testing.T) {
	for _, body := range []string{
		`[{"inputs":{"message":"fix the typo"} "truth":"question"}]`,
		`[1 x]`,
		`{"a":[1,2 3]}`,
		`{"a":1 "b":2}`,
		strings.Repeat("[", 10001) + strings.Repeat("]", 10001),
		strings.Repeat(`{"a":`, 10001) + `1` + strings.Repeat("}", 10001),
	} {
		done := make(chan struct{})
		go func() {
			var rows []labeled
			duplicateKeyError([]byte(body), &rows)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("the check did not end on %.60q", body)
		}
	}
}

// The reader of the file of correct answers names the syntax error for tune, bias, wiki verify (truthBank) and for calibrate and
// check (decodeLabeledRows) instead of waiting forever.
func TestLabeledFileWithASyntaxErrorIsNamedNotWaitedOn(t *testing.T) {
	dir := t.TempDir()
	sp, err := spec.Load(writeSpec(t, dir, "false"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rows.json")
	body := `[{"inputs":{"message":"fix the typo"} "truth":"question"}]`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, read := range map[string]func() error{
		"truthBank (tune, bias, wiki verify)": func() error {
			_, _, err := truthBank(sp, store.Store{Dir: filepath.Join(dir, "store")}, path)
			return err
		},
		"decodeLabeledRows (calibrate, check)": func() error {
			_, err := decodeLabeledRows([]byte(body), path)
			return err
		},
	} {
		done := make(chan error, 1)
		go func() { done <- read() }()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(err.Error(), "invalid character") {
				t.Errorf("%s: want the syntax error, got %v", name, err)
			}
		case <-time.After(3 * time.Second):
			t.Errorf("%s did not end on a labeled file with a missing comma", name)
		}
	}
}

// Past the first failure the check reads nothing more: closing every level that is still open (each Token failing again) cost 0.5 to
// 1 s of CPU for a body nested past the limit of encoding/json, against 1 to 5 ms without it. The best of three runs, in CPU time
// (the clock of a loaded machine is not the cost), must stay well below that. A check that never ends leaves its goroutine running
// when this fails (Go cannot stop it): the tests that run after it in the same process may then fail on its CPU or its allocation
// (TestReflectReadBoundsDuplicateHistoryAllocation did), so read the first failure of the run, not the ones after it.
func TestDuplicateKeyCheckStopsReadingAfterTheFirstFailure(t *testing.T) {
	for name, body := range map[string]string{
		"arrays":  strings.Repeat("[", 10001) + strings.Repeat("]", 10001),
		"objects": strings.Repeat(`{"a":`, 10001) + `1` + strings.Repeat("}", 10001),
		"mixed":   strings.Repeat(`[{"a":`, 5001) + `1` + strings.Repeat("}]", 5001),
		// a closing bracket of the other kind, or a stray word, deep down: the Token that fails is the closing one or the key, at every level
		"arrays closed by }":    strings.Repeat("[", 9999) + "1" + strings.Repeat("}", 9999),
		"objects closed by ]":   strings.Repeat(`{"a":`, 9999) + "1" + strings.Repeat("]", 9999),
		"a stray key deep down": strings.Repeat(`{"a":`, 9999) + `1 "b":2` + strings.Repeat("}", 9999),
	} {
		best := time.Duration(1 << 62)
		for range 3 {
			done := make(chan time.Duration, 1)
			go func() { // a check that never ends fails this test; it must not hold the whole group of tests up to the limit of go test
				start := cpuTimeNow()
				var rows []labeled
				duplicateKeyError([]byte(body), &rows)
				done <- cpuTimeNow() - start
			}()
			select {
			case d := <-done:
				best = min(best, d)
			case <-time.After(20 * time.Second):
				t.Fatalf("%s: the check did not end", name)
			}
		}
		if best > 250*time.Millisecond {
			t.Errorf("%s: the check of a body nested past the limit took %v of CPU at best (want a few milliseconds)", name, best)
		}
	}
}

// A key found twice in a part of a larger message is placed from the whole message: in params, in params.arguments, in params[0] for a
// part that is itself an array. Only the text of the refusal tells a person where to look, and the check inside params is the one that
// names the part.
func TestDuplicateKeyErrorWithinWritesThePlaceFromTheWholeMessage(t *testing.T) {
	for _, c := range []struct{ body, within, want string }{
		{`{"a":1,"a":2}`, "params", `the JSON has the key "a" twice in params:`},
		{`{"a":{"b":1,"b":2}}`, "params", `the JSON has the key "b" twice in params.a:`},
		{`[{"c":1,"c":2}]`, "params", `the JSON has the key "c" twice in params[0]:`},
		{`{"a":1,"a":2}`, "", `the JSON has the key "a" twice at the top level:`},
		{`{"a":{"b":1,"b":2}}`, "", `the JSON has the key "b" twice in a:`},
	} {
		var target any
		err := duplicateKeyErrorWithin([]byte(c.body), &target, c.within)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s within %q: want %q, got %v", c.body, c.within, c.want, err)
		}
	}
}
