package main

import (
	"strings"
	"testing"
)

// guard, page and init take no flags of their own, so `--help` was an unknown argument: they printed their usage as an error and
// ended with a failure code, while the other commands answer `--help` with success. Asking for help prints the usage on standard output.
func TestGuardPageAndInitAnswerHelpWithTheUsage(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	for name, run := range map[string]func([]string) error{
		"guard": cmdGuard, "page": cmdPage, "init": cmdInit, "update": cmdUpdate, "review": cmdReview,
		"hook install":   func(args []string) error { return hookInstall(args, true) },
		"hook uninstall": func(args []string) error { return hookInstall(args, false) },
	} {
		for _, flagName := range []string{"--help", "-h"} {
			var out strings.Builder
			old := stdout
			stdout = &out
			err := run([]string{flagName})
			stdout = old
			if err != nil || !strings.Contains(out.String(), "usage: shikii "+name) {
				t.Errorf("shikii %s %s: err=%v, standard output %q (want the usage and no error)", name, flagName, err, out.String())
			}
		}
	}
}
