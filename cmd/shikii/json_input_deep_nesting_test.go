package main

import (
	"runtime"
	"strings"
	"testing"
)

// The check for the same key twice walks the whole body. It must not write the place of every level down at every level: a body
// nested 10,000 deep then holds the square of its depth in paths (5.8 GB for one MCP argument under 1 MiB).
func TestDuplicateKeyCheckDoesNotAllocateTheSquareOfTheDepth(t *testing.T) {
	key := strings.Repeat("k", 20)
	depth := 9990
	data := `{"x":` + strings.Repeat(`{"`+key+`":`, depth-2) + `{}` + strings.Repeat("}", depth-2) + `}`
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	var v struct{}
	err := duplicateKeyError([]byte(data), &v)
	runtime.ReadMemStats(&after)
	if got := (after.TotalAlloc - before.TotalAlloc) >> 20; err != nil || got > 64 {
		t.Errorf("a %d byte body nested %d deep allocated %d MiB to check (err %v)", len(data), depth, got, err)
	}
}

// The empty key is a key: given twice in one object it is refused like any other.
func TestDuplicateKeyCheckRefusesTheEmptyKeyTwice(t *testing.T) {
	var m map[string]any
	if err, _ := decodeStrictObject([]byte(`{"":1,"":2}`), &m); err == nil || !strings.Contains(err.Error(), `key "" twice`) {
		t.Errorf("map: the empty key given twice must be refused, got %v", err)
	}
	var v struct {
		Inputs map[string]string `json:"inputs"`
	}
	if err, _ := decodeStrictObject([]byte(`{"inputs":{"":"a","":"b"}}`), &v); err == nil || !strings.Contains(err.Error(), `key "" twice`) {
		t.Errorf("inputs: the empty key given twice must be refused, got %v", err)
	}
	v.Inputs = nil
	if err, _ := decodeStrictObject([]byte(`{"inputs":{"":"a","b":"c"}}`), &v); err != nil {
		t.Errorf("one empty key is still read: %v", err)
	}
}

// The place of the key is still named in full (objects and array elements) once it is built only when a key is found.
func TestDuplicateKeyCheckStillNamesTheWholePlace(t *testing.T) {
	var v struct {
		List []struct {
			M map[string]any `json:"m"`
		} `json:"list"`
	}
	err := duplicateKeyError([]byte(`{"list":[{"m":{}},{"m":{"a":{"b":[1,{"c":1,"c":2}]}}}]}`), &v)
	if err == nil || !strings.Contains(err.Error(), `"c" twice in list[1].m.a.b[1]`) {
		t.Errorf("place: %v", err)
	}
}

// The same holds for arrays nested one in another: the place is written only when a key is found twice, not at every level.
func TestDuplicateKeyCheckDoesNotAllocateTheSquareOfAnArrayDepth(t *testing.T) {
	depth := 9990
	data := `{"x":` + strings.Repeat(`[`, depth-2) + strings.Repeat(`]`, depth-2) + `}`
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	var v struct{}
	err := duplicateKeyError([]byte(data), &v)
	runtime.ReadMemStats(&after)
	if got := (after.TotalAlloc - before.TotalAlloc) >> 20; err != nil || got > 64 {
		t.Errorf("a %d byte body of arrays nested %d deep allocated %d MiB to check (err %v)", len(data), depth, got, err)
	}
}
