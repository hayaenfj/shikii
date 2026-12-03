package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Front matters that v0.46.3 read, and kept readable after any number of status changes. Each one makes an unknown key that the page
// would write twice (by two names that a reader treats as the same key) once its aliases and tags are written out.
var claimPagesThatStayReadable = map[string]string{
	// an alias makes the second key "author" as well: the later one wins when yaml reads it
	"an alias makes two keys the same": "claim: c\nstatus: tentative\n&k author: 1\n*k : 2",
	// a tagged key is read by the text it decodes to (claim), so it is the page's own key and not an unknown one
	"a tagged key decodes to a known key": "!!binary Y2xhaW0= : the claim\nstatus: tentative\nretest: {spec: s, better: a, than: b}",
}

func TestClaimPageStaysReadableAfterAStatusChange(t *testing.T) {
	for name, front := range claimPagesThatStayReadable {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "p.md")
			if err := os.WriteFile(path, []byte("---\n"+front+"\n---\n# body\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, status := range []string{"confirmed", "rejected"} { // the second change reads what the first one wrote
				pg, body, err := readClaimPage(path)
				if err != nil {
					got, _ := os.ReadFile(path)
					t.Fatalf("read before setting %s: %v\n%s", status, err, got)
				}
				pg.Status = status
				if err := writeClaimPage(path, pg, body); err != nil {
					t.Fatal(err)
				}
			}
			again, _, err := readClaimPage(path)
			if err != nil || again.Status != "rejected" || again.Claim == "" {
				t.Fatalf("after two changes: %v %+v", err, again)
			}
		})
	}
}

// the same pages through the page's own entry: two status changes in a row must both be accepted
func TestServeKeepsAClaimPageChangeableAfterAStatusChange(t *testing.T) {
	for name, front := range claimPagesThatStayReadable {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			specsDir := filepath.Join(dir, "decisions")
			if err := os.MkdirAll(specsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			writeSpec(t, specsDir, "false")
			pdir := filepath.Join(dir, ".shikii", "wiki", "patterns")
			if err := os.MkdirAll(pdir, 0o755); err != nil {
				t.Fatal(err)
			}
			page := filepath.Join(pdir, "p.md")
			if err := os.WriteFile(page, []byte("---\n"+front+"\n---\n# body\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var ef endpointFlags
			ef.model, ef.local = "m", "http://127.0.0.1:1"
			s := httptest.NewServer(newServer(serveOpts{specsDir: specsDir, storeDir: filepath.Join(dir, ".shikii"), ef: ef}))
			t.Cleanup(s.Close)
			for _, status := range []string{"confirmed", "rejected"} {
				code, out := postJSON(t, s.URL+"/v1/wiki/claim", map[string]any{"path": "patterns/p.md", "action": "status", "status": status})
				if code != 200 {
					got, _ := os.ReadFile(page)
					t.Fatalf("set %s: %d %v\n%s", status, code, out, got)
				}
			}
			got, _ := os.ReadFile(page)
			if strings.Count(string(got), "claim") < 1 {
				t.Fatalf("the page lost its claim:\n%s", got)
			}
		})
	}
}

// two keys that are the same once the alias is written out: the later value is the one a reader saw, so it is the one that is kept
func TestClaimPageKeepsTheLaterOfTwoKeysThatAnAliasMadeTheSame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.md")
	if err := os.WriteFile(path, []byte("---\n"+claimPagesThatStayReadable["an alias makes two keys the same"]+"\n---\n# body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pg, body, err := readClaimPage(path)
	if err != nil {
		t.Fatal(err)
	}
	pg.Status = "confirmed"
	if err := writeClaimPage(path, pg, body); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "author: 2") || strings.Contains(string(got), "author: 1") {
		t.Fatalf("the later value is kept:\n%s", got)
	}
}
