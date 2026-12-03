package spec

import "testing"

// A candidate is checked as the spec it becomes: a blank question or a blank option description is refused in the spec itself,
// so it must be refused in a candidate too (tune would score it and adopt a version that no longer loads).
func TestVariantThatMakesAnInvalidSpecIsRefused(t *testing.T) {
	for name, v := range map[string]Variant{
		"blank question":    {Name: "q", Question: "   "},
		"blank description": {Name: "d", Options: map[string]string{"other": " "}},
	} {
		sp := choiceSpec()
		sp.Variants = []Variant{v}
		if err := sp.WithVariant(v).Validate(); err == nil {
			t.Fatalf("%s: setup: the applied candidate should be invalid", name)
		}
		if err := sp.Validate(); err == nil {
			t.Errorf("%s: Validate accepts a candidate whose wording is not a valid spec", name)
		}
	}
}
