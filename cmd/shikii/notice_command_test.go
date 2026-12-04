package main

import (
	"errors"
	"testing"
)

// The command a notice names is the running binary's own path, quoted for a shell, taken from executablePath (the fidelity tests swap
// it for a fixed path: a notice that read os.Executable itself carried the length of the test binary's build folder into the bound).
func TestNoticeCommandNamesTheBinaryExecutablePathGivesQuotedForAShell(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	for _, c := range []struct{ path, want string }{
		{"/opt/shikii/bin/shikii", `'/opt/shikii/bin/shikii'`},
		{"/opt/it's here/shikii", `'/opt/it'"'"'s here/shikii'`},
	} {
		executablePath = func() (string, error) { return c.path, nil }
		if got := noticeCommand(); got != c.want {
			t.Errorf("the notice names %q for the binary %q, want %q", got, c.path, c.want)
		}
	}
	executablePath = func() (string, error) { return "", errors.New("no path") }
	if got := noticeCommand(); got != "shikii" {
		t.Errorf("a binary whose path is unknown is named plainly: got %q, want shikii", got)
	}
}

// Whatever the path of the test binary, a fidelity fixture names fidelityBinary in the notice its hook writes: without the swap the
// fidelity tests pass on a machine whose build folder is short and fail on one where it is long (84 characters of path and more), so
// nothing but this test fails on the machine where they pass.
func TestFidelityFixtureNamesAFixedBinaryWhateverThePathOfTheTestBinary(t *testing.T) {
	fidelityFixture(t)
	if got, want := noticeCommand(), "'"+fidelityBinary+"'"; got != want {
		t.Errorf("a fidelity fixture's notice names %s, want %s", got, want)
	}
}
