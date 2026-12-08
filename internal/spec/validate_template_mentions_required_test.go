package spec

import (
	"strings"
	"testing"
)

// A required input that state.template has no placeholder for is never put in the text the model sees: a misspelled placeholder
// ({{ mesage }}) rendered as that text itself, and the answer was recorded without the input being read. A candidate's template and the context
// already refused this; the template of the spec itself did not.
func TestValidateRefusesARequiredInputThatTheTemplateDoesNotMention(t *testing.T) {
	s := noulSpec()
	s.State.Required = []string{"message"}
	s.State.Template = "{{ mesage }}"
	err := s.Validate()
	if err == nil || !strings.Contains(err.Error(), `state.template: does not mention required input "message"`) {
		t.Fatalf("a template without the required input must be refused naming it, got %v", err)
	}

	// a name that only appears inside another name is not a mention
	s.State.Template = "{{ message2 }} and {{ amessage }}"
	if err := s.Validate(); err == nil {
		t.Fatal("a placeholder of another name is not a mention of the required input")
	}

	// through Load: the misspelled spec is refused when it is read
	path := writeSpecFile(t, strings.Replace(staleCopySpec, `template: "{{ message }}"`, `template: "{{ mesage }}"`, 1))
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), `state.template: does not mention required input "message"`) {
		t.Fatalf("Load must refuse the misspelled template, got %v", err)
	}
}

// Guard: a template that mentions every required input stays valid, with any spacing inside the braces, a name that is not a plain word,
// text around the placeholders, and a spec that has no required input at all.
func TestValidateKeepsATemplateThatMentionsEveryRequiredInput(t *testing.T) {
	for _, tpl := range []string{"{{ a }}", "{{a}}", "{{  a }}", "{{ a}}", "{{\ta\t}}", "Request: {{ a }} / again {{ a }}"} {
		s := noulSpec()
		s.State.Required = []string{"a"}
		s.State.Template = tpl
		if err := s.Validate(); err != nil {
			t.Errorf("template %q mentions the required input: %v", tpl, err)
		}
	}
	two := noulSpec() // two inputs, both mentioned
	if err := two.Validate(); err != nil {
		t.Errorf("both required inputs are mentioned: %v", err)
	}
	none := noulSpec()
	none.State.Required = nil
	none.State.Template = "no placeholder at all"
	if err := none.Validate(); err != nil {
		t.Errorf("a spec with no required input has nothing to mention: %v", err)
	}
	j := noulSpec()
	j.State.Required = []string{"\u30e1\u30c3\u30bb\u30fc\u30b8"}
	j.State.Template = "{{ \u30e1\u30c3\u30bb\u30fc\u30b8 }}"
	if err := j.Validate(); err != nil {
		t.Errorf("a required input with a non-ASCII name: %v", err)
	}
}
