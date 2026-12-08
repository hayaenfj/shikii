package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// pageRecord marks where the project's page (shikii serve) is currently up (~/.shikii/agent/pages/<project id>.json).
// The port is not fixed; serve takes a free one and writes it. Even when several agents work in the same project, there is one page (0.8.0).
type pageRecord struct {
	Port  int       `json:"port"`
	PID   int       `json:"pid"`
	Scope string    `json:"scope"`
	At    time.Time `json:"at"`
}

func (r pageRecord) url() string { return fmt.Sprintf("http://127.0.0.1:%d", r.Port) }

func pagePath(common, scope string) string {
	return filepath.Join(common, "pages", projectID(scope)+".json")
}

// writePageRecord is written by serve right after it starts listening.
func writePageRecord(common, scope string, port, pid int) error {
	dir := filepath.Join(common, "pages")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(pageRecord{Port: port, PID: pid, Scope: scope, At: time.Now()})
	tmp := filepath.Join(dir, "."+projectID(scope)+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, pagePath(common, scope))
}

func readPageRecord(common, scope string) (pageRecord, bool) {
	var r pageRecord
	b, err := os.ReadFile(pagePath(common, scope))
	if err != nil || json.Unmarshal(b, &r) != nil || r.Port <= 0 {
		return pageRecord{}, false
	}
	return r, true
}

// pageUp reports whether the recorded page answers: the started child is alive and /v1/status returns 200 (hookProbeTimeout).
func pageUp(r pageRecord) bool {
	if r.Port <= 0 || r.PID <= 0 || !processAlive(r.PID) {
		return false
	}
	c := &http.Client{Timeout: hookProbeTimeout}
	resp, err := c.Get(r.url() + "/v1/page-health")
	if err != nil {
		return false
	}
	var health struct {
		Service string `json:"service"`
		PID     int    `json:"pid"`
		Scope   string `json:"scope"`
	}
	var decodeErr error
	identified := resp.Header.Get("X-Shikii-Page") == "1"
	if resp.StatusCode == http.StatusOK {
		var raw []byte
		raw, decodeErr = io.ReadAll(io.LimitReader(resp.Body, 4097))
		if len(raw) > 4096 {
			decodeErr = errors.New("page health response is too large")
		}
		if decodeErr == nil {
			decodeErr = json.Unmarshal(raw, &health)
		}
	}
	resp.Body.Close()
	if identified || health.Service == "shikii-page" {
		return resp.StatusCode == http.StatusOK && decodeErr == nil && health.Service == "shikii-page" && health.PID == r.PID && health.Scope == r.Scope
	}
	// Older pages have no health route. Preserve their status probe, including
	// older generic handlers, without making current pages aggregate their logs.
	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusOK {
		return false
	}
	resp, err = c.Get(r.url() + "/v1/status")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func (s *server) handlePageHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	abs, err := filepath.Abs(s.o.storeDir)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	w.Header().Set("X-Shikii-Page", "1")
	writeJSON(w, 200, map[string]any{"service": "shikii-page", "pid": os.Getpid(), "scope": pageScope(abs)})
}

// livePage returns the URL of this project's page if it is up (http://127.0.0.1:<the free port>), or "" if not.
// A recorded page whose pid is alive and which holds the page lock is up even when it answers slower than the probe (a busy page; 0.9.7).
func livePage(scope string) string {
	common, err := agentHome()
	if err != nil || scope == "" {
		return ""
	}
	if r, ok := readPageRecord(common, scope); ok && (pageUp(r) || (r.PID > 0 && processAlive(r.PID) && pageLockHeld(common, scope))) {
		return r.url()
	}
	return ""
}

// pageLockPath is the lock (flock) the project's page holds for as long as it runs (~/.shikii/agent/pages/<project id>.lock).
// One page per project rests on it, not on the probe's timing: a second serve of the same project cannot take it and exits (0.9.7;
// after the 0.9.6 swap two pages per project were running because a slow /v1/status made the hook start another).
func pageLockPath(common, scope string) string {
	return filepath.Join(common, "pages", projectID(scope)+".lock")
}

// holdPageLock takes the page lock without waiting. The caller keeps the file open while it serves; the kernel drops the lock when the process ends.
func holdPageLock(common, scope string) (*os.File, bool) {
	path := pageLockPath(common, scope)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false
	}
	// pageLockHeld peeks with a shared lock for an instant (another hook, the project list, shikii page), so a start that meets a peek
	// tries again for a moment; a running page holds the lock for its whole life (0.9.7 audit A-3)
	deadline := time.Now().Add(pageLockRetry)
	for attempt := 0; ; attempt++ {
		beforePageLockTry(attempt)
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			return f, true
		}
		if !time.Now().Before(deadline) {
			f.Close()
			return nil, false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// pageLockRetry is how long a start keeps trying; tests set it to 0 so a start that cannot take the lock gives up after one try.
var pageLockRetry = 250 * time.Millisecond

// beforePageLockTry runs right before each try to take the page lock; a test peeks or holds a shared lock there to meet the start.
var beforePageLockTry = func(attempt int) {}

// pageStillOwned reports whether this process is still the project's page: the store it serves (root, as given to serve) exists and the
// page record names this pid. Reconnecting a moved project and uninstall remove the old record; a page that lost it stops instead of
// running on as an orphan (0.9.7 audit B-b). A store not named .shikii (started by hand) counts by its own path (re-audit C-1).
func pageStillOwned(common, scope, root string, pid int) bool {
	if _, err := os.Stat(root); err != nil {
		return false
	}
	r, ok := readPageRecord(common, scope)
	return ok && r.PID == pid
}

// pageOwnerCheck is how often a page started by the hook checks that it is still this project's page (see pageStillOwned).
const pageOwnerCheck = time.Minute

// pageOwnerTicks gives the moments of that check; tests replace it to check at the moment they choose instead of waiting.
var pageOwnerTicks = func() <-chan time.Time { return time.Tick(pageOwnerCheck) }

// pageLockHeld reports whether a page holds the page lock now.
func pageLockHeld(common, scope string) bool {
	f, err := os.OpenFile(pageLockPath(common, scope), os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) != nil {
		return true
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

var (
	pageStartGap   = 30 * time.Second // even if a previously started child died, do not start another within this time (do not hammer a serve that keeps failing)
	pageStaleGuard = 5 * time.Minute  // when the pid in the start-right mark is alive but the page does not answer, clear the mark after this time (pid reuse; audit R5)
	openBrowser    = openInBrowser    // tests swap in something that only records
)

// ensureProjectPage starts `shikii serve --store <scope>/.shikii --port 0` in the background if this project's page is not up
// (on the first request in Claude Code or Codex, so the person never types a start command). The hook does not wait for it to answer (to stay within Claude Code's time limit; audit R5):
// serve itself writes the mark and opens the browser right after it opens its port. The right to start is given to only one hook through startOnceWithin's flock,
// and serve itself does not start if a page is already up, so even when several agents work in the same project there is one page.
// It returns the URL (if up) and whether it started one this time.
func ensureProjectPage(scope string) (string, bool) {
	common, err := agentHome()
	if err != nil || scope == "" {
		return "", false
	}
	if url := livePage(scope); url != "" {
		return url, false
	}
	id := projectID(scope)
	root := filepath.Join(scope, ".shikii")
	clearStaleStartGuard(common, "page-"+id)
	started := startOnceWithin(common, "page-"+id, pageStartGap, func() int {
		return hookSpawn(common, "serve-"+id+".log", "serve", "--store", root, "--port", "0", "--local", hookLocalURL)
	})
	return "", started
}

// clearStaleStartGuard removes the start-right mark when its pid is alive but the page does not answer and the mark is older than pageStaleGuard (so a pid reused by another process never blocks starting forever).
func clearStaleStartGuard(common, what string) {
	path := filepath.Join(common, "starting-"+what)
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var pid int
	var at string
	fmt.Sscanf(string(b), "%d %s", &pid, &at)
	if t, err := time.Parse(time.RFC3339, at); err == nil && time.Since(t) > pageStaleGuard {
		_ = os.Remove(path)
	}
}

// waitForPage waits until the page answers (for the CLI's shikii page; not used in the hook).
func waitForPage(scope string, limit time.Duration) string {
	deadline := time.Now().Add(limit)
	for {
		if url := livePage(scope); url != "" {
			return url
		}
		if time.Now().After(deadline) {
			return ""
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// openInBrowser opens the URL in the default browser (open on macOS, xdg-open on Linux). Does nothing if neither exists. Never makes the hook wait.
func openInBrowser(url string) {
	if runningAsTestBinary() {
		return // never open a real browser from tests (0.9.1)
	}
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	exe, err := lookPath(name)
	if err != nil {
		return
	}
	cmd := exec.Command(exe, url)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err == nil {
		_ = cmd.Process.Release()
	}
}

// pageRef is where the page is, for the hook's text: the URL (ending in /) if up, otherwise it starts the page and returns a "not up yet" text.
func pageRef(scope string) string {
	if url := livePage(scope); url != "" {
		return url + "/"
	}
	ensureProjectPage(scope)
	return pageNotUp
}

const pageNotUp = "(the page is not up yet; the next request's hook starts it)"

// pageNotUpJA is pageNotUp for a Japanese line: "(the page is not up yet. The hook of the next request starts it)".
const pageNotUpJA = "(\u753b\u9762\u306f\u307e\u3060\u8d77\u52d5\u3057\u3066\u3044\u307e\u305b\u3093\u3002\u6b21\u306e\u4f9d\u983c\u306ehook\u304c\u8d77\u52d5\u3057\u307e\u3059)"

// pageNotUpInJapanese puts the Japanese text where the Japanese part of a notice has the English "not up yet" text. A space between a full stop
// and the text goes too: a Japanese sentence does not take one.
func pageNotUpInJapanese(s string) string {
	s = strings.ReplaceAll(s, "\u3002 "+pageNotUp, "\u3002"+pageNotUpJA)
	return strings.ReplaceAll(s, pageNotUp, pageNotUpJA)
}

// pageNotUpInJapaneseLines does it for the lines of s that have Japanese in them (a notice holds an English line and a Japanese line).
func pageNotUpInJapaneseLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.IndexFunc(l, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) }) >= 0 {
			lines[i] = pageNotUpInJapanese(l)
		}
	}
	return strings.Join(lines, "\n")
}

// cmdPage says where this project's page is up (URL, port, pid). It is the entry point an agent uses to answer the person whenever asked.
// If it is not up, it starts it (as the hook does) and then says.
func cmdPage(args []string) error {
	if helpAsked(args, 0) {
		fmt.Fprintln(stdout, "usage: shikii page (no arguments or options; run it inside an initialized project)")
		return nil
	}
	if len(args) != 0 {
		return errors.New("shikii page takes no arguments or options (run it inside an initialized project)")
	}
	root, scope, err := currentProjectStore()
	if err != nil {
		return err
	}
	if active, err := projectActive(root, scope); err != nil || !active {
		return errProjectInactive
	}
	common, err := agentHome()
	if err != nil {
		return err
	}
	url, started := ensureProjectPage(scope)
	if url == "" {
		url = waitForPage(scope, 5*time.Second) // the CLI can wait (the hook does not)
	}
	if url == "" {
		return errors.New("page: not running (could not start it; see ~/.shikii/agent/serve-" + projectID(scope) + ".log)")
	}
	rec, _ := readPageRecord(common, scope)
	state := "up"
	if started {
		state = "started now and opened in the browser"
	}
	fmt.Fprintf(stdout, "page: %s/ (port %d, pid %d, %s)\n", url, rec.Port, rec.PID, state)
	return nil
}
