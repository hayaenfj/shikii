package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/hayaenfj/shikii/internal/spec"
)

// shikii new with two or more --input names heads each line of the template with the name's first letter in capitals. It cut the name at
// its first byte: an empty name panicked (slice bounds out of range), and a name that starts with a multi-byte letter was cut in the
// middle of it, so the spec was written with a template that is not UTF-8 (yaml stores it as !!binary).
func TestNewWithSeveralInputsKeepsNonASCIINamesAndRefusesAnEmptyOne(t *testing.T) {
	dir := t.TempDir()
	base := func(id string, inputs ...string) []string {
		args := []string{id, "--dir", dir, "--type", "noul", "--question", "Same case?", "--send-to", "local", "--pii", "false"}
		for _, in := range inputs {
			args = append(args, "--input", in)
		}
		return args
	}

	// an empty or blank name is refused (it cannot be filled into a template), whether it is the only one or one of several
	for _, in := range [][]string{{"a", ""}, {"", "a"}, {"  ", "a"}, {""}} {
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("--input %q panicked: %v", in, r)
				}
			}()
			_, err = captureErr(func() error { return cmdNew(base("blank", in...)) })
		}()
		if err == nil || !strings.Contains(err.Error(), "--input") {
			t.Errorf("--input %q must be refused naming --input, got %v", in, err)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "blank.yaml")); statErr == nil {
			t.Errorf("--input %q: a refused spec must not be written", in)
			os.Remove(filepath.Join(dir, "blank.yaml"))
		}
	}

	// a name that starts with a multi-byte letter is kept whole, and an ASCII one is capitalized as before
	if _, err := captureErr(func() error { return cmdNew(base("ja", "\u30e1\u30c3\u30bb\u30fc\u30b8", "body", "\u00e9lan")) }); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "ja.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.Valid(raw) || strings.Contains(string(raw), "!!binary") {
		t.Fatalf("the template must stay text, got:\n%s", raw)
	}
	sp, err := spec.Load(filepath.Join(dir, "ja.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\u30e1\u30c3\u30bb\u30fc\u30b8: {{ \u30e1\u30c3\u30bb\u30fc\u30b8 }}", "Body: {{ body }}", "\u00c9lan: {{ \u00e9lan }}"} {
		if !strings.Contains(sp.State.Template, want) {
			t.Errorf("template lacks %q:\n%s", want, sp.State.Template)
		}
	}
}
