package spec

import (
	"strings"
	"testing"
)

// Render and the inputs hash accept any spacing inside the braces ({{  request }}, {{ request}}), but Validate looked for two exact
// spellings of a required input, so a context or a variant template that Render fills correctly was refused as "does not mention required input".
func TestValidateAcceptsAnySpacingInsideThePlaceholderBraces(t *testing.T) {
	for _, mention := range []string{"{{ a }}", "{{a}}", "{{  a }}", "{{ a}}", "{{a }}", "{{\ta\t}}"} {
		s := noulSpec()
		s.State.Required = []string{"a"}
		s.State.Template = "A: {{ a }}"
		s.State.Context = "Req: " + mention + " Prev: {{ b }}"
		if err := s.Validate(); err != nil {
			t.Errorf("context %q: %v", s.State.Context, err)
		}
		v := noulSpec()
		v.State.Required = []string{"a"}
		v.State.Template = "A: {{ a }}"
		v.Variants = []Variant{{Name: "v1", Template: "Request is " + mention}}
		if err := v.Validate(); err != nil {
			t.Errorf("variant template %q: %v", v.Variants[0].Template, err)
		}
	}
	// still refused when the input is not mentioned at all, or mentioned only inside another name
	s := noulSpec()
	s.State.Required = []string{"a"}
	s.State.Context = "Req: {{ ab }} Prev: {{ b }}"
	if err := s.Validate(); err == nil || !strings.Contains(err.Error(), `"a"`) {
		t.Errorf("a context without the required input must be refused, got %v", err)
	}
	v := noulSpec()
	v.Variants = []Variant{{Name: "v1", Template: "Only {{ a }}"}}
	if err := v.Validate(); err == nil || !strings.Contains(err.Error(), `"b"`) {
		t.Errorf("a variant template without a required input must be refused, got %v", err)
	}
	// a name that is not a plain word (Japanese, hyphen) was accepted in its exact spelling and still is
	j := noulSpec()
	j.State.Required = []string{"\u30e1\u30c3\u30bb\u30fc\u30b8"}
	j.State.Template = "{{ \u30e1\u30c3\u30bb\u30fc\u30b8 }}"
	j.State.Context = "{{ \u30e1\u30c3\u30bb\u30fc\u30b8 }} {{ prev }}"
	if err := j.Validate(); err != nil {
		t.Errorf("a required input with a non-ASCII name: %v", err)
	}
}

// A truth that starts with "!" is a partial label ("not that option"), so store.LabelFor reads "!x" as "not x" and looks for the key "x".
// A choice option whose id starts with "!" could never be recorded as an answer ("truth must be one of [!x y], got !x"), and
// Correct(top "!x", truth "!y") said right. Validate refuses such an id, as it refuses a slash.
func TestValidateRefusesAChoiceOptionIDThatStartsWithABang(t *testing.T) {
	c := &Spec{ID: "c", Type: Choice, Question: "q", State: State{Template: "{{ a }}", Required: []string{"a"}},
		Options:    []Option{{ID: "!x", Description: "X"}, {ID: "y", Description: "Y"}},
		Policy:     Policy{SendTo: []string{"local"}, PII: boolPtr(false)},
		Thresholds: Thresholds{Act: 0.7, Ask: 0.5}, Eval: Eval{MinN: 1}}
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "!x") {
		t.Fatalf("an option id starting with ! must be refused naming it, got %v", err)
	}
	c.Options[0].ID = "x!"
	if err := c.Validate(); err != nil {
		t.Fatalf("a bang elsewhere in the id is an ordinary id: %v", err)
	}
}
