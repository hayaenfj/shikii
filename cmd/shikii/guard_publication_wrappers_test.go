package main

import (
	"testing"
)

// A program that runs the command it is given is not known by name: whatever starts a segment and is not a program that reads its words
// as text, a push inside it is a publication. The documented limit stays: what is inside a quoted shell command is not read.
func TestPublicationWrappers(t *testing.T) {
	for _, c := range []string{
		"git push", "timeout 120 git push", "nice git push", "sudo -E git push", "env -u X git push", "time -p git push", "nohup git push &",
		"git push origin main --force-with-lease", "xargs git push < /dev/null", "git -c a=b push", "git --git-dir .git push", "git push -o ci.skip",
		// wrappers that are not on any list of the known ones
		"doas git push", "flock /tmp/l git push", "arch -arm64 git push", "chronic git push", "unbuffer git push", "watch git push", "builtin git push",
		"eval git push", "ssh-agent git push", "op run -- git push", "dotenv -- git push", "npx git push", "gh release create v1",
		"make && doas gh release create v1",
	} {
		if !isPublicationCommand(c) {
			t.Errorf("%q is not seen as a publication", c)
		}
	}
	// the negative examples of the allow-list: programs that read their words as text, and a quoted shell command (documented as not read)
	for _, c := range []string{"echo git push", "printf '%s\\n' git push", "grep git push notes.md", "man git push", "ls git", "cd git && make", "cat git push.txt", "bash -c 'git push'", "git status", "doas git status"} {
		if isPublicationCommand(c) {
			t.Errorf("%q is seen as a publication", c)
		}
	}
}
