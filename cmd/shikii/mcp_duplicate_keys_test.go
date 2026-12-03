package main

import (
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/store"
)

// The MCP server reads a tool call's arguments into a map to take the project argument out (and, for shikii_label, to drop the key
// source), then writes them again: a key given twice is written once, with the later value, before the handler that refuses a key
// twice ever sees it. So the refusal did not reach the MCP inputs, although every call that names a project goes this way.
func TestMCPLabelRefusesAKeyGivenTwiceAndWritesNothing(t *testing.T) {
	srv, _, storeDir := newServeFixture(t, "false", map[string]float64{"change_request": 0.6, "question": 0.4, "other": 0})
	_, d := postJSON(t, srv+"/v1/decide", map[string]any{"spec": "intent", "inputs": map[string]string{"message": "fix the typo"}})
	trace := d["trace_id"].(string)
	u, _ := url.Parse(srv)
	h := httputil.NewSingleHostReverseProxy(u)
	code, body, err := callTool(h, "shikii_label", []byte(`{"spec":"intent","trace_id":"`+trace+`","truth":"question","truth":"change_request"}`))
	labeled, _ := (store.Store{Dir: storeDir}).LabeledTraces("intent")
	if err != nil || code != 400 || len(labeled) != 0 || !strings.Contains(string(body), `truth\" twice`) {
		t.Fatalf("shikii_label with the key truth twice must be refused, naming the key: code=%d body=%s labels=%d err=%v", code, strings.TrimSpace(string(body)), len(labeled), err)
	}
}

func TestMCPProjectArgumentRefusesAKeyGivenTwiceInsteadOfKeepingTheLaterValue(t *testing.T) {
	_, _, rest, err := takeProject([]byte(`{"project":"/p","truth":"question","truth":"change_request"}`))
	if err == nil || !strings.Contains(err.Error(), `"truth" twice`) {
		t.Fatalf("a call that names a project and gives a key twice must be refused, got arguments %s and error %v", rest, err)
	}
	if _, named, rest, err := takeProject([]byte(`{"project":"/p","truth":"question"}`)); err != nil || !named || strings.Contains(string(rest), "project") {
		t.Fatalf("a call with each key once keeps working: named=%v rest=%s err=%v", named, rest, err)
	}
}
