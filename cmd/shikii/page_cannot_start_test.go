package main

import (
	"strings"
	"testing"
)

func TestPageThatCannotStartFails(t *testing.T) {
	model := fakeAgentModel(t, func(string) float64 { return .1 })
	hookEnv(t, model)
	repo := gitRepo(t)
	initAt(t, repo)
	hookSpawn = func(agent, logName string, args ...string) int { return 0 } // serve never comes up
	t.Chdir(repo)
	var buf strings.Builder
	old := stdout
	stdout = &buf
	err := cmdPage(nil)
	stdout = old
	if err == nil {
		t.Fatalf("shikii page that could not start the page must fail, got success with %q", strings.TrimSpace(buf.String()))
	}
}
