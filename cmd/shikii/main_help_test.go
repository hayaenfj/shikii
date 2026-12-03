package main

import (
	"os"
	"strings"
	"testing"
)

// Asking for help is not an error: the usage goes to standard output and the command succeeds (a failing exit code made `shikii --help`
// look like a broken install to a script or an agent).
func TestAskingForHelpPrintsTheUsageAndSucceeds(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		var out strings.Builder
		oldArgs, oldOut := os.Args, stdout
		os.Args, stdout = append([]string{"shikii"}, args...), &out
		main() // an exit with a failure code ends the test run here
		os.Args, stdout = oldArgs, oldOut
		if !strings.Contains(out.String(), "usage") {
			t.Errorf("shikii %s printed no usage on standard output: %q", strings.Join(args, " "), out.String())
		}
	}
}
