package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
)

// A spec with no context question has no context hash: ContextHash() is "" and ContextSpec() is nil. A label or a calibration block whose
// spec_hash is "" (a hand-written block, a label written without it) used to equal that "" and take the context rung, so status, check
// and the page's /v1/status dereferenced the nil spec. A hash that is not the current wording's is a stale one, counted as such.
func TestAnEmptySpecHashIsNotTheContextRungOfASpecWithoutContext(t *testing.T) {
	url, specPath, storeDir := newServeFixture(t, "false", map[string]float64{"change_request": 0.9, "question": 0.1, "other": 0})
	st := store.Store{Dir: storeDir}
	// AppendLabel refuses an empty spec_hash, so this is a labels file edited by hand (or damaged)
	line := `{"trace_id":"tzz","spec_id":"intent","spec_hash":"","type":"choice","model":"m","inputs_hash":"zz","raw":{"change_request":0.9,"question":0.1,"other":0},"truth":"change_request","weight":1,"source":"manual","at":"2026-11-30T00:00:00Z"}` + "\n"
	if err := os.MkdirAll(filepath.Join(storeDir, "labels"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "labels", "intent.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	// the page (a panic in the handler closes the connection: the client sees EOF)
	if resp, err := http.Get(url + "/v1/status"); err != nil {
		t.Errorf("/v1/status did not answer for a label with an empty spec_hash: %v", err)
	} else {
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("/v1/status: %d", resp.StatusCode)
		}
	}

	// shikii status
	var statusErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("shikii status panicked on a label with an empty spec_hash: %v", r)
			}
		}()
		out, err := captureErr(func() error { return cmdStatus([]string{specPath, "--store", storeDir}) })
		statusErr = err
		if !strings.Contains(out, "stale hash") {
			t.Errorf("a label with an empty spec_hash is a stale one:\n%s", out)
		}
	}()
	if statusErr != nil {
		t.Errorf("shikii status: %v", statusErr)
	}

	// shikii check
	sp := mustLoad(t, specPath)
	sp.Calibration = []spec.Calibration{{Model: "m", SpecHash: "", Method: "identity", N: 5, FittedAt: "2026-12-01"}}
	var violations []string
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("shikii check panicked on a calibration block with an empty spec_hash: %v", r)
			}
		}()
		violations = checkSpec(sp, st)
	}()
	if len(violations) != 1 || !strings.Contains(violations[0], "stale spec_hash") {
		t.Errorf("an empty spec_hash is a stale one: %v", violations)
	}

	// The context rung is still the context rung when the spec has one (a negative control: the guard must not hide it)
	if sp.IsContextHash("") {
		t.Errorf("a spec without context must not take %q as its context hash", "")
	}
	ctx := mustLoad(t, writeContextSpec(t, t.TempDir()))
	if !ctx.IsContextHash(ctx.ContextHash()) || ctx.IsContextHash(ctx.Hash()) || ctx.IsContextHash("") {
		t.Errorf("a spec with context has exactly one context hash")
	}
}
