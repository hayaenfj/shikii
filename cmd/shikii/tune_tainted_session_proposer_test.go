package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type redirectRT struct{ to *url.URL }

func (r redirectRT) RoundTrip(req *http.Request) (*http.Response, error) {
	req.URL.Scheme, req.URL.Host = r.to.Scheme, r.to.Host
	return http.DefaultTransport.(*http.Transport).RoundTrip(req)
}

// A session marked --tainted (it read production data) never sends text out. tune --propose with a remote proposer must not
// put the example texts into the proposer's prompt.
func TestTuneTaintedSessionWithholdsExamplesFromARemoteProposer(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	var seen []string
	prop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, string(b))
		mu.Unlock()
		w.Write([]byte(`{"choices":[{"message":{"content":"[]"}}]}`))
	}))
	defer prop.Close()
	u, _ := url.Parse(prop.URL)
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = redirectRT{u}
	defer func() { http.DefaultClient.Transport = old }()

	srv := fakeSystemOne(t, "m1", map[string]float64{"change_request": 0.2, "question": 0.7, "other": 0.1})
	specPath := writeSpec(t, dir, "false")
	lab := filepath.Join(dir, "lab.json")
	os.WriteFile(lab, []byte(`[{"inputs":{"message":"PRODUCTION-SECRET-1"},"truth":"change_request"},{"inputs":{"message":"PRODUCTION-SECRET-2"},"truth":"change_request"}]`), 0o600)
	var o tuneOpts
	var out bytes.Buffer
	o.output = &out
	o.specPath, o.storeDir, o.labeled = specPath, filepath.Join(dir, ".shikii"), lab
	o.ef.local, o.ef.model, o.ef.tainted = srv.URL, "m1", true
	o.propose, o.proposer = 2, "https://proposer.example.com"
	_, err := runTune(o)
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatalf("setup: the proposer was never asked (err=%v)\n%s", err, out.String())
	}
	for _, body := range seen {
		if strings.Contains(body, "PRODUCTION-SECRET") {
			t.Fatalf("tainted session sent the example text to the remote proposer:\n%s", body)
		}
	}
}
