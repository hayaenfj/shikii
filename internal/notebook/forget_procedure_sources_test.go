package notebook

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hayaenfj/shikii/internal/store"
)

// A source the procedure journal names (the execution that supports an adopted procedure) is not removed by forget.
func TestForgetKeepsASourceTheProcedureJournalNames(t *testing.T) {
	b := forgetBook(t)
	named := forgetCapture(t, b, "procedure execution")
	dir, err := b.directory(true, "searches")
	if err != nil {
		t.Fatal(err)
	}
	p := procedureProposal{Config: ProcedureConfig{ID: "loop-0123456789abcdef", Parent: DefaultProcedure().ID, Compact: 1, RepeatAfter: 1}, Origin: "0000000000000001", Source: Source{ID: named, Hash: "x"}, Required: 2, Exposures: map[string]string{}, Status: "adopted"}
	j := procedureJournal{Version: 1, Lanes: map[string]*procedureLane{"k": {Active: p.Config, History: []procedureProposal{p}, Seen: map[string]string{}}}}
	if err := saveProcedureJournal(dir, &j); err != nil {
		t.Fatal(err)
	}
	if _, err := readProcedureJournal(dir); err != nil {
		t.Fatal(err)
	}
	unlock, err := b.LockForForget()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	f, err := (store.Store{Dir: b.Root}).NewForgotten(time.Now(), "ses_x")
	if err != nil {
		t.Fatal(err)
	}
	res, err := b.Forget(ForgetRequest{Owned: []string{named}}, f, true)
	if err != nil {
		t.Fatal(err)
	}
	sources, _ := b.directory(false, "sources")
	_, statErr := os.Lstat(filepath.Join(sources, named+".json"))
	if len(res.Removed) != 0 || statErr != nil {
		t.Fatalf("forget removed a source the procedure journal names: removed=%v kept=%v stat=%v", res.Removed, res.Kept, statErr)
	}
}
