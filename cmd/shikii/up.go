package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// shikii up: prepares the local model with one command.
//   - finds llama-server and starts it on the back port (--port + 6, default 8086) (the default is Ternary-Bonsai-27B Q2_g64; the first download takes time)
//   - waits until /health is ok
//   - puts shikii-readout in front on --port (default 8080). If the back end is a plain GGUF it reads out the token probabilities; if it is a trained decision model (OpenJev etc.)
//     it passes requests through. shikii, the hook and MCP always just look at --port and never change where they connect by model type
//   - Ctrl-C stops both
// shikii doctor: says on one screen what is running and what is missing (with how to fix what is missing).

// defaultModel is the default model (a plain chat GGUF, used at decision-model speed with upstream llama.cpp and shikii-readout.
// Measured on 2026-10-17: prompt-intent top-1 0.968, Japanese 1.000. About 7.6 GB).
// "Q2_g64" does not pass as a Hugging Face quantization tag, so the file name goes after ":" (expanded to -hf <repo> --hf-file <file>; llama-server 1.0 no longer accepts the short --hff).
const defaultModel = "prism-ml/Ternary-Bonsai-27B-gguf:Ternary-Bonsai-27B-Q2_g64.gguf"

// hfArgs turns the -hf value into llama-server arguments. "<repo>:<file>.gguf" is given by file name; anything else ("<repo>[:quant]") is passed as is.
func hfArgs(hf string) []string {
	if i := strings.LastIndex(hf, ":"); i > 0 && strings.HasSuffix(hf, ".gguf") {
		return []string{"-hf", hf[:i], "--hf-file", hf[i+1:]}
	}
	return []string{"-hf", hf}
}

// llamaPortOffset is the fixed offset from readout's port (--port) to llama-server's back port (there is no option).
const llamaPortOffset = 6

type upOpts struct {
	hf, gguf, alias string
	port            int // the port shikii looks at (shikii-readout)
	ctx             int
}

type plan struct {
	server    []string // llama-server command (started on the back port)
	llamaPort int      // back port
	install   string   // how to install llama-server when missing
}

// upPlan decides what to start (it does not run anything; this is the part tests check).
func upPlan(o upOpts, llamaPath string) plan {
	if llamaPath == "" {
		return plan{install: "llama-server not found. Install llama.cpp (brew install llama.cpp, or https://github.com/ggml-org/llama.cpp/releases) and run shikii up again"}
	}
	if strings.Contains(strings.ToLower(o.hf+" "+o.gguf+" "+o.alias), "kev-4b") {
		return plan{install: "Kev-4B is not supported (project decision, 2026-10-23). Use the default local model (shikii up, Ternary-Bonsai-27B), any other GGUF (shikii up --gguf <file>), or TypeSafe Jev with TYPESAFE_API_KEY set"}
	}
	llamaPort := o.port + llamaPortOffset
	args := []string{llamaPath, "--port", fmt.Sprint(llamaPort), "--host", "127.0.0.1"}
	switch {
	case o.gguf != "":
		args = append(args, "-m", o.gguf, "-c", fmt.Sprint(o.ctx), "-ngl", "99", "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0", "-np", "1")
		if o.alias != "" {
			args = append(args, "--alias", o.alias)
		}
	default:
		args = append(append(args, hfArgs(o.hf)...), "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0", "-np", "1")
	}
	return plan{server: args, llamaPort: llamaPort}
}

type probeResult struct {
	up            bool
	decisionModel bool
	model         string
	note          string
}

// probe checks whether the port is alive, the model name, and whether it is a decision model (/v1/systemone does not return 501).
func probe(base string) probeResult {
	c := &http.Client{Timeout: 3 * time.Second}
	var p probeResult
	resp, err := c.Get(strings.TrimRight(base, "/") + "/health")
	if err != nil {
		p.note = err.Error()
		return p
	}
	resp.Body.Close()
	p.up = resp.StatusCode == http.StatusOK // 4xx means "something else is there". Do not call it alive
	if r, err := c.Get(strings.TrimRight(base, "/") + "/v1/models"); err == nil {
		var m struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		_ = json.NewDecoder(r.Body).Decode(&m)
		r.Body.Close()
		switch {
		case len(m.Models) > 0:
			p.model = m.Models[0].Name
		case len(m.Data) > 0:
			p.model = m.Data[0].ID
		}
	}
	body := `{"state":"probe","questions":{"q":{"type":"noul","instructions":"Is this a probe?"}}}`
	r, err := c.Post(strings.TrimRight(base, "/")+"/v1/systemone", "application/json", strings.NewReader(body))
	if err != nil {
		p.note = err.Error()
		return p
	}
	r.Body.Close()
	p.decisionModel = r.StatusCode < 400
	if r.StatusCode == 501 {
		p.note = "not a decision model (plain chat GGUF): shikii-readout is needed in front"
	}
	return p
}

// upBlockedByHosted returns the reason not to start the local model when there is a key and decisions go to TypeSafe's Jev (SHIKII_MODEL is not local).
// While Jev is active, the llama-server on :8086 is not started (the owner's decision, 2026-10-23). Empty means it may start.
// store is the project the model is started for (the hook passes it): a project that chose local starts it even with a key.
func upBlockedByHosted(store string) string {
	if !usesHosted(store) {
		return ""
	}
	return hostedKeyName() + " is set, so decisions go to TypeSafe's Jev and the local model (llama-server) is not started. To use the local model, " + useLocalAdvice(store) + " and then run shikii up"
}

// upHooksNote says, after the local model is up, that the hooks of this project do not ask it: they ask the local model only where
// local was chosen. Empty when they do.
// upReady is what shikii up prints once the model answers: how to ask it, and upHooksNote where the hooks do not.
func upReady(store, model, kind, front string) string {
	store = upStore(store)
	out := fmt.Sprintf("\nready. model=%s (%s)\n  shikii decide <spec> --local %s -i …\n  shikii serve --local %s\nCtrl-C stops everything.\n", model, kind, front, front)
	if note := upHooksNote(store); note != "" {
		out += note + "\n"
	}
	return out
}

func upHooksNote(store string) string {
	if modelChoiceFor(store) == "local" {
		return ""
	}
	return "note: the hooks do not ask this model. They ask the local model only where it was chosen: " + useLocalAdvice(store) + "."
}

// upBlocked is upBlockedByHosted for shikii up's --store: without it, the project of the current folder (outside a project, the
// machine's setting alone), so shikii up run by hand in a project that chose local starts the model even with a key.
func upBlocked(store string) string {
	return upBlockedByHosted(upStore(store))
}

// upStore is the project shikii up runs for: its --store, else the project of the current folder (outside a project, a .shikii there
// with no choice of its own: the machine's setting alone). --store .shikii is the project of the current folder too, as it is for the
// other commands (resolveStoreFlag). Both the decision to start the model and what is printed once it is ready follow it.
func upStore(store string) string {
	if store == "" || store == ".shikii" {
		store, _, _ = currentProjectStore()
	}
	return store
}

func cmdUp(args []string) error {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	var o upOpts
	fs.StringVar(&o.hf, "hf", defaultModel, "Hugging Face model (passed to llama-server -hf)")
	fs.StringVar(&o.gguf, "gguf", "", "local GGUF file (takes priority over -hf)")
	fs.StringVar(&o.alias, "alias", "", "name for a GGUF (becomes the calibration key)")
	fs.IntVar(&o.port, "port", 8080, "the port shikii looks at (shikii-readout). llama-server runs behind it on the port 6 above")
	fs.IntVar(&o.ctx, "ctx", 4096, "context length (for a GGUF)")
	store := fs.String("store", "", "the project store the model is started for: one that chose local (shikii init --model local) starts it even with a key (default: the project of the current folder)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := noArguments(fs, "up"); err != nil {
		return err
	}
	if err := checkUpPort(o.port); err != nil {
		return err
	}
	if msg := upBlocked(*store); msg != "" {
		return errors.New(msg)
	}
	llama, _ := exec.LookPath("llama-server")
	p := upPlan(o, llama)
	if p.install != "" {
		return errors.New(p.install)
	}
	readout, err := findReadout()
	if err != nil {
		return err
	}
	front := fmt.Sprintf("http://127.0.0.1:%d", o.port)
	base := fmt.Sprintf("http://127.0.0.1:%d", p.llamaPort)
	if pr := probe(front); pr.up {
		fmt.Fprintf(stdout, "something already answers on %s (model=%s). Use --port for another one, or just point shikii at it\n", front, pr.model)
		return nil
	}
	if pr := probe(base); pr.up {
		return fmt.Errorf("something already answers on %s (model=%s), where llama-server would start. Use --port for another pair of ports", base, pr.model)
	}
	fmt.Fprintln(stdout, "starting:", strings.Join(p.server, " "))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := make(chan os.Signal, 1) // from before the first child: a signal while the model is still downloading must not leave it running
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	srv := exec.CommandContext(ctx, p.server[0], p.server[1:]...)
	srv.Stdout, srv.Stderr = os.Stderr, os.Stderr
	if err := srv.Start(); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "waiting for /health (the first run downloads the model; this can take minutes) …")
	exited := make(chan error, 1)
	srvGone := make(chan struct{})
	go func() { exited <- srv.Wait(); close(srvGone) }() // so we notice right away if the child dies (ProcessState is set only after Wait)
	defer func() { cancel(); <-srvGone }()               // whichever way up ends, no child is left: the process exits right after the return
	var pr probeResult
	healthy := false
	deadline := time.After(20 * time.Minute)
wait:
	for {
		select {
		case <-sig:
			return nil
		case <-exited:
			return stoppedUnlessAsked(sig, "llama-server exited before becoming healthy", srv)
		case <-deadline:
			break wait
		case <-time.After(2 * time.Second):
			if pr = probe(base); pr.up {
				healthy = true
				break wait
			}
		}
	}
	if !healthy {
		return errors.New("llama-server did not become healthy in 20 minutes")
	}
	// Put readout in front. For a plain GGUF it reads out; for a decision model it passes through (readout tells them apart itself)
	ro := exec.CommandContext(ctx, readout, "--upstream", base, "--port", fmt.Sprint(o.port))
	ro.Stdout, ro.Stderr = os.Stderr, os.Stderr
	if err := ro.Start(); err != nil {
		return err
	}
	roExited := make(chan error, 1)
	roGone := make(chan struct{})
	go func() { roExited <- ro.Wait(); close(roGone) }()
	defer func() { cancel(); <-roGone }()
	for ready := false; !ready; {
		select {
		case <-sig:
			return nil
		case <-roExited:
			return stoppedUnlessAsked(sig, "shikii-readout exited before becoming healthy", ro)
		case <-exited:
			return stoppedUnlessAsked(sig, "llama-server stopped", srv)
		case <-time.After(time.Second):
			ready = probe(front).up
		}
	}
	kind := "plain chat GGUF, read out by shikii-readout"
	if pr.decisionModel {
		kind = "decision model, passed through by shikii-readout"
	}
	fmt.Fprint(stdout, upReady(*store, probe(front).model, kind, front))
	select {
	case <-sig:
		return nil
	case <-exited: // whatever its exit code (llama-server ends with 0 when it is told to stop): readout alone answers nothing
		return stoppedUnlessAsked(sig, "llama-server stopped", srv)
	case <-roExited:
		return stoppedUnlessAsked(sig, "shikii-readout stopped", ro)
	}
}

// stoppedUnlessAsked is how up ends when a child ended: an error that says what happened, or nil when the person pressed Ctrl-C. In a
// terminal Ctrl-C reaches the children too, so one may be gone a moment before up reads its own signal.
func stoppedUnlessAsked(sig <-chan os.Signal, what string, child *exec.Cmd) error {
	select {
	case <-sig:
		return nil
	case <-time.After(500 * time.Millisecond):
		return fmt.Errorf("%s (%v)", what, child.ProcessState)
	}
}

// findReadout looks for shikii-readout next to this executable, then on PATH.
func findReadout() (string, error) {
	if exe, err := executablePath(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "shikii-readout")
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
	}
	if p, err := exec.LookPath("shikii-readout"); err == nil {
		return p, nil
	}
	return "", errors.New("shikii-readout not found next to shikii or in PATH (the one-line installer in the README puts both in ~/.local/bin; make install does from a source checkout)")
}

// checkUpPort refuses a --port that readout cannot listen on or whose back port (llamaPortOffset above) is past 65535.
func checkUpPort(port int) error {
	if port < 1 || port+llamaPortOffset > 65535 {
		return fmt.Errorf("--port %d: use 1 to %d (llama-server runs behind it on the port %d above)", port, 65535-llamaPortOffset, llamaPortOffset)
	}
	return nil
}
