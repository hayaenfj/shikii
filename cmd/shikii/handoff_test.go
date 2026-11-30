package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Page: /v1/wiki returns the list of work records, and the single-file endpoint serves images as images and text (HTML too) as text/plain. Outside the folder is 400, a missing file is 404.
func TestServeListsHandoffAndServesFilesSafely(t *testing.T) {
	url, _, storeDir := newServeFixture(t, "false", map[string]float64{"change_request": 0.9, "question": 0.1, "other": 0})
	dir := filepath.Join(storeDir, "handoff")
	if err := os.MkdirAll(filepath.Join(dir, "audit"), 0o700); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\nfake")
	files := map[string][]byte{"audit/report-A.md": []byte("# 監査 A\n"), "audit/before.png": png, "page.html": []byte("<script>alert(1)</script>"), "data.bin": {0, 1, 2}}
	for p, b := range files {
		if err := os.WriteFile(filepath.Join(dir, p), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(storeDir, "secret.txt"), []byte("外"), 0o600); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Handoff []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
			Size int64  `json:"size"`
		} `json:"handoff"`
	}
	// the knowledge view gets the top of the place only (a folder as one entry): a place of 900,000 files took 45 seconds and 183 MB
	// when every file was listed. What a folder holds is read when the person opens it.
	kinds := map[string]string{}
	if getJSON(t, url+"/v1/wiki", &list) != 200 {
		t.Fatal("the knowledge view")
	}
	for _, e := range list.Handoff {
		kinds[e.Path] = e.Kind
	}
	if len(kinds) != 3 || kinds["audit"] != "folder" || kinds["page.html"] != "text" || kinds["data.bin"] != "other" {
		t.Fatalf("the knowledge view lists the top of the place, the folder as one entry: %+v", list.Handoff)
	}
	var folder struct {
		Entries []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"entries"`
		More int `json:"more"`
	}
	if getJSON(t, url+"/v1/handoff/list?dir=audit", &folder) != 200 || len(folder.Entries) != 2 || folder.More != 0 {
		t.Fatalf("a folder lists what it holds: %+v", folder)
	}
	for _, e := range folder.Entries {
		if e.Path != "audit/report-A.md" && e.Path != "audit/before.png" {
			t.Fatalf("the paths are relative to the place: %+v", folder.Entries)
		}
	}
	for dir, want := range map[string]int{"..": 400, "audit/../..": 400, ".hidden": 400, "nothing": 404, "page.html": 404} {
		if code := getJSON(t, url+"/v1/handoff/list?dir="+dir, &struct{}{}); code != want {
			t.Fatalf("listing %q: %d, want %d", dir, code, want)
		}
	}
	get := func(p string) (int, http.Header, string) {
		t.Helper()
		resp, err := http.Get(url + "/v1/handoff/file?path=" + p)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, string(b)
	}
	if code, h, body := get("audit/report-A.md"); code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/plain") || body != "# 監査 A\n" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("text: %d %v %q", code, h, body)
	}
	if code, h, body := get("audit/before.png"); code != 200 || h.Get("Content-Type") != "image/png" || body != string(png) {
		t.Fatalf("image: %d %v", code, h)
	}
	if code, h, _ := get("page.html"); code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/plain") || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("html must be served as plain text in a sandbox: %d %v", code, h)
	}
	if code, h, _ := get("data.bin"); code != 200 || h.Get("Content-Disposition") != "attachment" {
		t.Fatalf("other files are downloads: %d %v", code, h)
	}
	if code, _, body := get("../secret.txt"); code != 400 || strings.Contains(body, "外") {
		t.Fatalf("outside the folder: %d %q", code, body)
	}
	if code, _, _ := get("nothing.md"); code != 404 {
		t.Fatalf("missing file: %d", code)
	}
}

// MCP: write, append, list and read with handoff_* of shikii_wiki. Outside the folder is isError.
func TestMCPWritesAndReadsHandoff(t *testing.T) {
	send, _ := mcpSession(t, "false", map[string]float64{"change_request": 0.9, "question": 0.1, "other": 0})
	call := func(args map[string]any) (bool, string) {
		t.Helper()
		r := result(t, send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "shikii_wiki", "arguments": args}}))
		text := r["content"].([]any)[0].(map[string]any)["text"].(string)
		return r["isError"] == true, text
	}
	tools := result(t, send(map[string]any{"jsonrpc": "2.0", "id": 0, "method": "tools/list"}))
	b, _ := json.Marshal(tools)
	for _, must := range []string{"handoff_write", "handoff_read", "handoff_list", "handoff_append", ".shikii/handoff/"} {
		if !strings.Contains(string(b), must) {
			t.Fatalf("tools/list must describe %q", must)
		}
	}
	if bad, text := call(map[string]any{"operation": "handoff_write", "path": "release-0.8.1/steps.md", "content": "1. 監査\n"}); bad {
		t.Fatal(text)
	}
	if bad, text := call(map[string]any{"operation": "handoff_append", "path": "release-0.8.1/steps.md", "content": "2. 公開\n"}); bad {
		t.Fatal(text)
	}
	if bad, text := call(map[string]any{"operation": "handoff_list"}); bad || !strings.Contains(text, "release-0.8.1/steps.md") {
		t.Fatalf("list: %s", text)
	}
	if bad, text := call(map[string]any{"operation": "handoff_read", "path": "release-0.8.1/steps.md"}); bad || !strings.Contains(text, "1. 監査\\n2. 公開\\n") {
		t.Fatalf("read: %s", text)
	}
	if bad, _ := call(map[string]any{"operation": "handoff_write", "path": "../escape.md", "content": "x"}); !bad {
		t.Fatal("writing outside the folder must be an error")
	}
}

// CLI: shikii handoff write / append / list / read.
func TestCLIHandoff(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	capture(t, func() error { return cmdInit(nil) })
	if fi, err := os.Stat(filepath.Join(dir, ".shikii", "handoff")); err != nil || !fi.IsDir() {
		t.Fatal("init must make .shikii/handoff/")
	}
	withStdin(t, "# 手順\n", func() {
		if out := capture(t, func() error { return cmdHandoff([]string{"write", "notes/steps.md"}) }); !strings.Contains(out, ".shikii/handoff/notes/steps.md") {
			t.Fatalf("write: %s", out)
		}
	})
	withStdin(t, "- 足した\n", func() { capture(t, func() error { return cmdHandoff([]string{"append", "notes/steps.md"}) }) })
	if out := capture(t, func() error { return cmdHandoff([]string{"list"}) }); !strings.Contains(out, "notes/steps.md") {
		t.Fatalf("list: %s", out)
	}
	if out := capture(t, func() error { return cmdHandoff([]string{"read", "notes/steps.md"}) }); out != "# 手順\n- 足した\n" {
		t.Fatalf("read: %q", out)
	}
	if err := cmdHandoff([]string{"read", "../x"}); err == nil {
		t.Fatal("outside the folder must fail")
	}
}

func withStdin(t *testing.T, s string, fn func()) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(s)
	defer func() { stdin = old }()
	fn()
}

// audit 0.8.1-1: refuse when Host is not a local name (so DNS rebinding cannot read work records or records). Local names pass.
func TestServeRefusesForeignHosts(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := localHostOnly(ok)
	for host, want := range map[string]int{"127.0.0.1:8095": 200, "localhost:8095": 200, "[::1]:8095": 200, "LOCALHOST": 200, "evil.example": 403, "evil.example:8095": 403, "127.0.0.1.evil.example:8095": 403} {
		req, _ := http.NewRequest(http.MethodGet, "/v1/handoff/file?path=a.md", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Host %q: %d, want %d", host, rec.Code, want)
		}
	}
}

// audit 0.8.1-1: the limit of MCP's handoff_write is 1 MiB of decoded content (600000 bytes full of newlines can be written even when the JSON is over 1 MiB). Over the limit, the reason is returned.
func TestMCPHandoffLimitIsTheDecodedContent(t *testing.T) {
	send, _ := mcpSession(t, "false", map[string]float64{"change_request": 0.9, "question": 0.1, "other": 0})
	call := func(content string) (bool, string) {
		r := result(t, send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "shikii_wiki", "arguments": map[string]any{"operation": "handoff_write", "path": "big.md", "content": content}}}))
		return r["isError"] == true, r["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	// one letter and 599999 line breaks: 600000 bytes decoded, over 1 MiB as JSON (line breaks alone are a text with nothing to
	// read, which handoff_write refuses since the audit of 0.31.0)
	if bad, text := call("x" + strings.Repeat("\n", 599999)); bad {
		t.Fatalf("600000 bytes of text must be accepted: %s", text)
	}
	if bad, text := call(strings.Repeat("a", (1<<20)+1)); !bad || !strings.Contains(text, "1 MiB") && !strings.Contains(text, "1048576") {
		t.Fatalf("more than 1 MiB must be refused with the reason: %s", text)
	}
}

// audit 0.8.1-1: when the CLI's standard input is over 1 MiB, it does not cut it silently; it says so and refuses.
func TestCLIHandoffRefusesTooLongStdin(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	capture(t, func() error { return cmdInit(nil) })
	var err error
	withStdin(t, strings.Repeat("a", 5<<20), func() { err = cmdHandoff([]string{"write", "big.md"}) })
	if err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatalf("too long stdin: %v", err)
	}
}

// audit 0.8.1-3: if the work record folder is a link to a shared place, the project is not used, like the other folders.
func TestProjectStoreRefusesALinkedHandoffFolder(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, ".shikii")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "handoff")); err != nil {
		t.Fatal(err)
	}
	if err := checkProjectStore(root, false); err == nil {
		t.Fatal("a linked handoff folder must be refused like the other folders")
	}
}

// A place that cannot be read (here it is a link, which is never followed) is not a folder that is missing: the listing answers 500,
// and the knowledge view says the work records could not be read.
func TestServeHandoffListSaysWhenThePlaceCannotBeRead(t *testing.T) {
	url, _, storeDir := newServeFixture(t, "false", map[string]float64{"change_request": 0.9, "question": 0.1, "other": 0})
	elsewhere := t.TempDir()
	if err := os.MkdirAll(filepath.Join(elsewhere, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(storeDir, "handoff")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(storeDir, "handoff")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", "work"} {
		if code := getJSON(t, url+"/v1/handoff/list?dir="+dir, &struct{}{}); code != 500 {
			t.Fatalf("listing %q of a place that is a link: %d, want 500", dir, code)
		}
	}
	var list struct {
		Handoff      []any `json:"handoff"`
		HandoffError bool  `json:"handoff_error"`
	}
	if getJSON(t, url+"/v1/wiki", &list) != 200 || !list.HandoffError || len(list.Handoff) != 0 {
		t.Fatalf("the knowledge view says the work records could not be read: %+v", list)
	}
}
