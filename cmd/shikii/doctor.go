package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hayaenfj/shikii/internal/store"

	"github.com/hayaenfj/shikii/internal/systemone"
)

func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	specsDir := fs.String("specs", "", "spec folder (default <store>/decisions)")
	storeDir := fs.String("store", ".shikii", "where records are stored")
	local := fs.String("local", "http://127.0.0.1:8080", "URL of the local model")
	hosted := fs.String("hosted", "https://api.typesafe.ai", "hosted URL (empty to skip)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := noArguments(fs, "doctor"); err != nil {
		return err
	}
	if err := resolveStoreFlag(fs); err != nil {
		return err
	}
	// 1. tools (the local model's tools are not something missing where no decision model is named, nor while Jev is used: shikii up
	// does not start the local model then)
	named := asksModel(*storeDir)
	tool := func(name, found, fix string) {
		switch {
		case found != "":
			fmt.Fprintf(stdout, "ok   %s: %s\n", name, found)
		case !named:
			fmt.Fprintf(stdout, "ok   %s: not installed (not needed: no decision model is named)\n", name)
		case usesHosted(*storeDir):
			fmt.Fprintf(stdout, "ok   %s: not installed (not needed while Jev is used)\n", name)
		default:
			fmt.Fprintf(stdout, "MISSING %s: %s\n", name, fix)
		}
	}
	llama, _ := exec.LookPath("llama-server")
	tool("llama-server", llama, "not in PATH → brew install llama.cpp")
	readout, _ := findReadout()
	tool("shikii-readout", readout, "not found → install again with the one line in the README (it puts it in ~/.local/bin; make install from a source checkout)")
	if home, err := os.UserHomeDir(); err == nil {
		for _, line := range registeredBinaryLines(home, mcpCommand()) {
			fmt.Fprintln(stdout, line)
		}
		for _, line := range codexTrustLines(home) {
			fmt.Fprintln(stdout, line)
		}
	}
	// 2. the local model (with a key Jev is used, so a missing one is not treated as lacking)
	if usesHosted(*storeDir) {
		fmt.Fprintf(stdout, "ok   model: TypeSafe Jev (%s is set, so the local model is not started. To use it, %s)\n", hostedKeyName(), useLocalAdvice(*storeDir))
	} else if !named {
		fmt.Fprintf(stdout, "ok   decision model: none named (%s). The wiki, the lessons, the work records and the guards work without one\n", noModelNamed(*storeDir))
	}
	if *local != "" {
		pr := probe(*local)
		shownLocal := systemone.RedactURL(*local) // never the credentials in the URL
		switch {
		case !pr.up && usesHosted(*storeDir):
			fmt.Fprintf(stdout, "ok   local model at %s: not running (not needed while Jev is used)\n", shownLocal)
		case !pr.up && !named:
			fmt.Fprintf(stdout, "ok   local model at %s: not running (not needed: no decision model is named)\n", shownLocal)
		case !pr.up:
			fmt.Fprintf(stdout, "MISSING local model at %s: unreachable → shikii up   (starts %s behind shikii-readout; or shikii up --gguf <file> for any GGUF)\n", shownLocal, defaultModel)
		case pr.decisionModel:
			fmt.Fprintf(stdout, "ok   local model at %s: %s (decision model)\n", shownLocal, pr.model)
		default:
			fmt.Fprintf(stdout, "WARN local model at %s: %s is a plain chat model → put shikii-readout in front (shikii up does this)\n", shownLocal, pr.model)
		}
	}
	// 3. hosted
	if key := hostedKey(); *hosted != "" && key == "" && !named {
		// no model is named: the hosted service is not used, so it is not asked whether it is there
		fmt.Fprintf(stdout, "ok   hosted %s: no key in DECISIONS_API_KEY / TYPESAFE_API_KEY (not used)\n", systemone.RedactURL(*hosted))
	} else if *hosted != "" {
		shownHosted := systemone.RedactURL(*hosted)
		c := &http.Client{Timeout: 4 * time.Second}
		_, herr := c.Get(strings.TrimRight(*hosted, "/") + "/")
		switch {
		case herr != nil:
			fmt.Fprintf(stdout, "WARN hosted %s: unreachable (%v)\n", shownHosted, systemone.ScrubError(herr, *hosted))
		case key == "":
			fmt.Fprintf(stdout, "WARN hosted %s: reachable, but no key in DECISIONS_API_KEY / TYPESAFE_API_KEY (hosted will not be used)\n", shownHosted)
		default:
			fmt.Fprintf(stdout, "ok   hosted %s: reachable, key present\n", shownHosted)
		}
	}
	// 4. spec and store
	if *specsDir == "" {
		*specsDir = specsDirOf(*storeDir)
	}
	specs, err := loadSpecs(*specsDir)
	if err != nil {
		fmt.Fprintf(stdout, "MISSING specs in %s: %v → shikii new <id>\n", *specsDir, err)
	} else {
		fmt.Fprintf(stdout, "ok   %d spec(s) in %s\n", len(specs), *specsDir)
		st := store.Store{Dir: *storeDir}
		for _, sp := range specs {
			n, labs, _ := st.Counts(sp.ID)
			state := fmt.Sprintf("%d records, %d truths", n, len(labs))
			if hasLine(sp) { // a line always names the model it was fitted for, so asking for the model "" found none
				state += ", calibrated"
			}
			fmt.Fprintf(stdout, "     %-24s %s (pii=%v, send_to=%v)\n", sp.ID, state, sp.PIISensitive(), sp.Policy.SendTo)
		}
	}
	if fi, err := os.Stat(*storeDir); err != nil {
		fmt.Fprintf(stdout, "note store %s does not exist yet (created on first decision)\n", *storeDir)
	} else if !fi.IsDir() {
		fmt.Fprintf(stdout, "MISSING store %s is not a directory\n", *storeDir)
	} else {
		fmt.Fprintf(stdout, "ok   store %s\n", *storeDir)
	}
	return nil
}

// registeredBinaryLines says, for the hooks (hookTargets), OpenCode's plugin (the binary written into its index.ts, when the plugin folder
// is shikii's) and Codex's MCP registration (~/.codex/config.toml), which shikii binary they run, and when that binary is gone (a Go version manager removed its per-version folder, or the binary was moved), how to point them
// at one that exists: hook install --yes rewrites the hooks, the plugin and the Codex block shikii wrote, to the binary that runs it.
// Only the hooks in a form shikii writes are checked (hookBinary: nothing is read as a shell would). A folder or a file without
// permission to run is not ok, and a settings file that cannot be read is named, not skipped. A shikii hook a person wrote another way
// (handWrittenShikiiHook) gets one note with its command: doctor did not check it, and hook install leaves it next to shikii's own.
// A Codex block that hook install leaves alone (a person edited it, or an older version's form) gets the hand edit as its fix.
func registeredBinaryLines(home, exe string) []string {
	fix := "run " + shellQuote(exe) + " hook install --yes to point them at this shikii, or install again with the one line in the README (it puts shikii in ~/.local/bin)"
	var lines []string
	report := func(where, shown, fix string) {
		switch exists, runs := hookBinaryRuns(shown); {
		case runs:
			lines = append(lines, fmt.Sprintf("ok   %s: %s", where, shown))
		case exists:
			lines = append(lines, fmt.Sprintf("MISSING %s: they run %s, which cannot run (a folder, or a file without permission to run) → %s", where, shown, fix))
		default:
			lines = append(lines, fmt.Sprintf("MISSING %s: they run %s, which does not exist → %s", where, shown, fix))
		}
	}
	for _, target := range hookTargets {
		where, fix := "hooks in ~/"+filepath.ToSlash(target.rel), fix
		handNote := "hook install --yes leaves it as it is and adds shikii's own hook, so you may have two: remove yours if so"
		body, err := os.ReadFile(filepath.Join(home, target.rel))
		if os.IsNotExist(err) {
			continue
		}
		var config map[string]any
		if err == nil && strings.TrimSpace(string(body)) != "" { // an empty file is the same as {} (as editHooks reads it)
			err = json.NewDecoder(strings.NewReader(string(body))).Decode(&config)
			if !json.Valid(body) {
				if commented, ok := readHookSettings(body); ok { // comments: shikii leaves the file as written, and reads its hooks
					config, err = commented, nil
					handNote = "hook install --yes changes nothing in this file, which has comments"
					fix = "change them by hand: the file has comments, so shikii does not rewrite it; " + shellQuote(exe) + " hook install --yes shows the hooks to write there"
				}
			}
		}
		if err != nil {
			lines = append(lines, fmt.Sprintf("WARN %s: cannot read it (%v) → fix it by hand; hook install --yes does not rewrite it", where, err))
			continue
		}
		var bins, relative, hand []string
		seen := map[string]bool{}
		for _, command := range commandsOfHookSettings(config) {
			bin, _ := hookBinary(command)
			switch {
			case isShikiiHook(command) && (filepath.IsAbs(bin) || !strings.Contains(bin, "/")):
				if !seen[bin] {
					seen[bin] = true
					bins = append(bins, bin)
				}
			case isShikiiHook(command): // ~/… or another relative path: the shell decides what it runs, and install rewrites it
				if !seen[command] {
					seen[command] = true
					relative = append(relative, command)
				}
			case handWrittenShikiiHook(command):
				if !seen[command] {
					seen[command] = true
					hand = append(hand, command)
				}
			}
		}
		sort.Strings(bins) // the same order on every run
		for _, bin := range bins {
			report(where, bin, fix)
		}
		sort.Strings(relative)
		for _, command := range relative {
			lines = append(lines, fmt.Sprintf("note %s: %s names shikii by a relative path, so doctor did not check what it runs → %s", where, command, fix))
		}
		sort.Strings(hand)
		for _, command := range hand {
			lines = append(lines, fmt.Sprintf("note %s: %s was written by hand, so doctor did not check what it runs; %s", where, command, handNote))
		}
	}
	// OpenCode's plugin runs the binary written into its index.ts (opencode_plugin.go)
	pluginWhere := "OpenCode plugin in " + displayUnder(home)(opencodePluginDir(home))
	switch dir := opencodePluginDir(home); opencodePluginStateOf(dir) {
	case opencodePluginShikii:
		if bin, ok := opencodePluginBinary(home); ok {
			report(pluginWhere, bin, fix)
		} else {
			lines = append(lines, fmt.Sprintf("WARN %s: cannot read which shikii it runs → run %s hook install --yes to write it again", pluginWhere, shellQuote(exe)))
		}
		if other := opencodeOtherConfigDir(home); other != "" {
			lines = append(lines, fmt.Sprintf("WARN %s: OPENCODE_CONFIG_DIR is set (%s) in this environment, and OpenCode 2.x then reads its plugins only from %s, so an OpenCode started with it does not read shikii's plugin → start OpenCode without OPENCODE_CONFIG_DIR, or link shikii's folder there yourself: mkdir -p %s && ln -s %s %s (the link is yours: remove it yourself after shikii uninstall)", pluginWhere, other, filepath.Join(other, "plugins"), shellQuote(filepath.Join(other, "plugins")), shellQuote(opencodePluginDir(home)), shellQuote(filepath.Join(other, "plugins", opencodePluginFolder))))
		}
	case opencodePluginForeign:
		lines = append(lines, fmt.Sprintf("note %s: it is not shikii's plugin (%s), so doctor did not check it and hook install --yes leaves it as it is", pluginWhere, opencodeNotShikiis))
	}
	// Antigravity's two files (agy.go)
	agyBins := map[string]bool{}
	for _, bin := range agyHookBinaries(home) {
		if !agyBins[bin] {
			agyBins[bin] = true
			report("hooks in ~/.gemini/config/hooks.json", bin, fix)
		}
	}
	if _, servers, err := readAgyJSON(agyMCPPath(home), "mcpServers"); err == nil {
		server, _ := servers["shikii"].(map[string]any)
		if bin, ok := server["command"].(string); ok {
			report("Antigravity's MCP server in ~/.gemini/config/mcp_config.json", bin, fix)
		}
	}
	codex := "Codex's MCP server in ~/.codex/config.toml"
	b, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	var m map[string]any
	if err == nil {
		m, err = readCodexConfig(b)
	}
	switch {
	case os.IsNotExist(err):
	case err != nil:
		lines = append(lines, fmt.Sprintf("WARN %s: cannot read it (%v) → fix it by hand; Codex cannot read it either", codex, err))
	default:
		server, _ := codexShikiiServer(m)
		t, _ := server.(map[string]any)
		if bin, ok := t["command"].(string); ok {
			codexFix := fix
			if _, fixable := codexServerFixed(b, codexServerArgs, exe); !fixable {
				codexFix = "hook install --yes does not rewrite this block (it was edited by hand, is in an older version's form, or names a path that exists but cannot run): set command = " + quotedList([]string{exe}) + " under [mcp_servers.shikii] in ~/.codex/config.toml by hand (Codex; reopen Codex)"
			}
			report(codex, bin, codexFix)
		}
	}
	return lines
}

// hookBinaryRuns says whether bin exists, and whether it is a file the shell can run: a regular file with permission to run. A bare name
// is looked up on PATH.
func hookBinaryRuns(bin string) (exists, runs bool) {
	if !strings.Contains(bin, "/") {
		_, err := exec.LookPath(bin)
		return err == nil, err == nil
	}
	info, err := os.Stat(bin)
	if err != nil {
		return false, false
	}
	return true, info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func orElse(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
