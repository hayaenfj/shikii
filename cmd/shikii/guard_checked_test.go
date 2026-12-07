package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func boolRef(b bool) *bool { return &b }

func checkedText(c *bool) string {
	if c == nil {
		return "nil"
	}
	return fmt.Sprint(*c)
}

// checkedCase is one observation of a turn and what a check of one kind must say about it: whether it passes, whether it was Unverified,
// and Checked (nil: it could not observe, false: it observed and had nothing to look at, true: it had something to look at).
type checkedCase struct {
	name       string
	g          guard
	in         guardInput
	pass       bool
	unverified bool
	checked    *bool
}

func checkedCases() []checkedCase {
	pair := guard{ID: "pair", Kind: guardKindPairedFiles, Title: "t", Pairs: [][]string{{"CHANGELOG.md", "CHANGELOG_ja.md"}}}
	words := guard{ID: "words", Kind: guardKindForbiddenWords, Title: "t", Words: []string{"FORBIDDENWORD"}, Except: []string{"docs/operations.md"}}
	body := guard{ID: "body", Kind: guardKindCommitBody, Title: "t", Required: []string{"Problem"}}
	cmds := guard{ID: "cmds", Kind: guardKindForbiddenCommands, Title: "t", Patterns: []string{`git push`}, Example: "git push origin main"}
	hit := map[string][]string{"README.md": {"a line with FORBIDDENWORD in it"}}
	clean := map[string][]string{"README.md": {"a clean line"}}
	return []checkedCase{
		// paired-files
		{"paired-files, changed files not known", pair, guardInput{}, true, false, nil},
		{"paired-files, not known even though a file is listed", pair, guardInput{Changed: []string{"CHANGELOG.md"}}, true, false, nil},
		{"paired-files, nothing changed", pair, guardInput{Known: true}, true, false, boolRef(false)},
		{"paired-files, only other files changed", pair, guardInput{Known: true, Changed: []string{"main.go"}}, true, false, boolRef(false)},
		{"paired-files, both files changed", pair, guardInput{Known: true, Changed: []string{"CHANGELOG.md", "CHANGELOG_ja.md"}}, true, false, boolRef(true)},
		{"paired-files, stops on the first file alone", pair, guardInput{Known: true, Changed: []string{"CHANGELOG.md"}}, false, false, boolRef(true)},
		{"paired-files, stops on the second file alone", pair, guardInput{Known: true, Changed: []string{"CHANGELOG_ja.md"}}, false, false, boolRef(true)},
		// forbidden-words
		{"forbidden-words, changed files not known", words, guardInput{}, true, false, nil},
		{"forbidden-words, a changed file could not be read", words, guardInput{Known: true, Changed: []string{"logo.png"}, Unread: []string{"logo.png"}}, true, false, nil},
		{"forbidden-words, the file that could not be read is excepted", words, guardInput{Known: true, Changed: []string{"docs/operations.md"}, Unread: []string{"docs/operations.md"}}, true, false, boolRef(false)},
		{"forbidden-words, no file changed", words, guardInput{Known: true}, true, false, boolRef(false)},
		{"forbidden-words, files changed without an added line", words, guardInput{Known: true, Changed: []string{"README.md"}, Added: map[string][]string{}}, true, false, boolRef(false)},
		{"forbidden-words, added lines only in an excepted file", words, guardInput{Known: true, Changed: []string{"docs/operations.md"}, Added: map[string][]string{"docs/operations.md": {"FORBIDDENWORD is fine here"}}}, true, false, boolRef(false)},
		{"forbidden-words, a clean added line", words, guardInput{Known: true, Changed: []string{"README.md"}, Added: clean}, true, false, boolRef(true)},
		{"forbidden-words, a clean added line and another file unread", words, guardInput{Known: true, Changed: []string{"README.md", "logo.png"}, Added: clean, Unread: []string{"logo.png"}}, true, false, boolRef(true)},
		{"forbidden-words, stops on an added line", words, guardInput{Known: true, Changed: []string{"README.md"}, Added: hit}, false, false, boolRef(true)},
		{"forbidden-words, stops even when the file list is not marked known", words, guardInput{Added: hit}, false, false, boolRef(true)},
		// commit-body
		{"commit-body, commits not read", body, guardInput{}, true, false, nil},
		{"commit-body, the request's HEAD is no longer an ancestor", body, guardInput{CommitsUnreadable: true}, true, true, nil},
		{"commit-body, no commit in the turn", body, guardInput{CommitsKnown: true}, true, false, boolRef(false)},
		{"commit-body, a commit with the body", body, guardInput{CommitsKnown: true, Commits: []string{"subject\n\nProblem: x"}}, true, false, boolRef(true)},
		{"commit-body, stops on a commit without the body", body, guardInput{CommitsKnown: true, Commits: []string{"subject only"}}, false, false, boolRef(true)},
		// forbidden-commands does not tell, also when it stops
		{"forbidden-commands, at a Stop (commands are not observed)", cmds, guardInput{}, true, false, nil},
		{"forbidden-commands, a clean command", cmds, guardInput{Commands: []string{"true"}, CommandsKnown: true}, true, false, nil},
		{"forbidden-commands, a refused command", cmds, guardInput{Commands: []string{"git push origin main"}, CommandsKnown: true}, false, false, nil},
	}
}

// Checked is three-state: nil when the check could not observe the turn, false when it observed and had nothing to look at, true when it
// had something to look at. The kinds differ in what they look at, so each is a row of the table in each of the four situations.
func TestEvalGuardCheckedSaysWhetherTheCheckHadSomethingToLookAt(t *testing.T) {
	for _, c := range checkedCases() {
		t.Run(c.name, func(t *testing.T) {
			r := evalGuard(c.g, c.in)
			if r.Pass != c.pass || r.Unverified != c.unverified {
				t.Fatalf("premise: pass %v unverified %v, want pass %v unverified %v (%+v)", r.Pass, r.Unverified, c.pass, c.unverified, r)
			}
			if (r.Checked == nil) != (c.checked == nil) || r.Checked != nil && *r.Checked != *c.checked {
				t.Fatalf("Checked = %s, want %s", checkedText(r.Checked), checkedText(c.checked))
			}
			if rec := r.record("s", "t", ""); checkedText(rec.Checked) != checkedText(c.checked) {
				t.Fatalf("the record carries Checked as the result has it: %s, want %s", checkedText(rec.Checked), checkedText(c.checked))
			}
		})
	}
}

// A check that stops a turn had something to look at: a reason to stop exists only where there was something to see. This holds for every
// kind that tells (forbidden-commands does not tell, so its stop keeps no Checked).
func TestAStoppedResultAlwaysHadSomethingToLookAt(t *testing.T) {
	stopped := 0
	for _, c := range checkedCases() {
		if c.g.Kind == guardKindForbiddenCommands {
			continue
		}
		r := evalGuard(c.g, c.in)
		if r.Pass || r.Unverified {
			continue
		}
		stopped++
		if r.Checked == nil || !*r.Checked {
			t.Errorf("%s: a result that stops has Checked %s, want true", c.name, checkedText(r.Checked))
		}
	}
	if stopped < 5 {
		t.Fatalf("premise: the table has stopping results for the three kinds, got %d", stopped)
	}
}

// The files a check could not see are named by the observation, not guessed from an empty Added: a binary file, a file too large, a file
// past the cap on the number of files and every file when the repository cannot be opened are unread, and a file that was deleted (it was
// observed, and adds no line) is not.
func TestGuardTurnInputNamesTheChangedFilesItCouldNotRead(t *testing.T) {
	patientGit(t)
	repo := gitRepo(t)
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ok.txt", []byte("one\n"))
	write("gone.txt", []byte("to be deleted\n"))
	gitCommitAll(t, repo, "init")
	_, before, listed, _, _ := treeStateWithScope(repo)
	if !listed {
		t.Fatal("premise: the listing at the request is taken")
	}
	write("ok.txt", []byte("one\ntwo\n"))
	write("bin.dat", []byte("a\x00b\n"))
	write("big.txt", []byte(strings.Repeat("a line\n", guardFileBytesMax/7+10)))
	if err := os.Remove(filepath.Join(repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	_, after, _, _, _ := treeStateWithScope(repo)
	changed := changedFiles(before, after)
	sort.Strings(changed)
	if got := strings.Join(changed, ","); got != "big.txt,bin.dat,gone.txt,ok.txt" {
		t.Fatalf("premise: the turn changed these files, got %s", got)
	}
	in := guardTurnInput(repo, listingHeader("r")+before, changed, true, "", time.Time{})
	unread := append([]string(nil), in.Unread...)
	sort.Strings(unread)
	if got := strings.Join(unread, ","); got != "big.txt,bin.dat" {
		t.Fatalf("the file too large and the binary file are unread, the deleted file is not: got %q", got)
	}
	if got := strings.Join(in.Added["ok.txt"], "|"); got != "two" {
		t.Fatalf("premise: the readable file's added line is read, got %q", got)
	}

	// past the cap on the number of files read
	many := make([]string, guardFilesMax+3)
	for i := range many {
		many[i] = fmt.Sprintf("many/f%03d.txt", i)
		if err := os.MkdirAll(filepath.Join(repo, "many"), 0o755); err != nil {
			t.Fatal(err)
		}
		write(many[i], []byte("line\n"))
	}
	in = guardTurnInput(repo, listingHeader("r")+before, many, true, "", time.Time{})
	if len(in.Added) != guardFilesMax || strings.Join(in.Unread, ",") != strings.Join(many[guardFilesMax:], ",") {
		t.Fatalf("the files past the cap are unread: read %d, unread %v", len(in.Added), in.Unread)
	}

	// the repository could not be opened: nothing was observed for any of the files
	for name, dir := range map[string]string{"no working directory": "", "outside git": t.TempDir()} {
		in = guardTurnInput(dir, "", []string{"a.txt", "b.txt"}, true, "", time.Time{})
		if strings.Join(in.Unread, ",") != "a.txt,b.txt" {
			t.Fatalf("%s: every changed file is unread, got %v", name, in.Unread)
		}
	}
	if in = guardTurnInput("", "", nil, true, "", time.Time{}); len(in.Unread) != 0 {
		t.Fatalf("no changed file, nothing unread: %v", in.Unread)
	}
}

// What was written is what is read back: a record whose Checked is false is written (the field is not dropped as a zero value) and read
// back as false, not as absent. A record without it is written without the field and reads as absent, and so does a line from before
// the field existed.
func TestGuardRecordKeepsCheckedAsThreeStates(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".shikii")
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	recs := []guardRecord{
		{At: at, Session: "s", Turn: "f", Guard: "g", Pass: true, Checked: boolRef(false)},
		{At: at, Session: "s", Turn: "t", Guard: "g", Pass: true, Checked: boolRef(true)},
		{At: at, Session: "s", Turn: "n", Guard: "g", Pass: true},
	}
	if err := appendGuardRecords(root, recs); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(guardRecordsPath(root))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], `"checked":false`) || !strings.Contains(lines[1], `"checked":true`) || strings.Contains(lines[2], "checked") {
		t.Fatalf("false is written, true is written, absent is not written:\n%s", raw)
	}
	got := readGuardRecords(root)
	if len(got) != 3 || checkedText(got[0].Checked) != "false" || checkedText(got[1].Checked) != "true" || got[2].Checked != nil {
		t.Fatalf("read back as written: %s %s %s", checkedText(got[0].Checked), checkedText(got[1].Checked), checkedText(got[2].Checked))
	}

	old := `{"at":"2026-11-09T01:00:00Z","session_id":"s","turn_id":"o","guard":"g","pass":true}` + "\n"
	if err := os.WriteFile(guardRecordsPath(root), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if got = readGuardRecords(root); len(got) != 1 || got[0].Checked != nil {
		t.Fatalf("a line from before the field reads as absent, not false: %+v", got)
	}
}

// The result's Checked reaches the record the Stop keeps, end to end: a turn that adds no line leaves false, a turn that adds a clean line
// leaves true, a turn that is stopped leaves true; the same for the pair of files and the commit body.
func TestStopRecordsWhetherEachCheckHadSomethingToLookAt(t *testing.T) {
	model := fakeAgentModel(t, func(string) float64 { return .1 })
	hookEnv(t, model)
	repo := gitRepo(t)
	t.Chdir(repo)
	capture(t, func() error { return cmdInit(nil) })
	root := filepath.Join(repo, ".shikii")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "# project\n")
	write("CHANGELOG.md", "# log\n")
	write("CHANGELOG_ja.md", "# log\n")
	gitCommitAll(t, repo, "init")
	writeGuard(t, root, guard{ID: "no-word", Kind: guardKindForbiddenWords, Title: "do not use the word", Words: []string{"FORBIDDENWORD"}})
	writeGuard(t, root, guard{ID: "changelog-pair", Kind: guardKindPairedFiles, Title: "keep the changelogs in step", Pairs: [][]string{{"CHANGELOG.md", "CHANGELOG_ja.md"}}})
	writeGuard(t, root, guard{ID: "commit-body", Kind: guardKindCommitBody, Title: "the body names the problem", Required: []string{"Problem"}})
	checkedIn := func(session, id string) string {
		t.Helper()
		var got []string
		for _, r := range guardRecordsFor(root, id) {
			if r.Session == session {
				got = append(got, checkedText(r.Checked))
			}
		}
		return strings.Join(got, ",")
	}
	expect := func(session string, want map[string]string) {
		t.Helper()
		for id, w := range want {
			if got := checkedIn(session, id); got != w {
				t.Errorf("session %s, %s: Checked in the records = [%s], want [%s]", session, id, got, w)
			}
		}
	}

	// a turn that changes nothing: every check observed the turn and had nothing to look at
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "k1", "cwd": repo, "prompt": "explain what the README says"})
	runHook(t, "stop", map[string]any{"session_id": "k1", "cwd": repo, "last_assistant_message": "it says nothing yet"})
	expect("k1", map[string]string{"no-word": "false", "changelog-pair": "false", "commit-body": "false"})

	// a turn that adds a clean line, changes both changelogs and commits with a body: every check had something to look at, and passed
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "k2", "cwd": repo, "prompt": "add a clean line to the README and the changelogs, then commit"})
	write("README.md", "# project\n\na clean line\n")
	write("CHANGELOG.md", "# log\n\n- one\n")
	write("CHANGELOG_ja.md", "# log\n\n- one\n")
	gitCommitAll(t, repo, "docs: add a line\n\nProblem: nothing was written down")
	runHook(t, "stop", map[string]any{"session_id": "k2", "cwd": repo, "last_assistant_message": "added and committed"})
	expect("k2", map[string]string{"no-word": "true", "changelog-pair": "true", "commit-body": "true"})
	for _, id := range []string{"no-word", "changelog-pair", "commit-body"} {
		for _, r := range guardRecordsFor(root, id) {
			if r.Session == "k2" && !r.Pass {
				t.Errorf("premise: %s passes in the turn that changed things properly: %+v", id, r)
			}
		}
	}

	// a turn that is stopped: the stop is a record with Checked true
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "k3", "cwd": repo, "prompt": "add a note to the README"})
	write("README.md", "# project\n\na clean line\n\nthis line has FORBIDDENWORD in it\n")
	out := runHook(t, "stop", map[string]any{"session_id": "k3", "cwd": repo, "last_assistant_message": "added a note"})
	if !strings.Contains(out, `"decision":"block"`) || !strings.Contains(out, "no-word") {
		t.Fatalf("premise: the added word stops the turn: %q", out)
	}
	expect("k3", map[string]string{"no-word": "true"})
	for _, r := range guardRecordsFor(root, "no-word") {
		if r.Session == "k3" && (r.Pass || r.Checked == nil || !*r.Checked) {
			t.Errorf("the stop is recorded as a stop that had something to look at: %+v", r)
		}
	}
}
