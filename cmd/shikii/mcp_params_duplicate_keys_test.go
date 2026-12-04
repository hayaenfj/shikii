package main

import (
	"bufio"
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// The arguments of a tool call are refused when a key is given twice; so are the params around them: name or arguments given twice
// would run only the later one, and the earlier one (a forget, for example) would be dropped without a word.
func TestMCPToolCallParamsRefuseAKeyGivenTwice(t *testing.T) {
	dir := t.TempDir()
	h := newServer(serveOpts{specsDir: filepath.Join(dir, "decisions"), storeDir: filepath.Join(dir, ".shikii")})
	for _, params := range []string{
		`{"name":"shikii_label","arguments":{},"name":"shikii_status"}`,
		`{"name":"shikii_wiki","arguments":{"operation":"forget"},"arguments":{"operation":"query","query":"x"}}`,
	} {
		var in, out bytes.Buffer
		in.WriteString(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":` + params + "}\n")
		if err := runMCP(bufio.NewReader(&in), &out, h); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), `twice`) {
			t.Errorf("%s: a key given twice in params must be refused, got %s", params, strings.TrimSpace(out.String()))
		}
	}
}

// The refusal is a tool error (isError, naming the key), as for a key given twice inside arguments, not a JSON-RPC error: the notes of
// 0.46.6 say a tool error.
func TestMCPToolCallParamsRefusalIsAToolError(t *testing.T) {
	dir := t.TempDir()
	h := newServer(serveOpts{specsDir: filepath.Join(dir, "decisions"), storeDir: filepath.Join(dir, ".shikii")})
	var in, out bytes.Buffer
	in.WriteString(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"shikii_status","arguments":{},"name":"shikii_status"}}` + "\n")
	if err := runMCP(bufio.NewReader(&in), &out, h); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, `"isError":true`) || strings.Contains(s, `"error":{"code"`) || !strings.Contains(s, "twice") {
		t.Errorf("want a tool error naming the key, got %s", strings.TrimSpace(s))
	}
}

// params given twice in the message around a tool call: only the later would run, as with name or arguments twice inside params. The
// refusal is a tool error, like the others.
func TestMCPToolCallEnvelopeRefusesParamsGivenTwice(t *testing.T) {
	dir := t.TempDir()
	h := newServer(serveOpts{specsDir: filepath.Join(dir, "decisions"), storeDir: filepath.Join(dir, ".shikii")})
	var in, out bytes.Buffer
	in.WriteString(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"shikii_wiki","arguments":{"operation":"forget"}},"params":{"name":"shikii_status","arguments":{}}}` + "\n")
	if err := runMCP(bufio.NewReader(&in), &out, h); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, `"isError":true`) || strings.Contains(s, `"error":{"code"`) || !strings.Contains(s, "twice") {
		t.Errorf("want a tool error naming the key, got %s", strings.TrimSpace(s))
	}
}

// Only the check inside params folds the case (the one around the call reads params as raw JSON, so keys are the same only when equal
// as written): name and NAME are one key to the reader of params, and only the later would run. The refusal says it is params that
// have the key twice.
func TestMCPToolCallParamsRefuseKeysThatDifferOnlyInCase(t *testing.T) {
	dir := t.TempDir()
	h := newServer(serveOpts{specsDir: filepath.Join(dir, "decisions"), storeDir: filepath.Join(dir, ".shikii")})
	var in, out bytes.Buffer
	in.WriteString(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"shikii_label","NAME":"shikii_status","arguments":{}}}` + "\n")
	if err := runMCP(bufio.NewReader(&in), &out, h); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, `"isError":true`) || !strings.Contains(s, "twice in params") {
		t.Errorf("want a tool error saying params have a key twice, got %s", strings.TrimSpace(s))
	}
}

// A key given twice in params is refused in the same words whichever check finds it: the one around the call (the same text twice) and
// the one inside params (keys that differ only in case) both say "in params", and neither calls params the top level of the message.
func TestMCPToolCallParamsRefusalSaysTheSamePlaceWhicheverCheckFindsIt(t *testing.T) {
	dir := t.TempDir()
	h := newServer(serveOpts{specsDir: filepath.Join(dir, "decisions"), storeDir: filepath.Join(dir, ".shikii")})
	for _, params := range []string{
		`{"name":"shikii_label","name":"shikii_status","arguments":{}}`,
		`{"name":"shikii_label","NAME":"shikii_status","arguments":{}}`,
		`{"name":"shikii_status","arguments":{},"Arguments":{}}`,
	} {
		var in, out bytes.Buffer
		in.WriteString(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":` + params + "}\n")
		if err := runMCP(bufio.NewReader(&in), &out, h); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		if !strings.Contains(s, "twice in params") || strings.Contains(s, "top level") || strings.Contains(s, "params of the call") {
			t.Errorf("%s: want the refusal to say the key is twice in params, got %s", params, strings.TrimSpace(s))
		}
	}
}
