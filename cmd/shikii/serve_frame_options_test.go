package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThePageCannotBeFramedByAnotherSite(t *testing.T) {
	dir := t.TempDir()
	specsDir := filepath.Join(dir, "decisions")
	os.MkdirAll(specsDir, 0o755)
	writeSpec(t, specsDir, "false")
	h := localHostOnly(newServer(serveOpts{specsDir: specsDir, storeDir: filepath.Join(dir, ".shikii")})) // as cmdServe wraps it
	for _, p := range []string{"/", "/v1/status"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "http://127.0.0.1:8095"+p, nil)
		h.ServeHTTP(rec, req)
		xfo := rec.Header().Get("X-Frame-Options")
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.EqualFold(xfo, "DENY") && !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("%s (%d) can be shown inside another site's frame: X-Frame-Options=%q Content-Security-Policy=%q", p, rec.Code, xfo, csp)
		}
	}
}
