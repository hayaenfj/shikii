package shikii

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The Action builds the ref it is given: a branch, a tag or a commit (its description of version). The build step's own script is run,
// against a repository of this test instead of GitHub's, with a go that only tells which commit it was asked to build.
func TestTheActionBuildsABranchATagAndACommit(t *testing.T) {
	data, err := os.ReadFile("action.yml")
	if err != nil {
		t.Fatal(err)
	}
	var action struct {
		Runs struct {
			Steps []struct {
				Name string            `yaml:"name"`
				Run  string            `yaml:"run"`
				Env  map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatal(err)
	}
	const url = "https://github.com/hayaenfj/shikii"
	script, env := "", map[string]string{}
	for _, s := range action.Runs.Steps {
		if s.Name == "build shikii" {
			script, env = s.Run, s.Env
		}
	}
	if !strings.Contains(script, url) {
		t.Fatalf("the build step does not fetch %s:\n%s", url, script)
	}
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "first")
	first := git("rev-parse", "HEAD")
	git("tag", "v0.0.1")
	git("commit", "-q", "--allow-empty", "-m", "second")
	second := git("rev-parse", "HEAD")
	git("commit", "-q", "--allow-empty", "-m", "third")
	third := git("rev-parse", "HEAD")
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\ngit rev-parse HEAD > \"$RUNNER_TEMP/built\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ version, want string }{{"main", third}, {"v0.0.1", first}, {second, second}} {
		fill := strings.NewReplacer("${{ inputs.version }}", c.version, url, "file://"+repo).Replace
		cmd := exec.Command("bash", "-c", fill(script))
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "RUNNER_TEMP="+dir)
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+fill(v))
		}
		built := filepath.Join(dir, "built")
		_ = os.Remove(built)
		out, err := cmd.CombinedOutput()
		got, _ := os.ReadFile(built)
		if err != nil || strings.TrimSpace(string(got)) != c.want {
			t.Errorf("version %s: built %q, want %s: %v\n%s", c.version, got, c.want, err, out)
		}
	}
}
