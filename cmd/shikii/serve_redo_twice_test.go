package main

import (
	"testing"
)

func TestRedoTwiceDoesNotDuplicateTheQueue(t *testing.T) {
	url, _, _ := newServeFixture(t, "false", map[string]float64{"change_request": 0.6, "question": 0.4, "other": 0})
	_, d := postJSON(t, url+"/v1/decide", map[string]any{"spec": "intent", "inputs": map[string]string{"message": "fix the typo"}})
	trace := d["trace_id"].(string)
	c1, _ := postJSON(t, url+"/v1/redo", map[string]any{"spec": "intent", "trace_id": trace})
	c2, _ := postJSON(t, url+"/v1/redo", map[string]any{"spec": "intent", "trace_id": trace}) // a second click, or a second tab showing the same item
	var q struct{ Items []map[string]any }
	getJSON(t, url+"/v1/queue?spec=intent", &q)
	if len(q.Items) != 1 {
		t.Fatalf("one text must stay one item in the queue after two redos of the same decision: redo codes %d %d, queue %d items", c1, c2, len(q.Items))
	}
}
