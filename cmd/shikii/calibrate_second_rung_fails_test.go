package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// The line of the minimal question is kept when the context rung after it fails (the model stopped answering in between): the run says
// what failed, and what was already fitted is written.
func TestCalibrateKeepsTheMinimalLineWhenTheContextRungFails(t *testing.T) {
	dir := t.TempDir()
	srv, _ := contextModel(t)
	specPath := writeContextSpec(t, dir)
	storeDir := filepath.Join(dir, ".shikii")
	for _, x := range []string{"a", "b", "c"} {
		for verb, truth := range map[string]string{"fix": "change_request", "why": "question"} {
			out := capture(t, func() error {
				return cmdDecide([]string{specPath, "-i", "message=" + verb + " " + x, "-i", "previous=context", "--local", srv.URL, "--store", storeDir})
			})
			trace := traceRe.FindStringSubmatch(out)[1]
			capture(t, func() error { return cmdLabel([]string{trace, truth, "--store", storeDir}) })
		}
	}
	// another model name: both rungs ask again. The one that sees the previous turn is refused
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "Previous turn") {
			http.Error(w, "gone", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		rec := httptest.NewRecorder()
		srv.Config.Handler.ServeHTTP(rec, r)
		io.WriteString(w, strings.Replace(rec.Body.String(), `"model":"m"`, `"model":"m2"`, 1))
	}))
	defer broken.Close()
	out, err := captureErr(func() error {
		return cmdCalibrate([]string{specPath, "--local", broken.URL, "--model", "m2", "--store", storeDir, "--write", "--labeled", "none"})
	})
	if err == nil {
		t.Fatalf("precondition: the context rung fails:\n%s", out)
	}
	sp := mustLoad(t, specPath)
	if len(sp.Calibration) != 1 || sp.Calibration[0].SpecHash != sp.Hash() {
		t.Fatalf("the minimal line was fitted and must be written (%v):\n%s\n%+v", err, out, sp.Calibration)
	}
}
