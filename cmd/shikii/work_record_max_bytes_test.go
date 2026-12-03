package main

import "testing"

func TestRecordRefusesMaxBytesThatItNeverApplies(t *testing.T) {
	b := lockTestBook(t)
	r := lockTestPrepare(t, b)
	_, err := runWork(b.Root, b.Scope, "record", workRequest{Receipt: r, MaxBytes: -5, Observations: []workObservation{{Kind: "test", Title: "t", Content: "c"}}})
	if err == nil {
		t.Error("record accepted max_bytes -5, a bound it never applies and prepare refuses")
	}
}
