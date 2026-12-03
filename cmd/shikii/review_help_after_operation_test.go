package main

import (
	"strings"
	"testing"
)

// shikii review query --help answers with the usage like shikii reflect query --help does; the help flag after the operation was
// read as an unknown operation argument and failed.
func TestReviewAnswersHelpAfterItsOperationToo(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	for _, args := range [][]string{{"query", "--help"}, {"submit", "-h"}, {"--help"}} {
		var out strings.Builder
		old := stdout
		stdout = &out
		err := cmdReview(args)
		stdout = old
		if err != nil || !strings.Contains(out.String(), "usage: shikii review") {
			t.Errorf("shikii review %v: err=%v, standard output %q (want the usage and no error)", args, err, out.String())
		}
	}
}
