package main

import (
	"strings"
	"testing"
)

// The "what changes" column of a tune run says "(as is)" for the current wording. The current candidate is a copy of the spec made by
// WithoutContext, so comparing the pointers was never true and the column was empty in the table, in the run's markdown and in its JSON.
func TestDescribeVariantNamesTheCurrentWordingAsIs(t *testing.T) {
	sp := mustLoad(t, writeSpec(t, t.TempDir(), "false"))
	if got := describeVariant(sp, sp.WithoutContext()); got != "(as is)" {
		t.Errorf("the current wording (a copy of the spec) is \"(as is)\", got %q", got)
	}
	if got := describeVariant(sp, sp); got != "(as is)" {
		t.Errorf("the spec itself is \"(as is)\", got %q", got)
	}
	// a negative control: a candidate that changes the question still says what it changes
	changed := sp.WithoutContext()
	changed.Question = "A different question?"
	if got := describeVariant(sp, changed); !strings.Contains(got, "question: A different question?") {
		t.Errorf("a changed question is named, got %q", got)
	}
}
