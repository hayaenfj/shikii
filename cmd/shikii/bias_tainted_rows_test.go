package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
	"github.com/hayaenfj/shikii/internal/systemone"
)

// Text recorded as tainted is never sent to hosted (calibrate's replay and tune honour it). shikii bias must too.
func TestBiasNeverSendsTaintedTextToHosted(t *testing.T) {
	dir := t.TempDir()
	var hostedHits atomic.Int32
	answer := func(hits *atomic.Int32) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hits != nil {
				hits.Add(1)
			}
			var req systemone.Request
			_ = json.NewDecoder(r.Body).Decode(&req)
			probs := map[string]float64{"a": 0.9, "b": 0.1}
			resp := systemone.Response{Model: "m1", Answers: map[string]systemone.Answer{}}
			for k := range req.Questions {
				resp.Answers[k] = systemone.Answer{Type: "choice", Choice: "a", Probabilities: probs}
			}
			_ = json.NewEncoder(w).Encode(resp)
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	hosted := answer(&hostedHits)
	local := answer(nil)
	t.Setenv("DECISIONS_API_KEY", "k")
	t.Setenv("SHIKII_MODEL", "")
	specPath := filepath.Join(dir, "s.yaml")
	src := "id: s\nversion: 1\ntype: choice\nquestion: Which?\noptions:\n  - id: a\n    description: first\n  - id: b\n    description: second\nstate:\n  template: \"{{ message }}\"\n  required: [message]\npolicy:\n  send_to: [hosted, local]\n  pii: false\nthresholds:\n  act: 0.9\n  ask: 0.5\neval:\n  min_n: 1\n"
	if err := os.WriteFile(specPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	sp, err := spec.Load(specPath)
	if err != nil {
		t.Fatal(err)
	}
	storeDir := filepath.Join(dir, ".shikii")
	st := store.Store{Dir: storeDir}
	inputs := map[string]string{"message": "PRODUCTION-SECRET"}
	ih := store.HashInputs(sp.StateInputs(inputs))
	rec := store.Record{TraceID: "t1", SpecID: "s", SpecHash: sp.Hash(), Type: "choice", Model: "m1", InputsHash: ih, Inputs: inputs,
		Raw: map[string]float64{"a": 0.9, "b": 0.1}, Top: "a", P: 0.9, Band: "ask", Tainted: true, At: time.Now()}
	if err := st.AppendRecord(rec); err != nil {
		t.Fatal(err)
	}
	l, err := store.LabelFor(&rec, "a", 1, "ui")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AppendLabel(l); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	old := stdout
	stdout = &buf
	defer func() { stdout = old }()
	err = cmdBias([]string{specPath, "--store", storeDir, "--hosted", hosted.URL, "--local", local.URL, "--labeled", "", "--permutations", "1"})
	if n := hostedHits.Load(); n > 0 {
		t.Fatalf("text recorded as tainted was sent to hosted %d times (err=%v)\n%s", n, err, buf.String())
	}
	if err != nil && !strings.Contains(err.Error(), "order") {
		t.Fatalf("bias: %v\n%s", err, buf.String())
	}
}
