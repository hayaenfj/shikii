package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hayaenfj/shikii/internal/decide"
	"github.com/hayaenfj/shikii/internal/systemone"
)

// endpointFlags are the endpoint flags shared by decide / calibrate.
type endpointFlags struct {
	model, hosted, local string
	tainted              bool
	store                string // the project's store whose model choice applies; when empty, the command's --store flag
	// implicitLocal: the local URL was not given by a person for this run (the MCP registration and the page a hook starts always
	// carry --local), so it names no model. The local model is then asked only where it was chosen, or as the second endpoint beside a key.
	implicitLocal bool
	fs            *flag.FlagSet // the command's flags, for --store
}

// storeDir is the store whose project's model choice applies to these endpoints.
func (f *endpointFlags) storeDir() string {
	if f.store != "" {
		return f.store
	}
	if f.fs != nil {
		if fl := f.fs.Lookup("store"); fl != nil {
			return fl.Value.String()
		}
	}
	return ""
}

func (f *endpointFlags) bind(fs *flag.FlagSet) {
	f.fs = fs
	fs.StringVar(&f.model, "model", "jev-latest", "model name (sent in the request; in calibrate it is also the calibration key)")
	fs.StringVar(&f.hosted, "hosted", "https://api.typesafe.ai", "hosted URL. A URL with a path is used as is (e.g. https://openrouter.ai/api/alpha/decisions). Key from DECISIONS_API_KEY or TYPESAFE_API_KEY")
	fs.StringVar(&f.local, "local", "", "base URL of a local server (llama.cpp etc.); decide uses the hooks' local model when it is empty")
	fs.BoolVar(&f.tainted, "tainted", false, "session that read production data: never send to hosted")
}

// useForHookDecisions makes decisions this process makes through hookDecide (reflect place, a page it starts) use the URLs given to mcp or
// serve instead of the hook's fixed ones (0.9.5).
func (f endpointFlags) useForHookDecisions() {
	if f.local != "" {
		hookLocalURL = f.local
	}
	if f.hosted != "" {
		hookHostedURL = f.hosted
	}
}

// hostedKey is the key for hosted: DECISIONS_API_KEY (generic) or TYPESAFE_API_KEY. This process never fetches keys itself.
func hostedKey() string {
	if k := os.Getenv("DECISIONS_API_KEY"); k != "" {
		return k
	}
	return os.Getenv("TYPESAFE_API_KEY")
}

// hostedKeyName is the name of the environment variable hostedKey takes the key from ("" without a key), for the messages that say a key is set.
func hostedKeyName() string {
	if os.Getenv("DECISIONS_API_KEY") != "" {
		return "DECISIONS_API_KEY"
	}
	if os.Getenv("TYPESAFE_API_KEY") != "" {
		return "TYPESAFE_API_KEY"
	}
	return ""
}

// useLocalAdvice says how to make the decisions of the project of store use the local model while Jev is used. The project's own
// choice comes before SHIKII_MODEL (modelChoiceFor), so where the project chose Jev only shikii init --model local changes it.
func useLocalAdvice(store string) string {
	if projectModel(store) == "hosted" {
		return "run shikii init --model local in this project (it chose Jev, and its choice comes before SHIKII_MODEL)"
	}
	return "set SHIKII_MODEL=local (or shikii init --model local in a project)"
}

// modelChoiceFor is the model the decisions of the project of store use: the project's own choice (shikii init --model), else
// SHIKII_MODEL. It is the one place that decides it.
func modelChoiceFor(store string) string {
	if m := projectModel(store); m != "" {
		return m
	}
	return modelChoice()
}

// modelChoice is SHIKII_MODEL (local / hosted). Use local to keep the local model even when a key is set. Empty means both (hosted first if there is a key).
// Only modelChoiceFor reads it: a project's own choice comes first.
func modelChoice() string {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("SHIKII_MODEL"))); v {
	case "local", "hosted":
		return v
	}
	return ""
}

func (f *endpointFlags) endpoints() []decide.Endpoint {
	var eps []decide.Endpoint
	choice := modelChoiceFor(f.storeDir())
	if key := hostedKey(); key != "" && f.hosted != "" && choice != "local" {
		eps = append(eps, decide.Endpoint{Kind: "hosted", Client: systemone.New(f.hosted, key, f.model)})
	}
	if f.local != "" && choice != "hosted" && (!f.implicitLocal || choice == "local" || hostedKey() != "") {
		eps = append(eps, decide.Endpoint{Kind: "local", Client: systemone.New(f.local, "", f.model)})
	}
	return eps
}

// unnamed says why a process whose local URL names nothing (implicitLocal) has no model to ask, and "" when it has one or the URL was given by a person.
func (f *endpointFlags) unnamed() string {
	if !f.implicitLocal || len(f.endpoints()) > 0 {
		return ""
	}
	return noModelNamed(f.storeDir())
}

// noEndpointHint says what to do when there is no endpoint to ask: name a model where this process's local URL names none, pass one otherwise.
func (f *endpointFlags) noEndpointHint() string {
	if msg := f.unnamed(); msg != "" {
		return msg
	}
	return "pass --local URL or a key for --hosted"
}

// noModelNamed is the one sentence that says no decision model is named for the project of store, and how to name one. A project (or
// SHIKII_MODEL) that chose Jev without a key is told that the key is what is missing.
func noModelNamed(store string) string {
	if modelChoiceFor(store) == "hosted" {
		return "TypeSafe's Jev is chosen but no API key is set, so no decision model is asked: put TYPESAFE_API_KEY in the environment, or choose the local model in the project (shikii init --model local)"
	}
	return "no decision model is named, so none is asked: put TYPESAFE_API_KEY in the environment (TypeSafe Jev), or choose the local model (SHIKII_MODEL=local, or shikii init --model local)"
}

func bindStore(fs *flag.FlagSet) *string {
	return fs.String("store", ".shikii", "where records and labels are stored")
}

type kvFlag map[string]string

func (k kvFlag) String() string { return "" }

func (k kvFlag) Set(v string) error {
	i := strings.IndexByte(v, '=')
	if i <= 0 {
		return fmt.Errorf("want key=value, got %q", v)
	}
	k[v[:i]] = v[i+1:]
	return nil
}

// The report destination is passed per call. HTTP handling never swaps the process-wide stdout.
func reportWriter(writers ...io.Writer) io.Writer {
	if len(writers) > 0 && writers[0] != nil {
		return writers[0]
	}
	return stdout
}
