package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/store"
)

func postRawJSON(t *testing.T, url, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestTrailingDataIsRefused(t *testing.T) {
	url, _, storeDir := newServeFixture(t, "false", map[string]float64{"change_request": 0.6, "question": 0.4, "other": 0})
	_, d := postJSON(t, url+"/v1/decide", map[string]any{"spec": "intent", "inputs": map[string]string{"message": "fix the typo"}})
	trace := d["trace_id"].(string)
	code, body := postRawJSON(t, url+"/v1/label", `{"spec":"intent","trace_id":"`+trace+`","truth":"question"} this is not JSON`)
	labeled, _ := (store.Store{Dir: storeDir}).LabeledTraces("intent")
	if code != 400 || len(labeled) != 0 {
		t.Fatalf("a body with data after the object must be refused and write nothing: code=%d body=%s labels=%d", code, strings.TrimSpace(body), len(labeled))
	}
}
