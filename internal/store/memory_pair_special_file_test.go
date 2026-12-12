package store

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// PairEffects and AnswerEffects run in the hook that quotes lessons before a command ("it never fails"). They read every file of
// records/memory-reviews with os.ReadFile, which waits for a writer on a named pipe for ever; MemoryAssessments, which reads the same
// folder, opens without following links and without waiting, and takes only ordinary files. Both now read the way it does: a file that is
// not an ordinary file, or a link, is skipped.
func TestTheEffectReadersSkipAFileThatIsNotAnOrdinaryFile(t *testing.T) {
	dir := t.TempDir()
	st := Store{Dir: filepath.Join(dir, ".shikii")}
	scope := "scope-a"
	rd := st.recordPath("memory-reviews", "", scope)
	if err := os.MkdirAll(rd, 0o700); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(rd, "x.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("no named pipes here: %v", err)
	}
	t.Cleanup(func() { // let a reader that is stuck on the pipe go, so a failing run does not leave it behind
		if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
	})
	secret := filepath.Join(dir, "elsewhere.json")
	if err := os.WriteFile(secret, []byte(`{"source_id":"s","key":"lesson:a:b","result":"helpful"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(rd, "link.json")); err != nil {
		t.Fatal(err)
	}

	for name, read := range map[string]func(){
		"PairEffects":    func() { st.PairEffects(scope) },
		"PairEffectsFor": func() { st.PairEffectsFor(scope, true) },
		"AnswerEffects":  func() { st.AnswerEffects(scope) },
	} {
		done := make(chan struct{})
		go func() { read(); close(done) }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Errorf("%s waits on a named pipe in records/memory-reviews", name)
		}
	}
}
