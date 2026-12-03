package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// The check for a key given twice compared every key with all the earlier ones of its object, so a body at the limit of the HTTP entry
// (1 MiB, about 80,000 short keys) took 6 s in a map of inputs and 12 s with unknown keys of a struct, with one request. The time grows with
// the number of keys, not with its square.
func bigKeyBody(prefix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	for i := 0; b.Len() < (1<<20)-40; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"k` + strconv.Itoa(i) + `":""`)
	}
	b.WriteString("}}")
	return b.String()
}

func TestDuplicateKeyCheckTakesTimeInProportionToTheKeysOfAMap(t *testing.T) {
	var req struct {
		Spec   string            `json:"spec"`
		Inputs map[string]string `json:"inputs"`
	}
	start := time.Now()
	err := decodeObject(strings.NewReader(bigKeyBody(`{"spec":"intent","inputs":{`)), &req)
	if elapsed := time.Since(start); err != nil || len(req.Inputs) < 50000 || elapsed > time.Second {
		t.Fatalf("a 1 MiB body with %d keys took %v to read (err=%v)", len(req.Inputs), elapsed, err)
	}
}

func TestDuplicateKeyCheckTakesTimeInProportionToTheUnknownKeysOfAStruct(t *testing.T) {
	var req struct {
		Spec string `json:"spec"`
	}
	body := bigKeyBody(`{"spec":"intent",`)
	body = body[:len(body)-1]
	start := time.Now()
	err := decodeObject(strings.NewReader(body), &req)
	if elapsed := time.Since(start); err != nil || elapsed > time.Second {
		t.Fatalf("a 1 MiB body of unknown keys took %v to read (err=%v)", elapsed, err)
	}
}

func TestDuplicateKeyCheckStillSeesKeysThatDifferOnlyInCaseInAStruct(t *testing.T) {
	var req struct {
		Spec string `json:"spec"`
	}
	if err := decodeObject(strings.NewReader(`{"spec":"a","SPEC":"b"}`), &req); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatalf("spec and SPEC are one field of a struct and must be refused, got %v", err)
	}
	var m struct {
		Inputs map[string]string `json:"inputs"`
	}
	if err := decodeObject(strings.NewReader(`{"inputs":{"From":"a","from":"b"}}`), &m); err != nil {
		t.Fatalf("keys of a map that differ in case are different keys: %v", err)
	}
	if err := decodeObject(strings.NewReader(`{"inputs":{"a":"1","a":"2"}}`), &m); err == nil {
		t.Fatal("the same key text twice in a map must be refused")
	}
}

// encoding/json fills a field from a key whose letters fold to the field's under Unicode simple folding, not only ASCII case: the long
// s (U+017F) is an s and the Kelvin sign (U+212A) is a k. Two such keys are one field, so they are refused as the same key; folding with
// strings.ToLower alone would call them different keys and the check would pass the body whose earlier value is dropped.
func TestDuplicateKeyCheckFoldsKeysTheWayEncodingJSONDoes(t *testing.T) {
	var req struct {
		Spec string `json:"spec"`
		Kind string `json:"kind"`
	}
	for _, body := range []string{"{\"spec\":\"a\",\"\u017fpec\":\"b\"}", "{\"kind\":\"a\",\"\u212ain\u0064\":\"b\"}"} {
		if err := decodeObject(strings.NewReader(body), &req); err == nil || !strings.Contains(err.Error(), "twice") {
			t.Errorf("%s: two keys that encoding/json reads as one field must be refused, got %v (Spec=%q Kind=%q)", body, err, req.Spec, req.Kind)
		}
	}
}
