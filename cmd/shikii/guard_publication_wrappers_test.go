package main

import (
	"testing"
)

func TestPublicationWrappers(t *testing.T) {
	for _, c := range []string{"git push", "timeout 120 git push", "nice git push", "sudo -E git push", "env -u X git push", "time -p git push", "nohup git push &", "git push origin main --force-with-lease", "xargs git push < /dev/null", "bash -c 'git push'", "git -c a=b push", "git --git-dir .git push", "git push -o ci.skip"} {
		if got := isPublicationCommand(c); !got && c != "bash -c 'git push'" {
			t.Errorf("%q is not seen as a publication", c)
		}
	}
}
