package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chooseProjectModel writes model as the project's own choice into the project.json of store, keeping the rest of the file.
func chooseProjectModel(t *testing.T, store, model string) {
	t.Helper()
	path := filepath.Join(store, "project.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var a projectActivation
	if err := json.Unmarshal(b, &a); err != nil {
		t.Fatal(err)
	}
	a.Model = model
	if b, err = json.Marshal(a); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// What doctor and shikii up say while Jev is used names the key that is actually set, and the way to the local model that works:
// where the project itself chose Jev, SHIKII_MODEL=local changes nothing (the project's choice comes first).
func TestTheJevMessagesNameTheKeySetAndAWayThatWorks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHIKII_MODEL", "")
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "test-key")
	root := modelStore(t, "")
	for name, msg := range map[string]string{
		"doctor":    capture(t, func() error { return cmdDoctor([]string{"--store", root, "--hosted", "", "--local", ""}) }),
		"shikii up": upBlocked(root),
	} {
		if strings.Contains(msg, "TYPESAFE_API_KEY is set") || !strings.Contains(msg, "DECISIONS_API_KEY is set") {
			t.Errorf("%s: only DECISIONS_API_KEY is set, and the message does not say so: %s", name, msg)
		}
	}
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("TYPESAFE_API_KEY", "test-key")
	t.Setenv("SHIKII_MODEL", "local")
	hosted := modelStore(t, "hosted")
	if !usesHosted(hosted) {
		t.Fatal("precondition: the project's choice of Jev comes before SHIKII_MODEL=local")
	}
	for name, msg := range map[string]string{
		"doctor":    capture(t, func() error { return cmdDoctor([]string{"--store", hosted, "--hosted", "", "--local", ""}) }),
		"shikii up": upBlocked(hosted),
	} {
		if !strings.Contains(msg, "shikii init --model local") || strings.Contains(msg, "set SHIKII_MODEL=local") {
			t.Errorf("%s: the project chose Jev, and the message does not point to shikii init --model local alone: %s", name, msg)
		}
	}
}

// shikii up --store .shikii, typed in a folder below the project, means the project of the current folder, as it does for every
// other command (resolveStoreFlag), not a .shikii folder in that subfolder.
func TestUpReadsStoreDotShikiiAsTheProjectOfTheCurrentFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHIKII_MODEL", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("TYPESAFE_API_KEY", "test-key")
	repo := gitRepo(t)
	hookEnv(t, nil, repo)
	chooseProjectModel(t, filepath.Join(repo, ".shikii"), "local")
	sub := filepath.Join(repo, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	if msg := upBlocked(""); msg != "" {
		t.Fatalf("precondition: without --store, the project that chose local starts the model even with a key: %s", msg)
	}
	if msg := upBlocked(".shikii"); msg != "" {
		t.Fatalf("with --store .shikii in a subfolder, shikii up does not follow the project that chose local: %s", msg)
	}
	if out := upReady(".shikii", "m", "k", "http://127.0.0.1:1"); strings.Contains(out, "the hooks do not ask this model") {
		t.Fatalf("with --store .shikii in a subfolder, what shikii up prints when ready does not follow the project: %s", out)
	}
}

// hook install decides whether to start the local model now for the same project as the shikii up it starts (the project of the
// current folder): where that project chose Jev, it starts nothing even with SHIKII_MODEL=local, and says that Jev is used.
func TestHookInstallStartsTheModelForTheProjectTheUpItStartsFollows(t *testing.T) {
	repo := gitRepo(t)
	hookEnv(t, nil, repo)
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("TYPESAFE_API_KEY", "test-key")
	t.Setenv("SHIKII_MODEL", "local")
	oldLook := lookPath
	lookPath = func(string) (string, error) { return "/usr/local/bin/llama-server", nil }
	t.Cleanup(func() { lookPath = oldLook })
	chooseProjectModel(t, filepath.Join(repo, ".shikii"), "hosted")
	t.Chdir(repo)
	if msg := upBlocked(""); msg == "" {
		t.Fatal("precondition: the shikii up started here does not start the model in a project that chose Jev")
	}
	spawned = nil
	out := capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	for _, s := range spawned {
		if strings.HasPrefix(s, "up") {
			t.Fatalf("install started shikii up, which stops at once in this project: %v\n%s", spawned, out)
		}
	}
	if strings.Contains(out, "local model: starting") || !strings.Contains(out, "model: TypeSafe Jev") {
		t.Fatalf("install says what the project here uses (Jev), not that the local model is starting: %s", out)
	}
}

// Without a key shikii up starts the model even in a project that chose Jev, and the note it prints once ready gives the same advice as
// the messages above: SHIKII_MODEL=local does not change that project's choice.
func TestUpReadyNoteGivesAWayThatWorksInAProjectThatChoseJev(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "local")
	hosted := modelStore(t, "hosted")
	if msg := upBlocked(hosted); msg != "" {
		t.Fatalf("precondition: without a key shikii up starts the model: %s", msg)
	}
	out := upReady(hosted, "m", "k", "http://127.0.0.1:1")
	if !strings.Contains(out, "the hooks do not ask this model") || !strings.Contains(out, "shikii init --model local") || strings.Contains(out, "set SHIKII_MODEL=local") {
		t.Fatalf("the project chose Jev: the note says that the hooks do not ask the model and points to shikii init --model local alone: %s", out)
	}
}

// Where the project of the current folder chose local and the machine chose nothing, hook install starts shikii up for that project
// (with its --store), so the up it starts does not fall back to the machine's setting and stop.
func TestHookInstallPassesTheProjectToTheUpItStarts(t *testing.T) {
	repo := gitRepo(t)
	hookEnv(t, nil, repo)
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("SHIKII_MODEL", "")
	oldLook := lookPath
	lookPath = func(string) (string, error) { return "/usr/local/bin/llama-server", nil }
	t.Cleanup(func() { lookPath = oldLook })
	store := filepath.Join(repo, ".shikii")
	chooseProjectModel(t, store, "local")
	t.Chdir(repo)
	spawned = nil
	out := capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	if !strings.Contains(out, "local model: starting") {
		t.Fatalf("precondition: install starts the local model for the project that chose it: %s", out)
	}
	for _, s := range spawned {
		if strings.HasPrefix(s, "up") {
			if got, _ := filepath.EvalSymlinks(strings.TrimPrefix(s, "up --store ")); !strings.HasPrefix(s, "up --store ") || got != mustEvalSymlinks(t, store) {
				t.Fatalf("install started %q, want shikii up --store %s", s, store)
			}
			return
		}
	}
	t.Fatalf("install said it starts the local model and started no shikii up: %v", spawned)
}

func mustEvalSymlinks(t *testing.T, path string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// hook install names the key that is set, as doctor and shikii up do.
func TestHookInstallNamesTheKeySet(t *testing.T) {
	repo := gitRepo(t)
	hookEnv(t, nil, repo)
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "test-key")
	t.Setenv("SHIKII_MODEL", "")
	t.Chdir(repo)
	out := capture(t, func() error { return cmdHook([]string{"install", "--yes"}) })
	if !strings.Contains(out, "model: TypeSafe Jev") || !strings.Contains(out, "DECISIONS_API_KEY") {
		t.Fatalf("install says that Jev is used and names the key that is set (DECISIONS_API_KEY): %s", out)
	}
}
