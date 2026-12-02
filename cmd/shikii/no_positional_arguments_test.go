package main

import (
	"strings"
	"testing"
	"time"
)

// doctor, up, serve and mcp take flags only. They read their arguments with flag.Parse, which stops at the first word that is not a flag
// and leaves the rest: `shikii up ./my-model.gguf` (a forgotten --gguf) went on to fetch the default 7.6 GB model, `shikii doctor
// junk --local URL` checked the default local URL and never read --local, and `serve ./decisions --port 9000` listened on 8095. A
// word they cannot use is refused before anything starts.
func TestFlagOnlyCommandsRefuseAWordTheyCannotUse(t *testing.T) {
	// If a refusal is missing, the command goes on to start things: keep it from finding a llama-server or the person's home
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	cases := map[string][]string{
		"doctor":              {"junk"},
		"doctor flag after":   {"junk", "--local", "http://127.0.0.1:9"},
		"up":                  {"./my-model.gguf"},
		"up flag after":       {"./my-model.gguf", "--port", "18080"},
		"serve":               {"./decisions", "--port", "9000"},
		"mcp":                 {"x"},
		"doctor after a flag": {"--local", "http://127.0.0.1:9", "junk"},
	}
	run := map[string]func([]string) error{
		"doctor": cmdDoctor, "doctor flag after": cmdDoctor, "doctor after a flag": cmdDoctor,
		"up": cmdUp, "up flag after": cmdUp, "serve": cmdServe, "mcp": cmdMCP,
	}
	for name, args := range cases {
		done := make(chan error, 1)
		go func() {
			done <- run[name](args)
		}()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(err.Error(), "takes no arguments") {
				t.Errorf("%s %q: must be refused with \"takes no arguments\", got %v", name, args, err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s %q: was not refused; it went on to run", name, args)
		}
	}
}

// llama-server runs behind readout on the port 6 above (llamaPortOffset), and a port is 1..65535: --port 65535 passed llama-server
// --port 65541, and 0 or a negative number passed a port that cannot be listened on, all discovered only when the model failed to start.
func TestUpRefusesAPortTheBackPortCannotFollow(t *testing.T) {
	for _, port := range []int{0, -1, 65530, 65535, 70000} {
		if err := checkUpPort(port); err == nil || !strings.Contains(err.Error(), "--port") {
			t.Errorf("--port %d must be refused naming --port, got %v", port, err)
		}
	}
	for _, port := range []int{1, 8080, 65529} {
		if err := checkUpPort(port); err != nil {
			t.Errorf("--port %d is fine (the back port is %d): %v", port, port+llamaPortOffset, err)
		}
	}
	for _, port := range []string{"65535", "0", "-5"} {
		t.Setenv("PATH", t.TempDir())
		_, err := captureErr(func() error { return cmdUp([]string{"--port", port, "--gguf", "x.gguf"}) })
		if err == nil || !strings.Contains(err.Error(), "--port") {
			t.Errorf("cmdUp --port %s must be refused before anything starts, got %v", port, err)
		}
	}
}
