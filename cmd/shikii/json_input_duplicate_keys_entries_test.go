package main

import (
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/store"
)

type duplicateProbe struct {
	Receipt string `json:"receipt"`
	Result  *struct {
		Changed   string `json:"changed"`
		Remaining string `json:"remaining"`
	} `json:"result"`
	Inputs map[string]string `json:"inputs"`
}

// The HTTP and MCP entries read their bodies with decodeObject, and a key sent twice was not refused there: the later value was kept
// without a word, as in the work record before it was refused (3c5370a9).
func TestDecodeObjectRefusesAKeyTwice(t *testing.T) {
	var got duplicateProbe
	err := decodeObject(strings.NewReader(`{"receipt":"A","receipt":"B"}`), &got)
	if err == nil {
		t.Fatalf("the key receipt twice was accepted: receipt=%q", got.Receipt)
	}
}

func TestLabelEntryRefusesAKeyTwiceAndWritesNothing(t *testing.T) {
	url, _, storeDir := newServeFixture(t, "false", map[string]float64{"change_request": 0.6, "question": 0.4, "other": 0})
	_, d := postJSON(t, url+"/v1/decide", map[string]any{"spec": "intent", "inputs": map[string]string{"message": "fix the typo"}})
	trace := d["trace_id"].(string)
	code, body := postRawJSON(t, url+"/v1/label", `{"spec":"intent","trace_id":"`+trace+`","truth":"question","truth":"change_request"}`)
	labeled, _ := (store.Store{Dir: storeDir}).LabeledTraces("intent")
	if code != 400 || len(labeled) != 0 {
		t.Fatalf("a label body with the key truth twice must be refused and write nothing: code=%d body=%s labels=%d", code, strings.TrimSpace(body), len(labeled))
	}
}

// encoding/json matches the name of a field of a struct without regard to case, so `result` and `RESULT` fill the same field and mix the
// way a key written twice does. A map keeps keys that differ in case apart, so those stay allowed.
func TestKeysThatDifferOnlyInCaseAreTheSameFieldOfAStruct(t *testing.T) {
	for name, body := range map[string]string{
		"top":    `{"receipt":"A","Receipt":"B"}`,
		"nested": `{"result":{"changed":"first","remaining":"left"},"RESULT":{"changed":"second"}}`,
		"inside": `{"result":{"changed":"first","Changed":"second"}}`,
	} {
		var strict, plain duplicateProbe
		if err, _ := decodeStrictObject([]byte(body), &strict); err == nil {
			t.Errorf("%s: decodeStrictObject accepted keys that fill the same field: %s", name, body)
		}
		if err := decodeObject(strings.NewReader(body), &plain); err == nil {
			t.Errorf("%s: decodeObject accepted keys that fill the same field: %s", name, body)
		}
	}
	var ok duplicateProbe
	if err, _ := decodeStrictObject([]byte(`{"receipt":"A","inputs":{"From":"x","from":"y"}}`), &ok); err != nil {
		t.Errorf("keys of a map that differ in case are different keys, refused: %v", err)
	}
	if err := decodeObject(strings.NewReader(`{"receipt":"A","inputs":{"From":"x","from":"y"}}`), &ok); err != nil {
		t.Errorf("keys of a map that differ in case are different keys, refused by decodeObject: %v", err)
	}
}
