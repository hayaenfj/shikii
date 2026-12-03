package spec

import "testing"

// A placeholder whose name is not a plain ASCII word is filled by Render, so it must also key the inputs hash.
func TestNonASCIIPlaceholderKeysTheInputsHash(t *testing.T) {
	sp := renderSpec("Body: {{ body }}\nFrom: {{ \u9001\u308a\u4e3b }}", "body")
	if err := sp.Validate(); err != nil {
		t.Fatal(err)
	}
	a := map[string]string{"body": "x", "\u9001\u308a\u4e3b": "alice"}
	b := map[string]string{"body": "x", "\u9001\u308a\u4e3b": "bob"}
	sa, _ := sp.Render(a)
	sb, _ := sp.Render(b)
	if sa == sb {
		t.Fatalf("setup: renders should differ")
	}
	if len(sp.StateInputs(a)) != 2 {
		t.Fatalf("state %q and %q differ, but StateInputs keeps only %v: both get one inputs hash", sa, sb, sp.StateInputs(a))
	}
}

// A context step that adds an input with a hyphen or a non-ASCII name is a valid context.
func TestContextWithNonWordInputIsAccepted(t *testing.T) {
	sp := renderSpec("Body: {{ body }}", "body")
	sp.State.Context = "Body: {{ body }}\nBefore: {{ previous-turn }}"
	if err := sp.Validate(); err != nil {
		t.Fatalf("context adds previous-turn, but Validate refuses it: %v", err)
	}
}
