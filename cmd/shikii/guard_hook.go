package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Checks that stop the turn, and what was observed in the turn (0.7.3).
// Changed files are the difference between the listing taken at the request (sessions/<id>.files) and the current listing (same as hookStop). Added lines are
// lines found only in the current content when comparing, line by line, the content at the request with the current content. The content at the request is the listing's blob if it is in the repo,
// otherwise (the blob of a file that was uncommitted at the request disappears together with the temporary store the listing was taken in) the table of that file's keyed line
// hashes kept at the request (guard_lines.go), and without one the HEAD content at the request (the diff from HEAD), and otherwise empty.
// Whichever of these is read, the lines a forbidden-words guard stopped and that were not removed or committed are added lines
// (the record of the repository, guard_stopped.go).
// This turn's commits are the log from the HEAD saved at the request (session.Head) to the current HEAD (not checked when HEAD cannot be followed).
// When something cannot be read, it counts as "unknown" and the check passes (it stops only when certain). One unknown is recorded as such:
// when the HEAD saved at the request is no longer an ancestor of the current HEAD, commit-body stops nothing and its record is "unverified", not a pass.

func gitRun(ctx context.Context, dir string, args ...string) (string, bool) {
	out, ok, _ := gitRunAnswered(ctx, dir, args...)
	return out, ok
}

// gitRunAnswered is gitRun that also says whether git answered: it ran and exited with a code (also an error), as opposed to a timeout or a
// git that did not start.
func gitRunAnswered(ctx context.Context, dir string, args ...string) (out string, ok, answered bool) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.WaitDelay = hookGitWaitDelay
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return "", false, gitAnswered(ctx, err)
	}
	return buf.String(), true, true
}

// gitRunInEvent is gitRun for a question that is asked again after the place of the repository got no answer: it takes part in the time the
// hook event may wait for git (placeMemo.ask), and is not started when none is left.
func gitRunInEvent(ctx context.Context, dir string, args ...string) (string, bool) {
	var out string
	var ok bool
	if !eventPlaces.ask(ctx, func(ctx context.Context) bool {
		var answered bool
		out, ok, answered = gitRunAnswered(ctx, dir, args...)
		return answered
	}) {
		return "", false
	}
	return out, ok
}

// gitHead returns HEAD at the time of the request ("" for an empty repo or outside git).
func gitHead(cwd string) string {
	if cwd == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookGitTimeout)
	defer cancel()
	// HEAD comes with the answer about the repository when git was asked just now (hook_git_place.go): no process of its own. When the
	// place was kept from an earlier request, HEAD (which every commit changes) is read from the files of the repository (its own `.git` folder, or the git folder of a worktree
	// or a submodule). Where the files are not the whole story (a reftable, a ref of one worktree) or git has no working tree to answer about (a bare repository), git is
	// asked alone below.
	if place, ok := gitPlaceAt(ctx, cwd); ok {
		if place.headKnown {
			return place.head
		}
		if place.gitDir != "" {
			if head, known := headFromFiles(place.gitDir, place.commonDir); known {
				return head
			}
		}
	}
	if outsideGit(cwd) {
		return "" // nothing above cwd is, or can be, a repository: git would say there is no HEAD
	}
	out, ok := gitRunInEvent(ctx, cwd, "rev-parse", "HEAD")
	if !ok {
		return ""
	}
	return strings.TrimSpace(out)
}

// addedLines returns lines that are in new but not in old (multiset difference).
func addedLines(old, new []byte) []string {
	return addedLinesStopped(old, new, nil)
}

// addedLinesStopped is addedLines where the copies of lines a guard stopped (stopped, by line) are not counted in old: a line
// in old n times and stopped m times is matched n-m times (guard_stopped.go).
func addedLinesStopped(old, new []byte, stopped map[string]int) []string {
	count := map[string]int{}
	for _, l := range strings.Split(string(old), "\n") {
		count[l]++
	}
	for l, s := range stopped {
		if count[l] > 0 {
			count[l] = max(0, count[l]-s)
		}
	}
	return linesNotIn(new, func(l string) string { return l }, count)
}

// linesNotIn returns the non-blank lines of new whose key is not left in count, taking one from count for each line matched.
func linesNotIn(new []byte, key func(string) string, count map[string]int) []string {
	var out []string
	for _, l := range strings.Split(string(new), "\n") {
		if k := key(l); count[k] > 0 {
			count[k]--
			continue
		}
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func isBinary(b []byte) bool { return bytes.IndexByte(b, 0) >= 0 }

// guardTurnInput builds what was observed in the turn. before is the listing at the request (its first line is the request marker); changed is the changed files that hookStop found.
func guardTurnInput(cwd, before string, changed []string, known bool, head string, since time.Time) guardInput {
	return guardTurnInputKept(cwd, before, nil, changed, known, head, since)
}

// guardTurnInputKept is guardTurnInput with the table of the lines of the files that were not committed at the request
// (guard_lines.go; nil when none was kept): such a file is compared with that table instead of the request's HEAD.
func guardTurnInputKept(cwd, before string, kept *keptLines, changed []string, known bool, head string, since time.Time) guardInput {
	return guardTurnInputStopped("", cwd, before, kept, changed, known, head, since)
}

// guardTurnInputStopped is guardTurnInputKept that also applies the record of the lines forbidden-words guards stopped in the
// repository (guard_stopped.go, kept under root; "" reads none): whichever way the content at the start of a file is read,
// the copies of its current lines that the record holds are added lines, also when they were there at the start.
func guardTurnInputStopped(root, cwd, before string, kept *keptLines, changed []string, known bool, head string, since time.Time) guardInput {
	in := guardInput{Changed: changed, Known: known, Added: map[string][]string{}}
	// Where the repository cannot be opened, no changed file was observed: they are all unread, not files without an added line
	// (a check that tells whether it had anything to look at, Checked, would otherwise count the turn as empty)
	if cwd == "" {
		in.Unread = append(in.Unread, changed...)
		return in
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*hookGitTimeout)
	defer cancel()
	place, ok := gitPlaceAt(ctx, cwd)
	if !ok {
		in.Unread = append(in.Unread, changed...)
		return in
	}
	top := place.top
	in.repo = top
	topRoot, err := os.OpenRoot(top)
	if err != nil {
		in.Unread = append(in.Unread, changed...)
		return in
	}
	defer topRoot.Close()
	var stopped *stoppedTable
	if root != "" {
		if scope := feedbackScope(top); scope != "" {
			stopped = readStoppedTable(stoppedLinesPath(root, scope), scope)
			in.stopped = stopped
		}
	}
	// the content of a file in the commit that was HEAD at the start, read once (the copies of a stopped line committed after it
	// was stopped and before the turn are no longer stopped lines; nil when the start's HEAD is not known)
	headOf := func(p string) func() []byte {
		var b []byte
		read := false
		return func() []byte {
			if !read {
				b, read = headContent(ctx, top, head, p), true
			}
			return b
		}
	}
	oldSHA := parseListing(before)
	for i, p := range changed {
		if i >= guardFilesMax {
			in.Unread = append(in.Unread, changed[i:]...)
			break
		}
		now, ok := readGuardFile(topRoot, p)
		if !ok {
			// a file that is gone was observed (it adds no line); any other file that cannot be read was not
			if _, err := topRoot.Lstat(filepath.FromSlash(p)); !errors.Is(err, fs.ErrNotExist) {
				in.Unread = append(in.Unread, p)
			}
			continue
		}
		if isBinary(now) {
			in.Unread = append(in.Unread, p)
			continue
		}
		startHead := headOf(p)
		stoppedHere := stopped.stoppedIn(p, now, startHead)
		// the content at the request: the listing's blob ("mode sha": only the sha names it); when that blob is gone (the file was
		// uncommitted at the request), the table of its lines kept at the request for that same blob, and without one the commit
		// that was HEAD at the request, never the HEAD this turn's own commits moved to (the current HEAD only when the request's
		// HEAD is not known). A file that was not in the listing is new: every line is added.
		var old []byte
		if meta := strings.Fields(oldSHA[p]); len(meta) == 2 {
			if s, ok := gitRun(ctx, top, "cat-file", "blob", meta[1]); ok {
				old = []byte(s)
			} else if f, ok := kept.file(p, meta[1]); ok {
				if lines := kept.addedAgainst(f, now, stoppedHere); len(lines) > 0 {
					in.Added[p] = lines
				}
				continue
			} else if head != "" {
				old = startHead()
			} else if s, ok := gitRun(ctx, top, "show", "HEAD:"+p); ok {
				old = []byte(s)
			}
		}
		if lines := addedLinesStopped(old, now, stoppedHere); len(lines) > 0 {
			in.Added[p] = lines
		}
	}
	if head != "" {
		// If the request's HEAD is not an ancestor of the current HEAD (switched to another line of history), head..HEAD is someone else's or older commits, so do not check them.
		// Even when it is an ancestor, do not check commits made before the request (existing commits brought in by switching branches)
		if _, ancestor := gitRun(ctx, top, "merge-base", "--is-ancestor", head, "HEAD"); !ancestor {
			in.CommitsUnreadable = true // commit-body records that it could not verify the turn's commits, instead of a pass
			return in
		}
		if out, ok := gitRun(ctx, top, "log", "--no-merges", "--format=%ct%x1f%B%x1e", head+"..HEAD"); ok { // ignore the automatic text of merges
			in.CommitsKnown = true
			for _, rec := range strings.Split(out, "\x1e") {
				ts, body, found := strings.Cut(strings.TrimSpace(rec), "\x1f")
				if !found {
					continue
				}
				// a commit with no subject and no body (--allow-empty-message) goes to the check as a commit with no body (empty string)
				if sec, err := strconv.ParseInt(strings.TrimSpace(ts), 10, 64); err == nil && !since.IsZero() && sec < since.Unix()-1 {
					continue
				}
				in.Commits = append(in.Commits, strings.TrimSpace(body))
			}
		}
	}
	return in
}

// guardWorkingTreeInput is for `shikii guard try`: the diff from HEAD (modified and untracked) counts as changed files, and added lines are compared with HEAD. It does not look at commits.
func guardWorkingTreeInput(dir string) guardInput {
	in := guardInput{Added: map[string][]string{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*hookGitTimeout)
	defer cancel()
	top, ok := gitRun(ctx, dir, "rev-parse", "--show-toplevel")
	if !ok {
		return in
	}
	top = strings.TrimSpace(top)
	status, ok := gitRun(ctx, top, "status", "--porcelain", "--untracked-files=all", "--no-renames")
	if !ok {
		return in
	}
	in.Known = true
	for _, line := range strings.Split(status, "\n") {
		if len(line) < 4 {
			continue
		}
		p := gitPath(strings.TrimSpace(line[3:]))
		if p == "" || strings.HasPrefix(p, ".shikii/") {
			continue
		}
		in.Changed = append(in.Changed, p)
	}
	topRoot, err := os.OpenRoot(top)
	if err != nil {
		return in
	}
	defer topRoot.Close()
	for i, p := range in.Changed {
		if i >= guardFilesMax {
			break
		}
		now, ok := readGuardFile(topRoot, p)
		if !ok || isBinary(now) {
			continue
		}
		var old []byte
		if s, ok := gitRun(ctx, top, "show", "HEAD:"+p); ok {
			old = []byte(s)
		}
		if lines := addedLines(old, now); len(lines) > 0 {
			in.Added[p] = lines
		}
	}
	return in
}

// guardSinceInput is for `shikii guard try` in a worktree kept apart from the project's own tree: everything the tree changed since base,
// the commit where its branch left the project's (committed, staged, unstaged and untracked files), with the bodies of the commits made
// since then. Added lines are compared with base.
func guardSinceInput(dir, base string) guardInput {
	in := guardInput{Added: map[string][]string{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*hookGitTimeout)
	defer cancel()
	top, ok := gitRun(ctx, dir, "rev-parse", "--show-toplevel")
	if !ok {
		return in
	}
	top = strings.TrimSpace(top)
	diff, ok := gitRun(ctx, top, "diff", "--name-only", "--no-renames", base)
	if !ok {
		return in
	}
	status, ok := gitRun(ctx, top, "status", "--porcelain", "--untracked-files=all", "--no-renames")
	if !ok {
		return in
	}
	in.Known = true
	seen := map[string]bool{}
	add := func(p string) {
		p = gitPath(strings.TrimSpace(p))
		if p == "" || strings.HasPrefix(p, ".shikii/") || seen[p] {
			return
		}
		seen[p] = true
		in.Changed = append(in.Changed, p)
	}
	for _, line := range strings.Split(diff, "\n") {
		add(line)
	}
	for _, line := range strings.Split(status, "\n") {
		if strings.HasPrefix(line, "?? ") { // the files git does not track yet are not in the diff from base
			add(line[3:])
		}
	}
	topRoot, err := os.OpenRoot(top)
	if err != nil {
		return in
	}
	defer topRoot.Close()
	for i, p := range in.Changed {
		if i >= guardFilesMax {
			break
		}
		now, ok := readGuardFile(topRoot, p)
		if !ok || isBinary(now) {
			continue
		}
		var old []byte
		if s, ok := gitRun(ctx, top, "show", base+":"+p); ok {
			old = []byte(s)
		}
		if lines := addedLines(old, now); len(lines) > 0 {
			in.Added[p] = lines
		}
	}
	if out, ok := gitRun(ctx, top, "log", "--no-merges", "--format=%ct%x1f%B%x1e", base+"..HEAD"); ok { // ignore the automatic text of merges
		in.CommitsKnown = true
		for _, rec := range strings.Split(out, "\x1e") {
			if _, body, found := strings.Cut(strings.TrimSpace(rec), "\x1f"); found {
				in.Commits = append(in.Commits, strings.TrimSpace(body))
			}
		}
	}
	return in
}

// worktreeBase is the commit where the working tree at dir left the project's branch, when dir is in a worktree of the project's
// repository kept apart from the project's own tree. "" otherwise: the project's own tree, another repository, outside git, no commit.
func worktreeBase(project, dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*hookGitTimeout)
	defer cancel()
	top, ok := gitRun(ctx, dir, "rev-parse", "--show-toplevel")
	if !ok {
		return ""
	}
	// the project's own tree, also when the project is a folder below the top of that tree
	if own, ok := gitRun(ctx, project, "rev-parse", "--show-toplevel"); !ok || feedbackScope(strings.TrimSpace(top)) == feedbackScope(strings.TrimSpace(own)) {
		return ""
	}
	head := gitHead(project)
	if head == "" {
		return ""
	}
	base, ok := gitRun(ctx, strings.TrimSpace(top), "merge-base", "HEAD", head)
	if !ok {
		return ""
	}
	return strings.TrimSpace(base)
}

// guardStop runs the enabled checks at Stop and, if one fails, returns output that blocks (decision: block). Results are kept in records/guards.jsonl.
// base is the start the turn is compared with: the request's, or the stretch a slash command opened (guard_turn.go).
// A guard stops a turn at most once. A failing guard stops the Stop unless that same guard already stopped an earlier Stop of this turn,
// whatever stopped the Stops in between (the built-in routine check, another guard): the stops of one turn are capped by the number of
// guards, so there is no endless loop. After its own stop a guard only records whether the work was fixed (recheck).
// halted says the routine check ends the turn incomplete at this Stop: nothing is stopped then, and a failure is kept as a recheck.
func guardStop(root string, in *hookInput, base guardBaseline, before string, changed []string, known bool, halted bool) (hookOut, error) {
	guards, err := enabledGuards(root)
	if err != nil || len(guards) == 0 {
		return hookOut{}, err
	}
	input := guardTurnInputStopped(root, in.CWD, before, readKeptLines(base.Lines, base.Header), changed, known, base.Head, base.HeadAt)
	var recs []guardRecord
	var failed []guardResult
	now := time.Now().UTC()
	loc := hookLoc{Lang: hookLang()}
	// stopped: at an earlier Stop of this turn. toolStopped: a command or a publication before it ran this turn (0.11): passing now is the fix
	stopped, toolStopped := turnStoppedGuards(root, in.SessionID, base.Turn)
	var failingWords []guard // the forbidden-words guards that fail now (stopping or not): their lines are kept as stopped
	wordGuards := false
	for _, g := range guards {
		r := evalGuard(g, input)
		if g.Kind == guardKindForbiddenWords {
			wordGuards = true
			if !r.Pass {
				failingWords = append(failingWords, g)
			}
		}
		// The page retains localized evidence; the agent receives English scaffolding.
		reason := bi(r.Reason, r.ReasonJA, loc)
		stops := !r.Pass && !halted && !stopped[r.ID]
		rec := r.record(in.SessionID, base.Turn, reason)
		rec.At, rec.Recheck = now, !stops && (!r.Pass || stopped[r.ID] || toolStopped[r.ID])
		recs = append(recs, rec)
		if stops {
			failed = append(failed, r)
		}
	}
	if wordGuards {
		// the lines a forbidden-words guard stopped stay added lines, in every session of the repository, until removed or
		// committed; this Stop looks again only at the files its turn changed (guard_stopped.go)
		keepStoppedLines(root, failingWords, input, base.Head)
	}
	if err := keepStopRecords(root, in, recs); err != nil {
		return hookOut{}, err
	}
	if len(failed) == 0 {
		return hookOut{}, nil // every failing guard already stopped this turn once (or the turn ends incomplete). Whether it was fixed stays in the records
	}
	var b strings.Builder
	b.WriteString("shikii: a check that stops the turn failed. Fix it before finishing (these checks were set by a person).\n")
	for _, f := range failed {
		b.WriteString("- " + f.ID + ": " + f.Reason + "\n")
	}
	b.WriteString("Removing a check itself is the person's decision: shikii guard disable <id>")
	ids := make([]string, 0, len(failed))
	for _, f := range failed {
		ids = append(ids, f.ID)
	}
	return hookOut{Block: true, Reason: b.String(), System: bi(
		"shikii: the check that stops the turn ("+strings.Join(ids, ", ")+") failed, so the agent was told to fix it before finishing",
		"shikii: 止める検査("+strings.Join(ids, ", ")+")に引っかかりました。直してから終えるよう、エージェントに伝えました。", loc)}, nil
}
