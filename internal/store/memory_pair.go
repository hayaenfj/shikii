package store

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/hayaenfj/shikii/internal/rootfile"
)

// PairKey is the key of PairEffects: the quote's key and the door it came through.
func PairKey(quoteKey, phrase string) string { return quoteKey + "\t" + phrase }

// PairEffects tallies the assessments of lesson deliveries per (quote key, door), read from the assessment files themselves (each
// carries the door it was saved with), so the count does not depend on the window of recent deliveries (audit A of 0.12: 260 later
// deliveries lifted a silence). Only lesson quotes count; assessments without a door (always rules, records from before 0.12) and
// "unknown" ones teach nothing; "harmful" counts as unused. A file that cannot be read is skipped: a broken assessment never silences or
// unsilences anything by itself.
func (s Store) PairEffects(scope string) map[string]PairEffect {
	all, _ := s.PairEffectsFor(scope, false)
	return all
}

// PairEffectsFor counts the same assessments as PairEffects and, from the same files, the ones made for one audience: with
// subagent true the assessments of lessons delivered to subagents (the subagent assessed it, so Agent is set), with false the
// ones of lessons delivered to the conversation's own agent. A lesson can be useless to the subagents of an audit and still help
// the conversation that merges a branch, which the pooled count in all cannot say.
func (s Store) PairEffectsFor(scope string, subagent bool) (all, audience map[string]PairEffect) {
	all, audience = map[string]PairEffect{}, map[string]PairEffect{}
	root, entries, ok := s.assessmentFolder(scope)
	if !ok {
		return all, audience
	}
	defer root.Close()
	old := readPairIndex(root)
	next := pairIndex{Format: pairIndexFormat, Files: map[string]pairIndexEntry{}}
	reused, changed, now := 0, false, time.Now()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue // gone meanwhile, or not an ordinary file (readAssessmentFile would refuse it too)
		}
		inode, ctime, stable := fileChange(info)
		size, mod := info.Size(), info.ModTime().UnixNano()
		ent, known := old.Files[name]
		// The status change time alone moves on every change on the usual disks; the size and the modification time are compared too
		// for a disk that does not keep it (some network and FAT-family mounts report another time in its place)
		if known && stable && ent.Size == size && ent.Mod == mod && ent.Inode == inode && ent.Changed == ctime {
			reused++
			next.Files[name] = ent
		} else {
			ent = pairIndexEntry{Size: size, Mod: mod, Inode: inode, Changed: ctime}
			a, ok, read := readAssessmentFile(root, name)
			if ok && a.Phrase != "" && strings.HasPrefix(a.Key, "lesson:") {
				ent.Key, ent.Phrase, ent.Result, ent.Sub = a.Key, a.Phrase, a.Result, a.Agent != ""
			}
			// Only what was read to its end is kept: a file that could not be opened now may open later with nothing about it
			// changed. A file written or changed a moment ago can change again within the same time stamp (Linux stamps the
			// status change time in steps of milliseconds): it is read again until that time, which every write moves, is old
			// enough to trust
			if read && stable && now.Sub(time.Unix(0, ctime)) > pairIndexSettle {
				next.Files[name] = ent
				changed = true
			}
		}
		if ent.Key == "" {
			continue
		}
		k := PairKey(ent.Key, ent.Phrase)
		pe := all[k]
		if !pe.add(ent.Result) {
			continue
		}
		all[k] = pe
		if ent.Sub == subagent {
			ae := audience[k]
			ae.add(ent.Result)
			audience[k] = ae
		}
	}
	if changed || reused != len(old.Files) {
		writePairIndex(root, next)
	}
	return all, audience
}

// pairIndex keeps, for each assessment file, the fields PairEffectsFor counts, with the size, the modification time, the inode and
// the status change time (fileChange) the file had when they were read. A change of mode, a rename and a write with the old size and
// a restored modification time all move the status change time, so the file is read again. The hook before a tool call counts the assessments every time, and reading each file made that grow with the
// project's history; with the index only a new or changed file is opened. It is a derived file: a missing, broken, oversized or
// other-format index is ignored and written again from the files, and it never fails the count.
type pairIndex struct {
	Format int                       `json:"format"`
	Files  map[string]pairIndexEntry `json:"files"`
}

type pairIndexEntry struct {
	Size    int64  `json:"s"`
	Mod     int64  `json:"m"`
	Inode   uint64 `json:"i"`
	Changed int64  `json:"c"`
	Key     string `json:"k,omitempty"` // empty: the file is not a counted assessment (no door, not a lesson, or not readable as one)
	Phrase  string `json:"p,omitempty"`
	Result  string `json:"r,omitempty"`
	Sub     bool   `json:"a,omitempty"`
}

// Fixed rules (no options).
const (
	pairIndexFormat = 1
	pairIndexMax    = 16 << 20 // a larger index is not read
)

// pairIndexSettle: a file is indexed once its status change time is this old. A variable only so
// that the tests need not wait two seconds for every file they write.
var pairIndexSettle = 2 * time.Second

func readPairIndex(root *os.Root) pairIndex {
	empty := pairIndex{Files: map[string]pairIndexEntry{}}
	f, err := rootfile.OpenNoFollow(root, pairIndexName, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return empty
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, pairIndexMax+1))
	var idx pairIndex
	if err != nil || len(data) > pairIndexMax || json.Unmarshal(data, &idx) != nil || idx.Format != pairIndexFormat || idx.Files == nil {
		return empty
	}
	return idx
}

// writePairIndex replaces the index with a new file (a reader sees the old one or the new one, never half of one). Failing is fine.
func writePairIndex(root *os.Root, idx pairIndex) {
	data, err := json.Marshal(idx)
	if err != nil || len(data) > pairIndexMax {
		return
	}
	tmp := fmt.Sprintf("%s.%d.%d", pairIndexName, os.Getpid(), time.Now().UnixNano())
	f, err := rootfile.OpenNoFollow(root, tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = root.Remove(tmp) }() // gone already once renamed; otherwise nothing of a failed write stays
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		_ = root.Rename(tmp, pairIndexName)
	}
}

// add counts one assessment: helpful, or unused (harmful counts as unused). Unknown and anything else is not counted.
func (e *PairEffect) add(result string) bool {
	switch result {
	case "helpful":
		e.Helpful++
	case "unused", "harmful":
		e.Unused++
	default:
		return false
	}
	return true
}

// pairIndexName is the file beside the assessments that keeps their counted fields (see pairIndex).
const pairIndexName = ".pair-index"

// eachAssessment calls fn for every assessment of this project that can be read. It never fails: a file that cannot be read or
// is too large is skipped, so a broken assessment never changes what is delivered.
func (s Store) eachAssessment(scope string, fn func(MemoryAssessment)) {
	root, entries, ok := s.assessmentFolder(scope)
	if !ok {
		return
	}
	defer root.Close()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if a, ok, _ := readAssessmentFile(root, e.Name()); ok {
			fn(a)
		}
	}
}

// assessmentFolder opens the project's assessment folder and lists it. It reads the way MemoryAssessments reads the same folder: from
// a Root (no link on the way); a name that is a link is not followed, and each file is opened without waiting (a named pipe would wait
// for a writer for ever) and read only if it is an ordinary file, at most 32 KiB (readAssessmentFile). The caller closes the Root.
func (s Store) assessmentFolder(scope string) (*os.Root, []os.DirEntry, bool) {
	root, _, err := s.parentRoot(filepath.Join(s.recordPath("memory-reviews", "", scope), "entry"), false)
	if err != nil {
		return nil, nil, false
	}
	folder, err := rootfile.OpenNoFollow(root, ".", os.O_RDONLY, 0)
	if err != nil {
		root.Close()
		return nil, nil, false
	}
	entries, err := folder.ReadDir(-1)
	folder.Close()
	if err != nil {
		root.Close()
		return nil, nil, false
	}
	return root, entries, true
}

// assessmentReads counts the assessment files opened by the loops in this file (tests look at it).
var assessmentReads atomic.Int64

// openAssessment opens one assessment file. A variable only so that a test can make an open fail without changing the file.
var openAssessment = rootfile.OpenNoFollow

// readAssessmentFile reads one assessment the way eachAssessment describes. ok is false when it cannot be read as one; read says
// whether the file was read to its end (true for a file that is too large or is not an assessment: its content decides that, and the
// same content gives the same answer), false when it could not be opened or read (which can differ the next time).
func readAssessmentFile(root *os.Root, name string) (a MemoryAssessment, ok, read bool) {
	assessmentReads.Add(1)
	f, err := openAssessment(root, name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return a, false, false
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return a, false, false
	}
	data, err := io.ReadAll(io.LimitReader(f, (32<<10)+1))
	f.Close()
	if err != nil {
		return a, false, false
	}
	if len(data) > 32<<10 || json.Unmarshal(data, &a) != nil {
		return MemoryAssessment{}, false, true
	}
	return a, true, true
}

// AnswerEffects are what the reflection said about the person's past answers quoted before requests (quote keys
// decision:<trace id>), counted from the assessments alone, like PairEffects, together with the person's undos of what the AI
// decided from them (records/answer-restores). ByTrace keeps every counted assessment per answered decision, so a caller that knows
// which decisions carry the same answer can count from that answer's undo on (Restored). Total counts the assessments after the last
// undo of the stop of quoting past answers (StopRestored): the stop is judged from those alone.
type AnswerEffects struct {
	ByTrace      map[string][]AnswerAssessment
	Restored     map[string]time.Time // decision trace -> when the person last undid the rejection of its answer
	StopRestored time.Time            // when the person last undid the stop of quoting past answers in this project
	Total        PairEffect
}

// AnswerAssessment is one counted assessment of a quoted past answer: helpful, unused or harmful (counted as unused).
type AnswerAssessment struct {
	Result string
	At     time.Time
	// Delivered is when the assessed quote was delivered (the assessment's time when the delivery is no longer in the kept
	// history). An undo counts what was delivered after it: a quote delivered before an undo and assessed after it is a use from
	// before the undo.
	Delivered time.Time
}

// CountsAfter reports whether a quote delivered at at counts after an undo at undo: everything counts when nothing was undone,
// and after an undo only what was delivered later.
func CountsAfter(at, undo time.Time) bool { return undo.IsZero() || at.After(undo) }

// AnswerEffects reads the assessments of quoted past answers of this project, and the person's undos.
func (s Store) AnswerEffects(scope string) AnswerEffects {
	out := AnswerEffects{ByTrace: map[string][]AnswerAssessment{}, Restored: map[string]time.Time{}}
	for _, r := range s.answerRestores(scope) {
		if r.Stop {
			if r.At.After(out.StopRestored) {
				out.StopRestored = r.At
			}
		} else if r.At.After(out.Restored[r.TraceID]) {
			out.Restored[r.TraceID] = r.At
		}
	}
	delivered := map[string]time.Time{} // delivery id -> when it was delivered; read only when something was undone
	if len(out.Restored) > 0 || !out.StopRestored.IsZero() {
		if ds, err := s.MemoryDeliveries(scope); err == nil {
			for _, d := range ds {
				delivered[d.ID] = d.At
			}
		}
	}
	s.eachAssessment(scope, func(a MemoryAssessment) {
		trace, ok := strings.CutPrefix(a.Key, "decision:")
		if !ok || trace == "" {
			return
		}
		var one PairEffect
		if !one.add(a.Result) {
			return
		}
		when := a.At
		if at, ok := delivered[a.SourceID]; ok && !at.IsZero() {
			when = at
		}
		out.ByTrace[trace] = append(out.ByTrace[trace], AnswerAssessment{Result: a.Result, At: a.At, Delivered: when})
		if CountsAfter(when, out.StopRestored) {
			out.Total.add(a.Result)
		}
	})
	return out
}

// PersonAnswer is the person's own latest answer to one decision of a question, with the decision's request text. Hashes are the
// hashes of the inputs the answer was given about (one per step of a decision that added context): two decisions of one question
// that share one were asked about the same inputs (a decision asked again copies the person's answer to a new record).
type PersonAnswer struct {
	TraceID, SpecID, Request, Truth string
	Hashes                          []string
	At                              time.Time
}

// PersonAnswers returns, for the questions specIDs, the person's own answers (the page, a spot check, a hand label: personChecks), the
// latest per decision; a truth a result or the machine wrote later does not hide it (0.11). Truths from results, the agent (mcp), re-asking
// (replay), the judge or the added context are never returned: they are not what the person said. A decision from a session that read
// production data (tainted) is left out, since the answer goes into the agent's context, which may be sent out. Request is the decision's
// original text when it was kept (SaveRecordText), else the request input.
func (s Store) PersonAnswers(specIDs []string) ([]PersonAnswer, error) {
	out := []PersonAnswer{}
	for _, id := range specIDs {
		latest := map[string]Label{}
		hashes := map[string][]string{}
		tainted := map[string]bool{}
		order := []string{}
		err := s.scanJSONL(s.labelsPath(id), func(line []byte) error {
			var l Label
			if json.Unmarshal(line, &l) != nil || l.TraceID == "" {
				return nil
			}
			tainted[l.TraceID] = tainted[l.TraceID] || l.Tainted
			if !personChecks[l.Source] || Partial(l.Truth) || strings.TrimSpace(l.Inputs["request"]) == "" {
				return nil
			}
			cur, ok := latest[l.TraceID]
			if !ok {
				order = append(order, l.TraceID)
			}
			if !ok || !l.At.Before(cur.At) {
				latest[l.TraceID] = l
			}
			hashes[l.TraceID] = append(hashes[l.TraceID], l.InputsHash)
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		for _, trace := range order {
			l := latest[trace]
			if tainted[trace] {
				continue
			}
			request := l.Inputs["request"]
			for _, hash := range hashes[trace] { // a decision that added context has a label per step; the kept text is under the record's hash
				originals, _ := s.RecordText(Record{TraceID: trace, SpecID: l.SpecID, InputsHash: hash, Inputs: l.Inputs})
				if text := originals["request"]; text != "" {
					request = text
					break
				}
			}
			out = append(out, PersonAnswer{TraceID: trace, SpecID: l.SpecID, Request: strings.TrimSpace(request), Truth: l.Truth, Hashes: hashes[trace], At: l.At})
		}
	}
	return out, nil
}
