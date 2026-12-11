package main

import (
	"strings"
	"testing"
)

// Settings that are JSON but no object are not called JSONC.
func TestSettingsThatAreNoObjectAreNotCalledJSONC(t *testing.T) {
	for _, b := range []string{`[1,2]`, `"x"`, `3`} {
		_, _, err := readJSONSettings([]byte(b), "k")
		if err == nil || strings.Contains(err.Error(), "JSONC") || !strings.Contains(err.Error(), "not an object") {
			t.Errorf("%s: %v", b, err)
		}
	}
}
