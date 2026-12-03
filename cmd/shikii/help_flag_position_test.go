package main

import (
	"strings"
	"testing"
)

// The help flag asks for help wherever it stands among the arguments, as it does for the commands that read their flags with the flag
// package and for reflect, work and handoff. Each of these commands looked only at a lone argument (or only at the last one), so
// `shikii hash intent.yaml --help` failed with the usage as an error and `shikii guard enable --help x` too.
func TestHelpFlagAsksForHelpWhereverItStands(t *testing.T) {
	t.Chdir(t.TempDir())
	// A run that does not take the help flag may write the settings of the agents: keep every place it could write inside the test.
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, home+"/"+strings.ToLower(name))
	}
	for _, c := range []struct {
		usage string
		args  []string
		run   func([]string) error
	}{
		{"usage: shikii hash", []string{"intent.yaml", "--help"}, cmdHash},
		{"usage: shikii guard", []string{"enable", "--help", "x"}, cmdGuard},
		{"usage: shikii hook variants", []string{"--help", "submit"}, cmdHookVariants},
		{"usage: shikii hook install", []string{"--yes", "--help"}, func(a []string) error { return hookInstall(a, true) }},
		{"usage: shikii hook uninstall", []string{"--yes", "-h"}, func(a []string) error { return hookInstall(a, false) }},
		{"usage: shikii init", []string{"--model", "local", "--help"}, cmdInit},
		{"usage: shikii page", []string{"extra", "--help"}, cmdPage},
		{"usage: shikii update", []string{"extra", "-h"}, cmdUpdate},
	} {
		var out strings.Builder
		old := stdout
		stdout = &out
		err := c.run(c.args)
		stdout = old
		if err != nil || !strings.Contains(out.String(), c.usage) {
			t.Errorf("%s %v: err=%v, standard output %q (want the usage and no error)", c.usage, c.args, err, out.String())
		}
	}
}

// A word that is not a flag stays an ordinary argument: a spec named help is read as a spec, not taken for a request for help.
func TestHashStillReadsAFileNamedHelp(t *testing.T) {
	t.Chdir(t.TempDir())
	var out strings.Builder
	old := stdout
	stdout = &out
	err := cmdHash([]string{"help"})
	stdout = old
	if err == nil || strings.Contains(out.String(), "usage: shikii hash") {
		t.Errorf("hash help must try to read the file help, got err=%v standard output %q", err, out.String())
	}
}

// The event entries of the hook are run by the agent, but a person who types `shikii hook stop --help` gets the usage like for every
// other command; the entry used to ignore --help and wait for the hook's JSON on standard input, so the typed command looked stuck.
func TestHookEventEntriesAnswerHelpWithTheUsage(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, home+"/"+strings.ToLower(name))
	}
	for _, event := range []string{"user-prompt-submit", "stop", "subagent-start", "subagent-stop", "agent-task", "tool-lesson", "session-start"} {
		for _, flagName := range []string{"--help", "-h", "help"} {
			var out strings.Builder
			old := stdout
			stdout = &out
			err := cmdHook([]string{event, flagName})
			stdout = old
			if err != nil || !strings.Contains(out.String(), "usage: shikii hook") {
				t.Errorf("shikii hook %s %s: err=%v, standard output %q (want the usage and no error)", event, flagName, err, out.String())
			}
		}
	}
}
