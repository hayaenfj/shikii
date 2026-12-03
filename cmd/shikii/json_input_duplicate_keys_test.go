package main

import "testing"

func TestDecodeStrictObjectRefusesAKeyTwice(t *testing.T) {
	var req workRequest
	err, _ := decodeStrictObject([]byte(`{"receipt":"A","result":{"changed":"first","remaining":"left over"},"result":{"changed":"second"},"receipt":"B"}`), &req)
	if err == nil {
		t.Errorf("duplicate keys accepted: receipt=%q changed=%q remaining=%q", req.Receipt, req.Result.Changed, req.Result.Remaining)
	}
}
