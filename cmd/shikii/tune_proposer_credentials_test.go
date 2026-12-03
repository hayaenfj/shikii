package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The refusal of a remote proposer for a pii:true spec names the proposer, and the proposer's URL may carry a user and a token.
// The message goes to the terminal, a log and an agent's reply, so it names the URL without them.
func TestTuneRefusalOfARemoteProposerDoesNotRepeatTheURLCredentials(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	model := wordingSensitiveModel(t)
	specPath := writeSpec(t, dir, "true")
	labeledPath := filepath.Join(dir, "rows.json")
	if err := os.WriteFile(labeledPath, []byte(`[{"inputs":{"message":"fix a"},"truth":"change_request"},{"inputs":{"message":"why a"},"truth":"question"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := cmdTune([]string{specPath, "--labeled", labeledPath, "--local", model.URL, "--store", filepath.Join(dir, ".shikii"),
		"--propose", "2", "--proposer", "https://user:s3cret-token@api.example.invalid/v1"})
	if err == nil || !strings.Contains(err.Error(), "pii") {
		t.Fatalf("a pii:true spec must refuse a remote proposer, got %v", err)
	}
	if strings.Contains(err.Error(), "s3cret-token") {
		t.Fatalf("the refusal repeats the proposer URL's credentials: %v", err)
	}
}
