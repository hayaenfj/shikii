package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func validateStoreDirectories(root string) error {
	for _, part := range []string{"", "decisions", "wiki", "records", "labels", "sessions", "guards", "handoff"} {
		info, err := os.Lstat(filepath.Join(root, part))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("the project store cannot be a link to a shared location")
		}
	}
	return nil
}

func currentProjectStore() (string, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	return projectStoreAt(cwd)
}

// agentProjectStore is currentProjectStore for the commands an agent records and reads with (work, wiki, handoff, reflect, review, nap):
// a folder shikii init has not prepared (no project.json, as for the hooks and MCP) is no project, and nothing is created in it. A report
// written in a worktree beside the project was saved in a .shikii there, new or holding only the files shared through git, and went
// away with the worktree, while the command said it was written.
func agentProjectStore() (string, string, error) {
	root, scope, err := currentProjectStore()
	if err != nil {
		return "", "", err
	}
	if _, err := os.Lstat(filepath.Join(root, "project.json")); os.IsNotExist(err) || copiedStore(root, scope) {
		return "", "", fmt.Errorf("%q is not in a shikii project: for a worktree run the command in the original project's folder without initializing another wiki; for a new project run shikii init in that project's folder", scope)
	}
	return root, scope, nil
}

// copiedStore reports whether the store came along from a project that is still at its own place: all of .shikii shared through git, in
// a worktree. A moved project's old folder is gone, and a link left there leads to this one.
func copiedStore(root, scope string) bool {
	a, ok := readProjectFile(filepath.Join(root, "project.json"))
	if !ok || a.Scope == "" || a.Scope == scope || sameFolder(a.Scope, scope) {
		return false
	}
	original := filepath.Join(a.Scope, ".shikii")
	if _, err := os.Lstat(filepath.Join(original, "project.json")); err != nil {
		return false
	}
	here, there := storeID(root, false), storeID(original, false)
	return here == "" || there == "" || here == there // another id: another project was made where this one used to be
}

func defaultProjectStore() (string, error) {
	root, _, err := currentProjectStore()
	if err != nil {
		return "", err
	}
	cwd, _ := os.Getwd()
	if filepath.Dir(root) == feedbackScope(cwd) {
		return ".shikii", nil
	}
	return root, nil
}

// Resolve defaults only after reading all flags. Never fall back to a refused store through a relative path.
func resolveStoreFlag(fs *flag.FlagSet) error {
	f := fs.Lookup("store")
	if f == nil {
		return nil
	}
	path := f.Value.String()
	if path == "" { // an empty path is the current folder to every file call: gc --apply --store "" removed records there
		return errors.New("--store is empty: give the project's .shikii folder, or leave --store out")
	}
	if path == ".shikii" {
		var err error
		path, err = defaultProjectStore()
		if err != nil {
			return err
		}
	}
	if err := validateStoreDirectories(path); err != nil {
		return err
	}
	return f.Value.Set(path)
}

// Never write individual conversations or calibrations into a symlinked shared location.
func checkProjectStore(root string, create bool) error {
	for _, part := range []string{"", "decisions", "wiki", "records", "labels", "sessions", "guards", "handoff"} {
		path := filepath.Join(root, part)
		if create {
			if err := os.Mkdir(path, 0o700); err != nil && !os.IsExist(err) {
				return err
			}
		}
		info, err := os.Lstat(path)
		if err != nil {
			if os.IsNotExist(err) && part != "" && !create {
				continue // a store made by an old version (0.6.0 - 0.7.2 have no guards/) also counts as registered. Missing folders are created when used
			}
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("the project's .shikii and store must be regular folders (links to shared locations are not used)")
		}
	}
	return nil
}

// Keep personal conversations out of git add -A. The handling of already-tracked files does not change.
func excludeProjectStore(scope string) error {
	ctx, cancel := context.WithTimeout(context.Background(), hookGitTimeout)
	defer cancel()
	path := ""
	if place, ok := gitPlaceAt(ctx, scope); ok {
		path = place.exclude
	} else {
		if outsideGit(scope) {
			return nil // nothing above is, or can be, a repository: no file to write and no process to start
		}
		// no working tree here, but a bare repository or the inside of .git still has the file: ask for it alone
		var raw []byte
		var err error
		if !eventPlaces.ask(ctx, func(ctx context.Context) bool {
			cmd := exec.CommandContext(ctx, "git", "rev-parse", "--git-path", "info/exclude")
			cmd.Dir = scope
			cmd.WaitDelay = hookGitWaitDelay // as every git question of a hook: a child of git that outlives the time limit must not keep the pipe
			raw, err = cmd.Output()
			return gitAnswered(ctx, err)
		}) || err != nil {
			return nil // outside git, or no time left for a question that got no answer
		}
		path = atFolder(scope, strings.TrimSpace(string(raw)))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return err
	}
	if bytes.Contains(append([]byte("\n"), data...), []byte("\n/.shikii/\n")) {
		return nil
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	_, err = f.WriteString("\n/.shikii/\n")
	return err
}

func prepareHookProject(cwd string) (string, string, error) {
	root, scope, err := projectStoreAt(cwd)
	if err != nil {
		return "", "", err
	}
	active, err := projectActive(root, scope)
	if err != nil {
		return "", "", err
	}
	if !active {
		return "", "", errProjectInactive
	}
	if err := excludeProjectStore(scope); err != nil {
		return "", "", err
	}
	if err := checkProjectStore(root, true); err != nil {
		return "", "", err
	}
	if _, err := seedAgentSpecs(filepath.Join(root, "decisions")); err != nil {
		return "", "", err
	}
	if _, err := seedWiki(filepath.Join(root, "wiki")); err != nil {
		return "", "", err
	}
	if err := registerProject(scope); err != nil {
		return "", "", err
	}
	return root, scope, nil
}
