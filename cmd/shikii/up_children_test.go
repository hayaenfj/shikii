package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestUpFakeServer is not a test: it is llama-server and shikii-readout for the two tests below (run by a script on PATH).
func TestUpFakeServer(t *testing.T) {
	if os.Getenv("UPTEST_FAKE") == "" {
		t.Skip("only as a child process")
	}
	port := ""
	for i, a := range os.Args {
		if a == "--port" {
			port = os.Args[i+1]
		}
	}
	if os.Getenv("UPTEST_LOADING") != "" { // as llama-server while it downloads the model: it runs, and answers nothing yet
		port = "0"
	}
	os.WriteFile(filepath.Join(os.Getenv("UPTEST_DIR"), os.Getenv("UPTEST_FAKE")), []byte(strconv.Itoa(os.Getpid())), 0o600)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM)
	go func() { <-sig; os.Exit(map[string]int{"llama": 0, "readout": 1}[os.Getenv("UPTEST_FAKE")]) }() // llama-server 1.2.0 exits 0 on SIGTERM
	http.ListenAndServe("127.0.0.1:"+port, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":"ok","data":[{"id":"fake"}]}`)
	}))
}

func startUp(t *testing.T) (pid func(string) int, ended chan error) {
	t.Helper()
	pid, ended = startUpTo(t, "readout")
	time.Sleep(1500 * time.Millisecond) // past "ready"
	return pid, ended
}

// startUpTo starts up and waits for the named child.
func startUpTo(t *testing.T, child string) (pid func(string) int, ended chan error) {
	t.Helper()
	dir, self := t.TempDir(), os.Args[0]
	for name, fake := range map[string]string{"llama-server": "llama", "shikii-readout": "readout"} {
		writeStub(t, dir, name, "UPTEST_FAKE="+fake+" exec "+shellQuote(self)+" -test.run='^TestUpFakeServer$' -- \"$@\"\n")
	}
	t.Setenv("UPTEST_DIR", dir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("DECISIONS_API_KEY", "")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Chdir(t.TempDir())
	port := 0
	for port == 0 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		p := l.Addr().(*net.TCPAddr).Port
		if b, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p+llamaPortOffset)); err == nil {
			b.Close()
			port = p
		}
		l.Close()
	}
	pid = func(name string) int {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		n, _ := strconv.Atoi(string(b))
		return n
	}
	t.Cleanup(func() {
		for _, n := range []string{"llama", "readout"} {
			if p := pid(n); p > 0 {
				syscall.Kill(p, syscall.SIGKILL)
			}
		}
	})
	ended = make(chan error, 1)
	go func() { ended <- cmdUp([]string{"--port", strconv.Itoa(port)}) }()
	for i := 0; pid(child) == 0; i++ {
		if i > 200 {
			t.Fatal("the fakes did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	return pid, ended
}

func TestUpEndsWhenLlamaServerEndsNormally(t *testing.T) {
	pid, ended := startUp(t)
	syscall.Kill(pid("llama"), syscall.SIGTERM)
	select {
	case err := <-ended:
		if err == nil || !strings.Contains(err.Error(), "llama-server stopped") {
			t.Fatalf("up must say llama-server stopped: %v", err)
		}
		if processAlive(pid("readout")) {
			t.Error("readout is left running with nothing behind it")
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("up still runs 20s after llama-server ended with exit 0 (readout alive: %v)", processAlive(pid("readout")))
	}
}

func TestUpLeavesNoLlamaServerWhenReadoutEnds(t *testing.T) {
	pid, ended := startUp(t)
	syscall.Kill(pid("readout"), syscall.SIGTERM)
	err := <-ended
	if processAlive(pid("llama")) { // looked at the moment up returns: the process exits right after it
		t.Fatalf("up returned (%v) while llama-server still ran", err)
	}
}

// Ctrl-C in a terminal reaches the children too, and they may be gone before up reads its own signal: that is the end the person asked
// for, not an error.
func TestUpEndsWithoutAnErrorOnCtrlC(t *testing.T) {
	pid, ended := startUp(t)
	syscall.Kill(pid("llama"), syscall.SIGTERM)
	time.Sleep(20 * time.Millisecond)
	syscall.Kill(os.Getpid(), syscall.SIGINT)
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("Ctrl-C is a normal end: %v", err)
		}
		if processAlive(pid("llama")) || processAlive(pid("readout")) {
			t.Error("a child is left after Ctrl-C")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("up still runs 20s after Ctrl-C")
	}
}

// The first run downloads the model for minutes. Told to stop then, up takes llama-server with it.
func TestUpStoppedBeforeReadyLeavesNoLlamaServer(t *testing.T) {
	guard := make(chan os.Signal, 1) // without up's own handler the signal would end the test process
	signal.Notify(guard, syscall.SIGTERM)
	defer signal.Stop(guard)
	t.Setenv("UPTEST_LOADING", "1")
	pid, ended := startUpTo(t, "llama")
	syscall.Kill(os.Getpid(), syscall.SIGTERM)
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("being told to stop is a normal end: %v", err)
		}
		if processAlive(pid("llama")) {
			t.Error("llama-server is left running")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("up does not take the signal before it is ready")
	}
}
