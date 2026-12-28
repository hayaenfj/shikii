package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/hayaenfj/shikii/internal/handoff"
	"github.com/hayaenfj/shikii/internal/store"
	"github.com/tailscale/hujson"

	shikii "github.com/hayaenfj/shikii"
)

// initModelArg reads shikii init's only option, --model hosted|local ("" when it is not given).
func initModelArg(args []string) (string, error) {
	usage := errors.New("usage: shikii init [--model hosted|local] (or shikii --init)")
	switch {
	case len(args) == 0:
		return "", nil
	case len(args) == 1 && strings.HasPrefix(args[0], "--model="):
		args = []string{"--model", strings.TrimPrefix(args[0], "--model=")}
	case len(args) != 2 || args[0] != "--model":
		return "", usage
	}
	if m := validModel(args[1]); m != "" {
		return m, nil
	}
	return "", usage
}

// cmdInit prepares the agent in one go (the base layout and fixed rules decide everything but the model, below):
//  1. .shikii/ at the project root (where it runs), with decisions/ wiki/ records/ labels/ under it (nothing else is added)
//  2. a shikii MCP server entry in .mcp.json (read by Claude Code). If a shikii entry already exists it is left alone (kept even if a person added --proposer etc.). Other entries and keys are kept
//  3. puts the skill (working rules) back at ~/.claude/skills/shikii (every time. Not a place to edit by hand; edit skills/shikii in the repo)
//
// Its one option, --model hosted|local, chooses the model this project's decisions use (kept in project.json; without it the choice
// already made is kept, and a project that never chose follows SHIKII_MODEL).
// Running it again gives the same result and never breaks what a person wrote.
func cmdInit(args []string) error {
	if helpAsked(args, 0) {
		fmt.Fprintln(stdout, "usage: shikii init [--model hosted|local] (or shikii --init)")
		return nil
	}
	model, err := initModelArg(args)
	if err != nil {
		return err
	}
	// init prepares the folder it runs in (the top of its git working tree), also when a folder above it is already a project
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	root, scope, err := projectTopStoreAt(cwd)
	if err != nil {
		return err
	}
	if isSharedPlaceScope(scope) {
		return errors.New("the home folder is not initialized (~/.shikii is the shared store). Run this in a project folder")
	}
	// before anything registers this project: is it the first one on this machine? (the hooks are installed for a first project only)
	// A registration counts even when its folder was renamed or its .shikii removed since: the machine had a project, and its
	// person chose to have no hooks (audit of 0.31.0: the only project moved, or emptied to start over, got the hooks again).
	firstProject := false
	if agent, err := agentHome(); err == nil {
		registrations, _ := store.GlobIn(filepath.Join(agent, "projects"), "*.json")
		firstProject = len(registrations) == 0
	}
	if notice := relinkMovedStore(root, scope, true); strings.HasPrefix(notice, "shikii:") { // a moved folder (0.9.7)
		fmt.Fprintln(stdout, "Reconnected this project at its new path (its wiki and records are kept)")
	} else if notice != "" { // a copy, or a .shikii from elsewhere, the person makes a project of its own
		fmt.Fprintln(stdout, notice)
	}
	version := projectInitVersionNow
	if wipePending(root) { // check before creating the store (once created, it cannot be told apart from a re-initialization in the middle of a wipe)
		version = projectInitVersion(root)
	}
	if err := checkProjectStore(root, true); err != nil {
		return err
	}
	if err := excludeProjectStore(scope); err != nil {
		return err
	}
	for _, d := range []string{"specs", "runs"} {
		if err := os.MkdirAll(filepath.Join(root, "wiki", d), 0700); err != nil {
			return err
		}
	}
	if err := (handoff.Book{Store: root}).Ensure(); err != nil { // the work records folder (0.8.1)
		return err
	}
	fmt.Fprintln(stdout, "Store: .shikii/ (decisions/, wiki/, records/, labels/, handoff/)")
	nSpecs, err := seedAgentSpecs(filepath.Join(root, "decisions"))
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Built-in decisions: prepared %d kinds (%d hook questions, %d wiki questions, %d delivery question and %d tool question; %d new, existing settings kept)\n", len(hookSpecs)+len(wikiSpecs)+len(deliverySpecs)+len(toolSpecs), len(hookSpecs), len(wikiSpecs), len(deliverySpecs), len(toolSpecs), nSpecs)
	// Built-in knowledge: copy the type, pattern and model pages that are missing (tune --propose reads these to make candidates. Pages a person edited are left alone)
	n, err := seedWiki(filepath.Join(root, "wiki"))
	if err != nil {
		return fmt.Errorf("wiki: %w", err)
	}
	if n > 0 {
		fmt.Fprintf(stdout, ".shikii/wiki/: added %d built-in knowledge pages (existing pages kept)\n", n)
	}

	// MCP settings: Claude Code (.mcp.json), OpenCode (mcp in opencode.json), Codex (~/.codex/config.toml). Cursor is not supported from 0.9.2
	// (a .cursor/mcp.json written by an earlier version is left as it is: it is the person's file).
	// If a shikii entry already exists it is left alone (kept even if a person added --proposer etc.). Other entries and keys are kept.
	mcpArgs := codexMCPArgs
	claude := map[string]any{"command": "shikii", "args": mcpArgs}
	for _, f := range []struct {
		path, key string
		entry     map[string]any
		who       string
	}{
		{".mcp.json", "mcpServers", claude, "Claude Code"},
		{"opencode.json", "mcp", map[string]any{"type": "local", "command": append([]string{"shikii"}, mcpArgs...)}, "OpenCode"},
	} {
		did, err := addJSONEntry(filepath.Join(scope, f.path), f.key, "shikii", f.entry)
		var unwritable *personFileError
		if errors.As(err, &unwritable) { // left as it is, like a read-only AGENTS.md; the rest of init goes on (0.9.7 audit A-1, full audit 2-7)
			fmt.Fprintf(stdout, "%s: shikii did not add itself (%v); add the shikii entry by hand to use it from %s\n", f.path, err, f.who)
			continue
		}
		if err != nil {
			return err
		}
		if did {
			fmt.Fprintf(stdout, "%s: added shikii (%s)\n", f.path, f.who)
		} else {
			fmt.Fprintf(stdout, "%s: kept the existing shikii settings (%s)\n", f.path, f.who)
		}
	}
	// AGENTS.md is the person's file: shikii adds nothing (0.9.2) and changes nothing (0.9.7); a section an older version added is only told
	if agentsSectionLeft(filepath.Join(scope, "AGENTS.md")) {
		fmt.Fprintln(stdout, "AGENTS.md: "+agentsSectionNote)
	}
	// Things placed in the home folder (Codex settings, the skill). Skipped where there is no HOME (e.g. CI in a container): the project is already prepared
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(stdout, "No HOME, so the shared Codex settings and the skill are skipped; only the project side is prepared")
		return completeProjectInit(root, scope, version, "", false, model)
	}
	codex := filepath.Join(home, ".codex", "config.toml")
	// Codex reads only this shared registration and starts the server in the folder its daemon started in, so it names no store:
	// each tool call passes its project (0.9.3)
	switch did, err := addCodexServer(codex, codexServerArgs); {
	case errors.As(err, new(*personFileError)): // the rest of init goes on (0.9.7 full audit 2-7)
		fmt.Fprintf(stdout, "%s: shikii did not add itself (%v); add:\n[mcp_servers.shikii]\ncommand = %s\n%s (Codex)\n", filepath.Join("~", ".codex", "config.toml"), err, quotedList([]string{mcpCommand()}), codexServerArgsLine)
	case err != nil:
		return err
	case did:
		fmt.Fprintf(stdout, "%s: added shikii (Codex)\n", filepath.Join("~", ".codex", "config.toml"))
		if mark := codexToolsAllowedMark(); mark != "" {
			_ = os.Remove(mark) // a registration shikii writes anew gets the approval line again
		}
	default:
		if fixed, err := fixCodexServer(codex, codexServerArgs); err != nil {
			return err
		} else if fixed {
			fmt.Fprintf(stdout, "%s: pointed the shikii MCP server shikii wrote at %s with %s (Codex)\n", filepath.Join("~", ".codex", "config.toml"), mcpCommand(), codexServerArgsLine)
		} else if codexServerOlder(codex) {
			fmt.Fprintf(stdout, "%s: %s\n", filepath.Join("~", ".codex", "config.toml"), codexOlderNote())
		} else if codexServerPinsAProject(codex) {
			fmt.Fprintf(stdout, "%s: %s\n", filepath.Join("~", ".codex", "config.toml"), codexPinnedNote)
		} else {
			fmt.Fprintf(stdout, "%s: %s\n", filepath.Join("~", ".codex", "config.toml"), codexServerNote(codex))
		}
	}
	// Codex runs the tools of the server shikii wrote without asking the person each time (codex_tools_allowed.go)
	if err := allowCodexTools(codex); err != nil {
		return err
	}
	// Antigravity (agy) reads one shared mcp_config.json, as Codex reads its config.toml: the same registration (agy.go)
	if agyInstalled(home) {
		switch did, err := addAgyServer(agyMCPPath(home)); {
		case err != nil:
			fmt.Fprintf(stdout, "%s: shikii did not add itself (%v); add under \"mcpServers\": \"shikii\": {\"command\": %q, \"args\": [%s]} (Antigravity agy)\n", filepath.Join("~", ".gemini", "config", "mcp_config.json"), err, mcpCommand(), quotedList(codexServerArgs))
		case did == "added":
			fmt.Fprintf(stdout, "%s: added shikii (Antigravity agy)\n", filepath.Join("~", ".gemini", "config", "mcp_config.json"))
		case did == "fixed":
			fmt.Fprintf(stdout, "%s: pointed shikii at %s (Antigravity agy; it ran shikii by name or a binary that is gone)\n", filepath.Join("~", ".gemini", "config", "mcp_config.json"), mcpCommand())
		}
	}

	// skill: put it back (old files are deleted too), where Claude Code reads it and where Codex and other agents read skills (~/.agents/skills, 0.9.2:
	// without the AGENTS.md section, Codex without hooks found the habits only there)
	for _, rel := range skillDirs {
		rewrote, err := copySkill(filepath.Join(home, rel))
		if err != nil {
			return fmt.Errorf("skill: %w", err)
		}
		if rewrote {
			fmt.Fprintf(stdout, "skill: updated %s\n", filepath.Join("~", rel))
		} else {
			fmt.Fprintf(stdout, "skill: up to date %s\n", filepath.Join("~", rel))
		}
	}
	return completeProjectInit(root, scope, version, home, firstProject, model)
}

// completeProjectInit marks the project as initialized, installs the hooks for the first project on a machine and says what
// happens next. The page and the recording are the hook's work, so they are promised only when an agent has a shikii hook.
//
// A machine with no shikii hook and no project yet belongs to someone new: init installs the hooks as hook install --yes does, so
// one command is enough (before, init said "Ready ... make requests as usual" there and nothing was ever recorded). A machine that
// already has projects and no hooks belongs to someone who uses shikii without them (MCP and the skill only; running init again
// there is how they refresh the skill, and it leaves the hooks disabled): init leaves them out and says which command installs
// them. home is "" where there is no HOME to look in.
func completeProjectInit(root, scope string, version int, home string, firstProject bool, model string) error {
	if err := finishProjectInitModel(root, scope, version, model); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Ready: %s\n", scope)
	switch projectModel(root) {
	case "hosted":
		fmt.Fprintln(stdout, "Model: this project's decisions use TypeSafe's Jev when TYPESAFE_API_KEY is set (shikii init --model local changes it)")
	case "local":
		fmt.Fprintln(stdout, "Model: this project's decisions use the local model, even when TYPESAFE_API_KEY is set (shikii init --model hosted changes it)")
	}
	exe := shellQuote(mcpCommand())
	hooks := home == "" || len(agentsWithShikiiHook(home)) > 0
	if !hooks && firstProject {
		fmt.Fprintf(stdout, "Hooks: none installed and this is the first project on this machine, so shikii installs them now, as %s hook install --yes does (%s hook uninstall --yes removes them, and init does not add them again):\n", exe, exe)
		if err := hookInstall([]string{"--yes"}, true); err != nil {
			if got := agentsWithShikiiHook(home); len(got) > 0 { // the install stopped half-way: say who has the hooks, and go on with them
				fmt.Fprintf(stdout, "Hooks: installed for %s, and the rest failed (%v): requests through the other agents are not recorded. Fix that, then run %s hook install --yes.\n", strings.Join(got, ", "), err, exe)
			} else {
				fmt.Fprintf(stdout, "Hooks: could not be installed (%v), so requests in this project are not recorded and the page does not start. Fix that, then run %s hook install --yes.\n", err, exe)
				fmt.Fprintln(stdout, "Next: after the hooks are installed, make requests in this project as usual. New MCP settings take effect from the next session.")
				fmt.Fprintln(stdout, "To add a business decision, run shikii new <id>. To start the model by hand, run shikii up.")
				return nil
			}
		}
		hooks = len(agentsWithShikiiHook(home)) > 0
	}
	if !hooks {
		var files []string
		for _, target := range hookTargets {
			files = append(files, "~/"+filepath.ToSlash(target.rel))
		}
		files = append(files, displayUnder(home)(opencodePluginDir(home))+"/")
		fmt.Fprintf(stdout, "Hooks: not installed (no shikii hook in %s), so requests in this project are not recorded and the page does not start. This machine already has shikii projects, so init leaves the hooks as they are: see what they add with %s hook install, then install them with %s hook install --yes. OpenCode 1.x has no plugin hooks and uses the MCP server and the skill set up above.\n", strings.Join(files, " or "), exe, exe)
		fmt.Fprintln(stdout, "Next: after the hooks are installed, make requests in this project as usual. New MCP settings take effect from the next session.")
	} else {
		fmt.Fprintln(stdout, "Page: the hook starts it on the agent's first request (on a free port) and opens it in the browser. Get the URL with shikii page")
		fmt.Fprintln(stdout, "Next: make requests in this project as usual. New MCP settings take effect from the next session.")
	}
	fmt.Fprintln(stdout, "To add a business decision, run shikii new <id>. To start the model by hand, run shikii up.")
	return nil
}

// agentsWithShikiiHook lists the agents (hookTargets, and OpenCode's plugin) whose settings hold a shikii hook: one in the form shikii writes, or one a
// person wrote for a shikii event (the request reaches shikii either way). A settings file that is missing or cannot be read
// holds none; one with comments, which shikii only reads, holds the hooks a person added to it by hand.
func agentsWithShikiiHook(home string) []string {
	var with []string
	for _, target := range hookTargets {
		body, err := os.ReadFile(filepath.Join(home, target.rel))
		if err != nil {
			continue
		}
		config, _ := readHookSettings(body)
		if slices.ContainsFunc(commandsOfHookSettings(config), func(command string) bool {
			return isShikiiHook(command) || handWrittenShikiiHook(command)
		}) {
			with = append(with, target.who)
		}
	}
	// OpenCode 2.x has no hook settings: its hook is shikii's own plugin folder (opencode_plugin.go). A person's folder of that name
	// is not one: the plugin there is not shikii's, so nothing reaches shikii through it.
	if home != "" && opencodePluginStateOf(opencodePluginDir(home)) == opencodePluginShikii {
		with = append(with, "OpenCode")
	}
	return with
}

// seedWiki copies the embedded built-in knowledge (shikii.WikiFS) into dst (the project's wiki/). Existing files are left alone. Returns how many were copied.
func seedWiki(dst string) (int, error) {
	n := 0
	err := fs.WalkDir(shikii.WikiFS, "wiki", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, "wiki/")
		if p == "wiki" {
			return nil
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := shikii.WikiFS.ReadFile(p)
		if err != nil {
			return err
		}
		created, err := seedFile(target, b)
		if err != nil {
			return err
		}
		if created {
			n++
		}

		return nil
	})
	return n, err
}

// seedFile publishes only fully written content and keeps existing regular files.
func seedFile(path string, data []byte) (bool, error) {
	checkExisting := func() error {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("the destination for built-in files cannot be a link")
		}
		return nil
	}
	if err := checkExisting(); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	placed, err := store.PlaceOnce(path, data, 0o644) // a temp file linked into place, or renamed into place under a folder lock on a disk without hard links (0.9.10)
	if err != nil {
		return false, err
	}
	if !placed {
		return false, checkExisting()
	}
	return true, nil
}

// addJSONEntry adds a name entry under key (an object) in a JSON settings file. If it already exists, leaves it alone and returns false.
// Numbers are not rounded (UseNumber), & < > are not turned into \u, and it writes via a temp file + rename. Broken JSON is not overwritten. Order changes (JSON objects have no order).
// readJSONSettings reads a person's JSON settings: one JSON object and nothing after it, whose key, when present, is an object. Anything
// else is broken settings, which are never rewritten (a value after the first, or a key holding an array or a string, was dropped by the
// rewrite; 0.9.7 final audit AE-2).
func readJSONSettings(b []byte, key string) (map[string]any, map[string]any, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil, errors.New("check the JSON (broken settings are not overwritten): the file is empty; write {} in it, or remove it")
	}
	cfg := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&cfg); err != nil {
		// OpenCode reads JSONC (comments and trailing commas; hujson reads the same, after a hand-made reader broke twice in audits). A rewrite would drop the comments, so the file is the person's to
		// change (0.9.9); a file that is broken anyway is broken settings (audit of 0.9.9, finding 2)
		if json.Valid(b) { // JSON, but an array, a string, a number or true: no comments, just no object. Left to the person as before
			// (0.46.9 called it JSONC): init and hook install say what to add by hand and go on with the other files
			return nil, nil, &jsoncSettings{personFileError{errors.New("the settings are not an object, so shikii left the file as written")}, nil}
		}
		if jc := commentedSettings(b, key); jc != nil {
			return nil, nil, jc
		}
		return nil, nil, fmt.Errorf("check the JSON (broken settings are not overwritten): %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		if jc := commentedSettings(b, key); jc != nil { // what follows is a comment
			return nil, nil, jc
		}
		return nil, nil, errors.New("check the JSON (broken settings are not overwritten): something follows the settings object")
	}
	if cfg == nil { // a bare null decodes into a nil map (confirmation audit 1)
		return nil, nil, errors.New("check the JSON (broken settings are not overwritten): the settings are not an object")
	}
	if k, twice := duplicateJSONKey(b); twice { // Go keeps the last one and a rewrite drops the person's first text; agents read the last (0.9.9)
		return nil, nil, &personFileError{fmt.Errorf("it has the key %q written twice in one object, which a rewrite would turn into one, so shikii left it as written", k)}
	}
	if !readAsWritten(b, cfg) {
		return nil, nil, errors.New("check the JSON (broken settings are not overwritten): it has text that is not UTF-8 or an unpaired \\u surrogate, which shikii cannot keep as written")
	}
	raw, ok := cfg[key]
	if !ok || raw == nil {
		return cfg, nil, nil
	}
	section, ok := raw.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("check the JSON (broken settings are not overwritten): %q is not an object", key)
	}
	return cfg, section, nil
}

// commentedSettings reads settings that are JSON but for comments and trailing commas; nil when they are anything else.
func commentedSettings(b []byte, key string) *jsoncSettings {
	plain, err := hujson.Standardize(append(bytes.Clone(b), '\n')) // hujson wants a line break after a // comment, also on the last line
	if err != nil || !json.Valid(plain) {
		return nil
	}
	jc := &jsoncSettings{personFileError{errors.New("it has comments (JSONC), which a rewrite would drop, so shikii left it as written")}, nil}
	var c map[string]any
	if json.Unmarshal(plain, &c) == nil {
		jc.section, _ = c[key].(map[string]any)
	}
	return jc
}

// readAsWritten reports whether the decoded settings hold the file's text unchanged. Go's decoder never fails on bytes that are not UTF-8
// or on an unpaired \u surrogate: it reads them as U+FFFD, so a rewrite would replace the person's text (and could merge two keys). Any
// U+FFFD the file did not write itself means the read lost something (confirmation audit 2).
// jsonc is settings with comments that shikii leaves as written; section is what the key holds, read without the comments.
type jsoncSettings struct {
	personFileError
	section map[string]any
}

// Unwrap lets init and uninstall treat it like any file they leave as written (errors.As with *personFileError).
func (j *jsoncSettings) Unwrap() error { return &j.personFileError }

// duplicateJSONKey returns a key written twice in one object of b (valid JSON).
func duplicateJSONKey(b []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(b))
	type frame struct {
		object bool
		keys   map[string]bool
		key    bool // the next string token in this object is a key
	}
	var stack []*frame
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if s, ok := tok.(string); ok && top != nil && top.object && top.key {
			if top.keys[s] {
				return s, true
			}
			top.keys[s] = true
			top.key = false
			continue
		}
		switch tok {
		case json.Delim('{'):
			stack = append(stack, &frame{object: true, keys: map[string]bool{}, key: true})
			continue
		case json.Delim('['):
			stack = append(stack, &frame{})
			continue
		case json.Delim('}'), json.Delim(']'):
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 && stack[len(stack)-1].object {
			stack[len(stack)-1].key = true // a value ended: a key comes next
		}
	}
}

func readAsWritten(b []byte, v any) bool {
	if !utf8.Valid(b) {
		return false
	}
	if bytes.Contains(b, []byte("\uFFFD")) || bytes.Contains(bytes.ToLower(b), []byte(`\ufffd`)) {
		return true // the file writes U+FFFD itself; an unpaired surrogate next to it is not told apart
	}
	var has func(any) bool
	has = func(v any) bool {
		switch x := v.(type) {
		case string:
			return strings.ContainsRune(x, utf8.RuneError)
		case []any:
			for _, e := range x {
				if has(e) {
					return true
				}
			}
		case map[string]any:
			for k, e := range x {
				if strings.ContainsRune(k, utf8.RuneError) || has(e) {
					return true
				}
			}
		}
		return false
	}
	return !has(v)
}

func addJSONEntry(path, key, name string, entry map[string]any) (bool, error) {
	cfg := map[string]any{}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("%s: %w (init does not replace a file it cannot read)", path, err)
	}
	var section map[string]any
	if err == nil {
		if cfg, section, err = readJSONSettings(b, key); err != nil {
			if jc := (*jsoncSettings)(nil); errors.As(err, &jc) && jc.section != nil && jc.section[name] != nil {
				return false, nil // the person added it by hand to a file with comments, as init told them (audit of 0.9.9, finding 3)
			}
			return false, fmt.Errorf("%s: %w", path, err)
		}
	}
	if section == nil {
		section = map[string]any{}
	}
	if _, exists := section[name]; exists {
		return false, nil
	}
	section[name] = entry
	cfg[key] = section
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		return false, err
	}
	return true, writePersonFile(path, buf.Bytes(), 0o644)
}

// codexMCPArgs are the MCP server arguments init writes for Claude Code and OpenCode (per-project files, started in the project),
// and the form 0.9.1 and 0.9.2 wrote for Codex (codexServerOlder).
var codexMCPArgs = []string{"mcp", "--store", ".shikii", "--local", "http://127.0.0.1:8080"}

// codexServerArgs are the arguments of Codex's shared registration (0.9.3): no store, because Codex reads only ~/.codex/config.toml and starts the
// server in the folder its daemon started in; each tool call names its project with project.
// It keeps --local like every other registration and the hook: that is the URL of the local model where it is chosen (SHIKII_MODEL=local or the project's setting) or stands beside a key; alone it names no model (0.48.0).
var codexServerArgs = []string{"mcp", "--local", hookLocalURL}

// codexServerArgsLine is that registration's args line, as written and as told to the person.
var codexServerArgsLine = "args = [" + quotedList(codexServerArgs) + "]"

// mcpCommand is the command written for the MCP server: this binary's own path, like the hooks (executablePath, which is os.Executable: not resolved through
// symlinks, so a package manager's link keeps working after an upgrade). The PATH lookup is only a fallback.
func mcpCommand() string {
	if exe, err := executablePath(); err == nil {
		return exe
	}
	if p, err := exec.LookPath("shikii"); err == nil {
		return p
	}
	return "shikii"
}

// fixCodexServer points Codex's [mcp_servers.shikii] at this binary while the block is still exactly the current form shikii writes (its
// three lines) and its command is the bare name or a path that no longer exists. A block a person edited, an older version's form (told by
// codexServerOlder, 0.9.7), the current form on another existing binary, or more than one shikii block is left alone.
func fixCodexServer(path string, args []string) (bool, error) {
	// a config.toml kept elsewhere through a link (dotfiles): write the file it points at, so the link stays a link
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	fixed, ok := codexServerFixed(b, args, mcpCommand())
	if !ok {
		return false, nil
	}
	if err := writePersonFile(path, fixed, 0o644); err != nil {
		if errors.Is(err, errPersonFileReadOnly) {
			return false, nil // the person made it read-only: do not replace it
		}
		return false, err
	}
	return true, nil
}

// codexServerFixed is config.toml's text b with the shikii block pointed at command, when fixCodexServer rewrites it; ok is false when
// it leaves the block alone. doctor uses it to name a fix that works for the block as it is.
func codexServerFixed(b []byte, args []string, command string) ([]byte, bool) {
	text := string(b)
	if strings.Count(text, "[mcp_servers.shikii]") != 1 {
		return nil, false
	}
	head := "[mcp_servers.shikii]\ncommand = "
	i := strings.Index(text, head)
	if i < 0 {
		return nil, false
	}
	rest := text[i+len(head):]
	line, after, ok := strings.Cut(rest, "\n")
	if !ok {
		return nil, false
	}
	cmd, err := strconv.Unquote(line)
	if err != nil {
		return nil, false
	}
	argsLine, _, ok := strings.Cut(after, "\n")
	if !ok {
		return nil, false
	}
	if argsLine != "args = ["+quotedList(args)+"]" {
		return nil, false // args a person changed, or an older version's form (codexServerOlder; only told, 0.9.7)
	}
	end := i + len(head) + len(line) + 1 + len(argsLine) + 1
	want := map[string]any{"command": command, "args": stringsAsTOML(args)}
	if strings.HasPrefix(text[end:], codexToolsAllowedLine+"\n") { // the line shikii adds after its three (codex_tools_allowed.go)
		end += len(codexToolsAllowedLine) + 1
		want["default_tools_approval_mode"] = "approve"
	}
	if next := text[end:]; next != "" && !strings.HasPrefix(next, "\n") && !strings.HasPrefix(next, "[") {
		return nil, false // a line a person added to the block
	}
	switch {
	case cmd == "shikii":
	case !filepath.IsAbs(cmd):
		return nil, false
	case fileExists(cmd):
		return nil, false // the current form on another binary someone chose
	}
	if command == cmd {
		return nil, false
	}
	fixed := text[:i] + head + quotedList([]string{command}) + text[i+len(head)+len(line):]
	if !codexEditKeepsTheRest(b, []byte(fixed), want) {
		return nil, false // the text edit would change something else Codex reads: leave it
	}
	return []byte(fixed), true
}

// codexPinnedNote tells a person whose hand-edited Codex block names one project's store what that does and what to write instead.
var codexPinnedNote = "the shikii MCP server was edited by hand, so it was left as it is. It names one project's store (--store with an absolute path), so every Codex session uses that one project. To let each session use its own project, set " + codexServerArgsLine + ": the agent then passes its working folder as project on each call (Codex)"

func quotedList(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = strconv.Quote(a)
	}
	return strings.Join(quoted, ", ")
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

const agentsMarker = "<!-- shikii -->"

// agentsSectionLeft reports whether AGENTS.md still has the section shikii 0.9.1 and earlier added: a marker-only line followed by the
// heading "## shikii (" or "## shikii(". shikii no longer writes or edits AGENTS.md (0.9.7): init and the update only tell the person.
func agentsSectionLeft(path string) bool {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	for i := 0; i+1 < len(lines); i++ {
		if lines[i] == agentsMarker && (strings.HasPrefix(lines[i+1], "## shikii (") || strings.HasPrefix(lines[i+1], "## shikii(")) {
			return true
		}
	}
	return false
}

// agentsSectionNote tells the person how to remove that section.
const agentsSectionNote = "an older shikii added a section between two " + agentsMarker + " lines; shikii no longer reads or changes AGENTS.md. Remove that part by hand, from the " + agentsMarker + " line above \"## shikii\" to the next " + agentsMarker + " line (the rest of the file is yours)"

// skillDirs are where the skill is put, relative to the home folder: Claude Code's, and the shared one Codex and other agents read.
var skillDirs = []string{filepath.Join(".claude", "skills", "shikii"), filepath.Join(".agents", "skills", "shikii")}

// The modes copySkill asks for (before the umask). skillMatchesEmbedded compares what is on disk with these less one umask.
const (
	skillDirPerm  fs.FileMode = 0o755
	skillFilePerm fs.FileMode = 0o644
)

// whileCopyingSkill runs right after copySkill takes the lock, before it compares with or deletes the old skill; a test checks the lock is held there.
var whileCopyingSkill = func() {}

// sameSkillMode reports whether a folder or file of the skill has the mode a fresh copy would get. On Linux a folder made inside a
// setgid folder is setgid too, so a fresh copy carries that bit as well; it says which group new files get, not who can read the
// skill, so it is not compared (comparing it would rewrite the skill on every init there).
func sameSkillMode(got, want fs.FileMode) bool {
	if got.IsDir() {
		got &^= fs.ModeSetgid
	}
	return got == want
}

// skillMatchesEmbedded reports whether dst is already exactly the embedded skills/shikii, so copySkill can leave it alone.
// Rewriting an identical skill would delete it first, and an agent that starts in that window finds no SKILL.md. A leftover reference
// that is not in the embedded skill must still go, so the two have to match in everything:
//   - dst and every folder in it is a real folder (not a link), and every file is a regular file (not a link or anything else);
//   - the set of files and folders is the same: nothing extra, nothing missing;
//   - every file has the same bytes;
//   - the modes fit one umask u: every file is 0644 &^ u and every folder is 0755 &^ u, with u being what 0755 lost in dst itself
//     (a folder shows the execute bits of u, which a file cannot). u has only bits that 0644 or 0755 can lose, so a file with a bit
//     that no umask leaves (0664) or a mix of two umasks (one file of 0600 among files of 0644) does not fit, and the skill is
//     put back as a new write would make it.
//
// Why the umask is read off the skill and not asked of the system or tried on the disk: it cannot be read without being changed
// (syscall.Umask sets the new value for every goroutine of the process, so the product never calls it), and making a file and a folder
// next to the skill to see their modes writes into a person's home folder: it fails where that folder is read-only (init stopped
// there) and leaves what it made when the process is killed. So nothing is made here. A skill that an earlier init wrote under
// another umask (077, then 022) also fits one umask, so it stays as it is.
//
// Any read or compare error also says "differs": the skill is then rewritten, what copySkill always did, so a doubt is never settled
// in favor of leaving the skill alone.
func skillMatchesEmbedded(dst string) bool {
	top, err := os.Lstat(dst)
	if err != nil || !top.IsDir() {
		return false
	}
	u := skillDirPerm &^ top.Mode().Perm()
	fileMode, dirMode := skillFilePerm&^u, fs.ModeDir|skillDirPerm&^u
	type entry struct {
		mode fs.FileMode
		data []byte
	}
	want := map[string]entry{}
	err = fs.WalkDir(shikii.SkillFS, "skills/shikii", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("skills/shikii", p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			want[rel] = entry{mode: dirMode}
			return nil
		}
		b, err := shikii.SkillFS.ReadFile(p)
		if err != nil {
			return err
		}
		want[rel] = entry{mode: fileMode, data: b}
		return nil
	})
	if err != nil {
		return false
	}
	differs := errors.New("the skill differs")
	seen := 0
	// filepath.WalkDir does not follow links: a link shows up with its own (link) mode and is not read through.
	err = filepath.WalkDir(dst, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dst, p)
		if err != nil {
			return err
		}
		w, ok := want[rel]
		if !ok {
			return differs // not in the embedded skill
		}
		info, err := d.Info() // Lstat: the entry itself, not what a link points at
		if err != nil {
			return err
		}
		if !sameSkillMode(info.Mode(), w.mode) {
			return differs
		}
		seen++
		if w.mode.IsDir() {
			return nil
		}
		if info.Size() != int64(len(w.data)) {
			return differs
		}
		got, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, w.data) {
			return differs
		}
		return nil
	})
	// each path visited above is one of want's, once, so seen == len(want) means nothing in want is missing
	return err == nil && seen == len(want)
}

// copySkill puts the embedded skills/shikii back at dst. A skill that is already exactly the embedded one is left alone; anything else
// is deleted and written again, so stale references do not mix in. rewrote says which: true when the skill was written (it was
// missing or different), false when it was left as it was. Only the result of a call without an error is meant by it.
//
// Two shikii --init at once (two projects, one HOME) rewrite the same folder, so the copy holds a lock next to it (audit 0.9.2 English, medium 6:
// without it, a copy failed with "directory not empty" or left the skill without SKILL.md).
func copySkill(dst string) (rewrote bool, err error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(dst), ".shikii-skill.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		// A folder of skills that takes no new file (handed out read-only, from a copy of someone's dotfiles) has no lock yet. Nobody can
		// rewrite a skill in it either, so the skill is compared without the lock: the same skill is left as it is, and any other one
		// still fails here, as before.
		if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
			if skillMatchesEmbedded(dst) {
				return false, nil
			}
		}
		return false, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return false, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	whileCopyingSkill()
	if skillMatchesEmbedded(dst) {
		return false, nil
	}
	if err := os.RemoveAll(dst); err != nil {
		return true, err
	}
	return true, fs.WalkDir(shikii.SkillFS, "skills/shikii", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("skills/shikii", p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, skillDirPerm)
		}
		b, err := shikii.SkillFS.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, skillFilePerm)
	})
}
