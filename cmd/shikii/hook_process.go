package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// modelUp reports whether the local model answers (/health, 300ms. up.go's probe is 3s × 3 requests, too heavy for a hook).
func modelUp() bool {
	c := &http.Client{Timeout: hookProbeTimeout}
	resp, err := c.Get(strings.TrimRight(hookLocalURL, "/") + "/health")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

// lookPath is the PATH lookup (tests replace it).
var lookPath = exec.LookPath

// Returns the real path of the same repo as the listing, so conversations of another repo with the same name are not mixed in,
// and requests from subdirectories or symlinks are treated as the same work.
func treeStateWithScope(cwd string) (hash, listing string, listed bool, project, scope string) {
	if cwd == "" {
		return "", "", false, "", ""
	}
	scope = treeProjectScope(cwd, cwd)
	project = filepath.Base(filepath.Clean(cwd))
	ctx, cancel := context.WithTimeout(context.Background(), hookGitTimeout)
	defer cancel()
	place, ok := gitPlaceAt(ctx, cwd) // the top folder and the repo's object folder, in one question (the hook asked three times before)
	if !ok {
		return "", "", false, project, scope // outside git: the marker is the cwd's name
	}
	top, objects := place.top, place.objects // objects is absolute: a path git gave relative to a subdirectory is joined to it there
	project = filepath.Base(top)
	scope = treeProjectScope(cwd, top) // a worktree kept under a project is that project's work: its records are the project's, its files are compared here
	dir := top                         // from here on, at the repo's root (even a session started in a subdirectory sees the whole repo)
	scratch, err := os.MkdirTemp("", "shikii-git-*")
	if err != nil {
		return "", "", false, project, scope
	}
	defer os.RemoveAll(scratch)
	env := []string{
		"GIT_INDEX_FILE=" + filepath.Join(scratch, "index"),
		"GIT_OBJECT_DIRECTORY=" + filepath.Join(scratch, "objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + objects,
	}
	if err := os.MkdirAll(filepath.Join(scratch, "objects"), 0o755); err != nil {
		return "", "", false, project, scope
	}
	// a path git cannot add (a nested repository without a commit, a file without permission to read) is left out, and the rest is
	// listed: git exits 1 then. Any other failure, and a timeout, leaves the tree unknown.
	var filters []string
	if !gitAddWhatItCan(ctx, dir, env, nil) {
		// git stops at the first file whose required filter does not run (git-lfs that is not installed): without the requirement the
		// file is listed by the contents it has
		if filters = optionalFilters(ctx, dir); len(filters) == 0 || !gitAddWhatItCan(ctx, dir, env, filters) {
			return "", "", false, project, scope
		}
	}
	// add -A started from an empty index, so it skipped the files Git tracks although an ignore rule names them (added with -f, or
	// the rule came after the commit). Their changes are the repo's changes too: name them from the repo's own index and add them.
	if !addTrackedIgnored(ctx, top, env, filters) {
		return "", "", false, project, scope
	}
	// The listing of the temporary index, without the internal records: `git add` errors on a negated pattern for an ignored path, so
	// it could not leave them out, but the pathspec of `ls-files` only filters what the index holds. The hash is that of the whole
	// listing, which says the mode, the blob and the path of every file just as the tree id did (so the two change together, and no
	// `rm --cached` of the records and no `write-tree` is needed). It is read to the end, also past the part kept (a huge repo is
	// not read into memory and then thrown away: only the first listingMax bytes are kept).
	ls := exec.CommandContext(ctx, "git", "ls-files", "--stage", "--full-name", "--", ".", ":(exclude).shikii")
	ls.WaitDelay = hookGitWaitDelay
	ls.Dir = dir
	// GIT_LITERAL_PATHSPECS=1 (some tools export it) would read `:(exclude).shikii` as the name of a file and let the records in, and
	// GIT_ICASE_PATHSPECS=1 would leave out a folder that differs from it only in case
	ls.Env = append(append(os.Environ(), env...), "GIT_LITERAL_PATHSPECS=0", "GIT_ICASE_PATHSPECS=0")
	ls.Stderr = io.Discard
	sum := sha256.New()
	kept := &headWriter{max: listingMax + 1}
	ls.Stdout = io.MultiWriter(sum, kept) // a writer, not StdoutPipe: then Run reads to the end and WaitDelay can close the pipe a child of git holds
	if ls.Run() != nil {
		return "", "", false, project, scope // a listing cut short is another tree's hash: unknown, as for every other failed step
	}
	hash = treeHashPrefix + hex.EncodeToString(sum.Sum(nil))[:16]
	if len(kept.b) > listingMax {
		return hash, "", false, project, scope
	}
	return hash, strings.TrimRight(string(kept.b), "\n"), true, project, scope // only the line ends: a name may end with a space
}

// treeHashPrefix starts the hash of the working tree. Before it, the hash was that of the tree id `git write-tree` gave: 16 hex digits
// and no prefix. A hash kept by a request of that time still sits in a session that outlives an update, so the two kinds must not be
// told apart as "changed" (settlePending).
const treeHashPrefix = "l:"

// headWriter keeps the first max bytes written to it and drops the rest; the caller sees that more came by len(b) reaching max.
type headWriter struct {
	b   []byte
	max int
}

func (w *headWriter) Write(p []byte) (int, error) {
	if room := w.max - len(w.b); room > 0 {
		w.b = append(w.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// addTrackedIgnored adds to the temporary index (env) the files the repo's index tracks although an ignore rule names them.
// Only files that are there are added (a removed one stays out, like any removed file); the internal records are left out here
// as they are removed right after. ok is false when git fails (the listing is then unknown, as for the other steps).
func addTrackedIgnored(ctx context.Context, top string, env, filters []string) bool {
	ls := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--ignored", "--exclude-standard")
	ls.WaitDelay = hookGitWaitDelay
	ls.Dir = top
	ls.Stderr = io.Discard
	out, err := ls.Output()
	if err != nil {
		return false
	}
	var paths bytes.Buffer
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" || p == ".shikii" || strings.HasPrefix(p, ".shikii/") {
			continue
		}
		if info, err := os.Lstat(filepath.Join(top, filepath.FromSlash(p))); err != nil || info.IsDir() {
			continue
		}
		paths.WriteString(p)
		paths.WriteByte(0)
	}
	if paths.Len() == 0 {
		return true
	}
	args := append(filters, "update-index", "--add", "-z", "--stdin")
	if gitIndex(ctx, top, env, strings.NewReader(paths.String()), args...) == nil {
		return true
	}
	// update-index stops at the first file it cannot read, or whose required filter does not run: add the ones that can be read, as
	// git add --ignore-errors does, without the requirement
	if len(filters) == 0 {
		filters = optionalFilters(ctx, top)
		args = append(filters, args...)
	}
	var readable strings.Builder
	for _, p := range strings.Split(strings.TrimSuffix(paths.String(), "\x00"), "\x00") {
		full := filepath.Join(top, filepath.FromSlash(p))
		if info, err := os.Lstat(full); err != nil {
			continue
		} else if info.Mode().IsRegular() {
			f, err := os.Open(full)
			if err != nil {
				continue
			}
			f.Close()
		}
		readable.WriteString(p + "\x00")
	}
	return (readable.Len() < paths.Len() || len(filters) > 0) && gitIndex(ctx, top, env, strings.NewReader(readable.String()), args...) == nil
}

// gitIndex runs a git command that writes the temporary index (env).
func gitIndex(ctx context.Context, dir string, env []string, stdin io.Reader, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.WaitDelay = hookGitWaitDelay
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = stdin
	return cmd.Run()
}

// gitAddWhatItCan adds the whole tree to the temporary index (env). It reports true also when git left out paths it cannot add, which it
// says with exit code 1; any other failure, and a timeout, is false.
func gitAddWhatItCan(ctx context.Context, dir string, env, filters []string) bool {
	err := gitIndex(ctx, dir, env, nil, append(filters, "add", "-A", "--ignore-errors", "--", ".")...)
	var exit *exec.ExitError
	return err == nil || errors.As(err, &exit) && exit.ExitCode() == 1 && ctx.Err() == nil
}

// optionalFilters is the git options that lift the requirement of every filter the configuration requires (filter.<name>.required).
func optionalFilters(ctx context.Context, dir string) []string {
	cmd := exec.CommandContext(ctx, "git", "config", "-z", "--name-only", "--get-regexp", `^filter\..*\.required$`)
	cmd.WaitDelay = hookGitWaitDelay
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var options []string
	for _, key := range strings.Split(string(out), "\x00") {
		if key != "" && !strings.Contains(key, "=") { // -c cannot name a key with = in it
			options = append(options, "-c", key+"=false")
		}
	}
	return options
}

// hookGitWaitDelay is how long a git command of the hook waits for its output pipes once its context has ended and git is killed. What git
// started (an fsmonitor hook, a clean filter) can outlive it and hold the pipes, and without a delay Run waits for the child to end.
const hookGitWaitDelay = 200 * time.Millisecond

func hookLog(msg string) { hookLogWithin(msg, hookLogLineMax) }

// hookLogWithin is hookLog with the longest line it keeps given (a line that carries only names and numbers beside a bounded message).
func hookLogWithin(msg string, max int) {
	agent, err := agentHome()
	if err != nil {
		return
	}
	p := filepath.Join(agent, "hook.log")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	msg = strings.ReplaceAll(cut(msg, max), "\n", " ") // do not keep the model's response body (it may contain requests or replies) whole
	fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), msg)
}

// spawnShikii starts `shikii <args>` detached with Setsid and appends output to ~/.shikii/agent/<logName>. Neither the hook nor install waits. Returns the child's pid.
func spawnShikii(agent, logName string, args ...string) int {
	exe, err := executablePath()
	if err != nil {
		hookLog("cannot find shikii: " + err.Error())
		return 0
	}
	if runningAsTestBinary() {
		return 0 // a go test binary runs the whole test suite regardless of its arguments. Starting it in the background makes them pile up (0.9.1: 75 were left on 2026-10-25)
	}
	logf, err := os.OpenFile(filepath.Join(agent, logName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0
	}
	defer logf.Close()
	fmt.Fprintf(logf, "%s shikii %s: started in the background\n", time.Now().Format(time.RFC3339), strings.Join(args, " "))
	cmd := exec.Command(exe, args...)
	cmd.Stdout = logf
	cmd.Stderr = logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(logf, "%s shikii %s: %v\n", time.Now().Format(time.RFC3339), strings.Join(args, " "), err)
		return 0
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid
}

// runningAsTestBinary reports whether the current executable was built by go test (its name ends in .test). Guards against real background processes and browsers.
// It asks processExecutable, not executablePath: a test that swaps executablePath for a fixed binary must not switch the guard off.
func runningAsTestBinary() bool {
	exe, err := processExecutable()
	return err == nil && strings.HasSuffix(filepath.Base(exe), ".test")
}

// startOnce gives the right to start to only one hook via a flock on guard (~/.shikii/agent/starting-<what>), and does not start if the previously started child is still alive (pid)
// or within hookStartGap. During a long model download (even past 10 minutes), a live child prevents a double start. fn returns the started child's pid.
func startOnce(agent, what string, fn func() int) bool {
	return startOnceWithin(agent, what, hookStartGap, fn)
}

// startOnceWithin is startOnce with the gap given. The page uses 30 seconds (can be restarted right after stopping), the model 10 minutes (download takes time).
func startOnceWithin(agent, what string, gap time.Duration, fn func() int) bool {
	_ = os.MkdirAll(agent, 0o755)
	guard := filepath.Join(agent, "starting-"+what)
	f, err := os.OpenFile(guard, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return false // another hook is starting it right now
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	b, _ := io.ReadAll(f)
	var pid int
	var at string
	fmt.Sscanf(string(b), "%d %s", &pid, &at)
	if pid > 0 && processAlive(pid) {
		return false
	}
	if t, err := time.Parse(time.RFC3339, at); err == nil && time.Since(t) < gap {
		return false
	}
	pid = fn()
	_ = f.Truncate(0)
	_, _ = f.Seek(0, 0)
	fmt.Fprintf(f, "%d %s\n", pid, time.Now().Format(time.RFC3339))
	return true
}

// processAlive reports whether the process pid still exists (signal 0).
func processAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

// ensureModel starts `shikii up` in the background if local was chosen (the project's choice, else SHIKII_MODEL) and the local model
// (hookLocalURL) does not answer. Without that choice nothing is started: with a key the decisions go to Jev, and with neither the
// hooks ask no model. Without llama-server it does not start and writes one line on how to install to hook.log (once per 10 minutes).
// The first run downloads the model, so for the few turns until it answers there are simply no records. The hook does not wait for this.
func ensureModel(agent, store string) {
	if modelChoiceFor(store) != "local" || modelUp() {
		return
	}
	startOnce(agent, "model", func() int {
		if _, err := lookPath("llama-server"); err != nil {
			hookLog("no local model on " + hookLocalURL + " and no llama-server on PATH: install llama.cpp (brew install llama.cpp) and the hooks will start it; until then they record nothing")
			return 0
		}
		if store != "" {
			return hookSpawn(agent, "up.log", "up", "--store", store)
		}
		return hookSpawn(agent, "up.log", "up")
	})
}

// ensurePage starts the page of this store's (root) project in the background if it is not running (0.8.0: one per project, on a free port).
func ensurePage(root string) {
	ensureProjectPage(filepath.Dir(root))
}

// hookEvent is one entry added to settings. command is the shikii on PATH (same style as the MCP settings). matcher is only for events that select a tool (PreToolUse).
type hookEvent struct {
	event, cmd string
	timeout    int
	matcher    string // tools PreToolUse looks at (the edit tools and the shell, for tool-lesson. Other tools do not trigger the hook)
}
