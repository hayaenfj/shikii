package main

import (
	"flag"
	"reflect"
	"testing"
)

// "--" ends the flags: what follows is positional, whatever it looks like. parseMixed read the first word after it and then parsed the
// rest again as flags, so `shikii gc -- spec.yaml --apply` ran gc with --apply (it removed records) instead of reading "--apply" as a path.
func TestParseMixedTreatsEverythingAfterTheTerminatorAsPositional(t *testing.T) {
	newSet := func() (*flag.FlagSet, *bool, *string) {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		apply := fs.Bool("apply", false, "")
		specID := fs.String("spec-id", "", "")
		return fs, apply, specID
	}
	cases := []struct {
		name    string
		args    []string
		pos     []string
		apply   bool
		specID  string
		wantErr bool
	}{
		{"flag after the terminator stays positional", []string{"--", "a", "--apply"}, []string{"a", "--apply"}, false, "", false},
		{"terminator after a word", []string{"a", "--", "--apply"}, []string{"a", "--apply"}, false, "", false},
		{"a flag with a value after the terminator", []string{"a", "--", "b", "--spec-id", "z"}, []string{"a", "b", "--spec-id", "z"}, false, "", false},
		{"flags before the terminator still count", []string{"--apply", "--", "a", "--spec-id"}, []string{"a", "--spec-id"}, true, "", false},
		{"a flag between words counts, as before", []string{"a", "--apply", "b"}, []string{"a", "b"}, true, "", false},
		{"a value that is the terminator is a value", []string{"--spec-id", "--", "x", "--apply"}, []string{"x"}, true, "--", false},
		{"no terminator, flags first", []string{"--spec-id", "q", "a"}, []string{"a"}, false, "q", false},
	}
	for _, c := range cases {
		fs, apply, specID := newSet()
		pos, err := parseMixed(fs, c.args)
		if (err != nil) != c.wantErr || !reflect.DeepEqual(pos, c.pos) || *apply != c.apply || *specID != c.specID {
			t.Errorf("%s: parseMixed(%q) = %q, apply=%v spec-id=%q, err=%v; want %q, apply=%v spec-id=%q", c.name, c.args, pos, *apply, *specID, err, c.pos, c.apply, c.specID)
		}
	}
}
