package notebook

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/hayaenfj/shikii/internal/store"
)

// sourceOpens counts the opens of a file under the sources area (a source record, an archived original, the store's name file), whether or
// not it opened. Tests hold a request to one read of each source it cites, whatever the speed of a machine.
var sourceOpens atomic.Uint64

// All source readers reject nonregular files on the descriptor they opened,
// before reading or hashing. O_NONBLOCK prevents FIFO open from waiting.
func openSourceFile(path string) (*os.File, error) {
	sourceOpens.Add(1)
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("a saved source must be a regular file")
	}
	return f, nil
}

// readSourceRecord reads a captured source record. A source has no size limit of its own; only the store's line limit applies.
func readSourceRecord(path string) ([]byte, error) {
	f, err := openSourceFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(store.MaxLineBytes)+1))
	if err == nil && len(data) > store.MaxLineBytes {
		err = errors.New("the saved source record exceeds the store's line limit")
	}
	return data, err
}

// sourceRecordDigest hashes a source record without holding it in memory (the hook checks every cited source on each request).
func sourceRecordDigest(path string) (string, error) {
	f, err := openSourceFile(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, int64(store.MaxLineBytes)+1))
	if err == nil && n > int64(store.MaxLineBytes) {
		err = errors.New("the saved source record exceeds the store's line limit")
	}
	return hex.EncodeToString(h.Sum(nil)), err
}

// originalsLimit bounds the archived long text of one conversation. The archive is written without a size check, so the
// limit must hold the most the store keeps for a conversation: two decisions, four fields each, store.RecordTextLimit
// bytes a field, and JSON writes a byte as at most six (about 3 MiB). A smaller limit saved archives nobody could read.
const originalsLimit = 4 << 20

const originalsTooLong = "the long source text must be 4 MiB or less"

func readOriginals(path string) ([]byte, error) {
	f, err := openSourceFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, originalsLimit+1))
	if len(data) > originalsLimit {
		return nil, errors.New(originalsTooLong)
	}
	return data, err
}

func immutableLarge(path string, data []byte) error {
	return publishImmutable(path, data, ".source-text-*", func() error {
		old, err := readOriginals(path)
		if err != nil || !bytes.Equal(old, data) {
			return errors.New("a saved original cannot be changed")
		}
		return nil
	})
}

// Observation is an agent-supplied source snapshot, never a truth or permission.
// Reference is descriptive: capture does not read files, execute commands or fetch URLs.
type Observation struct {
	ID         string    `json:"id,omitempty"`
	Kind       string    `json:"kind"`
	Title      string    `json:"title"`
	Content    string    `json:"content"`
	Reference  string    `json:"reference"`
	Version    string    `json:"version"`
	ObservedAt time.Time `json:"observed_at"`
}

func (o Observation) valid() bool { return o.problem() == "" }

// Validate checks an observation without writing it.
func (o Observation) Validate() error {
	if o.ID != "" {
		return errors.New("an observation id is assigned by the store")
	}
	if problem := o.problem(); problem != "" {
		return errors.New(problem)
	}
	return nil
}

// problem says what is wrong with a source record ("" when it can be saved), naming the field.
func (o Observation) problem() string {
	if o.Kind != "human" && o.Kind != "agent" && o.Kind != "code" && o.Kind != "test" && o.Kind != "release" {
		return fmt.Sprintf("kind must be human, agent, code, test or release (got %q)", o.Kind)
	}
	for _, f := range []struct{ name, text string }{{"title", o.Title}, {"content", o.Content}, {"reference", o.Reference}, {"version", o.Version}} {
		if strings.TrimSpace(f.text) == "" {
			return f.name + " is missing"
		}
		if !utf8.ValidString(f.text) {
			return f.name + " is not valid UTF-8"
		}
	}
	switch {
	case len(o.Title) > 200:
		return "title is longer than 200 bytes"
	case len(o.Reference) > 1000:
		return "reference is longer than 1000 bytes"
	case len(o.Version) > 200:
		return "version is longer than 200 bytes"
	case o.ObservedAt.IsZero() || o.ObservedAt.UTC().Year() < 1970 || o.ObservedAt.UTC().Year() > 9999: // the year it is saved with: the time is stored in UTC
		return "observed_at is missing or out of range (RFC3339)"
	}
	return ""
}

// capture writes a source record. Outside this package a source is saved through CaptureObserved or CaptureWork (work_sources.go).
func (b Book) capture(o Observation) (Observation, error) {
	if o.ID != "" {
		return Observation{}, errors.New("wiki capture: do not give an id (it is made from the content)")
	}
	if problem := o.problem(); problem != "" {
		return Observation{}, errors.New("wiki capture: " + problem + " (a source needs kind, title, content, reference, version and observed_at)")
	}
	o.ObservedAt = o.ObservedAt.UTC()
	data, err := json.Marshal(o)
	if err != nil { // never write what could not be encoded (an empty file was written, named by the hash of nothing)
		return Observation{}, fmt.Errorf("wiki capture: the source record cannot be encoded: %w", err)
	}
	o.ID = digest(data)[:16] // the content alone: the same evidence has the same id wherever the folder is (0.9.7)
	dir, err := b.directory(true, "sources")
	if err != nil {
		return Observation{}, err
	}
	unlock, err := lock(dir)
	if err != nil {
		return Observation{}, err
	}
	defer unlock()
	ids, err := capturedIDs(dir)
	if err != nil {
		return Observation{}, err
	}
	kept := []string{}
	for _, id := range ids {
		if id == o.ID {
			return b.readObservation(dir, id, "")
		}
		if _, err := os.Lstat(filepath.Join(dir, id+".reviewed")); os.IsNotExist(err) {
			kept = append(kept, id)
		} else if err != nil {
			return Observation{}, err
		}
	}
	if data, err = json.Marshal(o); err != nil {
		return Observation{}, fmt.Errorf("wiki capture: the source record cannot be encoded: %w", err)
	}
	if len(data) > store.MaxLineBytes {
		return Observation{}, fmt.Errorf("the source record JSON must be %d MiB or less (the store's line limit)", store.MaxLineBytes>>20)
	}
	if err := immutable(filepath.Join(dir, o.ID+".json"), data); err != nil {
		return Observation{}, err
	}
	kept = append(kept, o.ID)
	data, _ = json.Marshal(kept)
	if err := writeFile(filepath.Join(dir, ".captured.json"), data); err != nil {
		return Observation{}, err
	}
	return o, nil
}

func capturedIDs(dir string) ([]string, error) {
	data, err := readRegistry(filepath.Join(dir, ".captured.json"))
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	if json.Unmarshal(data, &ids) != nil {
		return nil, errors.New("cannot read the source record queue")
	}
	for _, id := range ids {
		if !idPattern.MatchString(id) {
			return nil, errors.New("invalid source record ID")
		}
	}
	return ids, nil
}

// readObservation reads a captured source record and checks it against its id. The id holds the path it was captured under, so a record captured
// before the folder was renamed no longer matches; when a page already cites it (cited is the hash in that citation), the citation's hash checks it instead.
func (b Book) readObservation(dir, id, cited string) (Observation, error) {
	path := filepath.Join(dir, id+".json")
	data, err := b.sharedSourceRecord(path)
	if err != nil {
		return Observation{}, err
	}
	decoded := b.decodedSource(path, id, data)
	decoded.decodeObservation(id)
	return b.checkedObservation(dir, id, cited, data, decoded)
}

func (b Book) checkedObservation(dir, id, cited string, data []byte, decoded decodedSource) (Observation, error) {
	o := decoded.observation
	if !decoded.observationDecoded || o.ID != id || !o.valid() {
		return Observation{}, errors.New("the saved source record is invalid")
	}
	if !b.sourceIDMatches(dir, id, decoded.canonicalObservation) && (cited == "" || digest(data) != cited) {
		return Observation{}, errors.New("the hash of the saved source record does not match")
	}
	return o, nil
}

func (b Book) PendingObservations() ([]Observation, error) {
	dir, err := b.directory(false, "sources")
	if os.IsNotExist(err) {
		return []Observation{}, nil
	}
	if err != nil {
		return nil, err
	}
	ids, err := capturedIDs(dir)
	if err != nil {
		return nil, err
	}
	out := []Observation{}
	for _, id := range ids {
		if _, err := os.Lstat(filepath.Join(dir, id+".reviewed")); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		if b.fromOtherPath(dir, id) { // no page cites it, so nothing can check it: lint names it, and it is not offered for sorting
			continue
		}
		o, err := b.readObservation(dir, id, "")
		if err != nil {
			return nil, err
		}
		out = append(out, o)
		if len(out) == 2 {
			break
		}
	}
	return out, nil
}

type Original struct {
	TraceID string            `json:"trace_id"`
	Inputs  map[string]string `json:"original_inputs,omitempty"`
	Status  map[string]string `json:"text_status,omitempty"`
}

func (b Book) originals(f store.Feedback) []Original {
	st := store.Store{Dir: b.Root}
	out := []Original{}
	for _, target := range f.Targets {
		if !store.ReviewSpec(target.Spec) || !idPattern.MatchString(target.TraceID) {
			continue
		}
		rec, err := st.FindRecord(target.Spec, target.TraceID)
		if err != nil || rec.Inputs["request"] != f.Request || rec.Inputs["summary"] != f.Summary {
			continue
		}
		inputs, status := st.RecordText(*rec)
		if len(inputs) > 0 || len(status) > 0 {
			out = append(out, Original{rec.TraceID, inputs, status})
		}
	}
	if b.snapshot != nil {
		// The archived long-text file may not exist yet. Validate the complete
		// recovered text and status from the original decision records instead.
		key, hash := "fallback-originals:"+fingerprint(f), fingerprint(out)
		if old, ok := b.snapshot.checks[key]; ok {
			if old.hash != hash {
				b.snapshot.failed = true
			}
		} else {
			b.snapshot.checks[key] = readCheck{hash, nil, func() (string, error) {
				fresh := Book{Root: b.Root, Scope: b.Scope, name: b.name}
				return fingerprint(fresh.originals(f)), nil
			}}
		}
	}
	return out
}

func validSource(data []byte, id string) bool {
	var f store.Feedback
	if json.Unmarshal(data, &f) == nil && f.ID == id && f.Request != "" && f.Summary != "" && f.Reply != "" {
		return true
	}
	var o Observation
	return json.Unmarshal(data, &o) == nil && o.ID == id && o.valid()
}

// OtherPathStores returns, as paths relative to Root, the wiki stores left in this project's store under a different path's name
// (sha256(path) differs from the current path) (0.9.2). Left under the old name after moving or renaming the folder, the wiki silently became empty.
// A store whose files have all been copied to the current store is not counted (the old one may be kept, not deleted).
func (b Book) OtherPathStores() ([]string, error) {
	if b.Scope == "" || b.Root == "" {
		return nil, errors.New("wiki needs a project and a store")
	}
	root, err := filepath.EvalSymlinks(b.Root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	own := b.storeName()
	out := []string{}
	for _, area := range []string{"records/wiki-sources", "wiki/lessons"} {
		entries, err := os.ReadDir(filepath.Join(root, area))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() || e.Name() == own || !scopeName.MatchString(e.Name()) {
				continue
			}
			left, err := notCopied(filepath.Join(root, area, e.Name()), filepath.Join(root, area, own))
			if err != nil {
				return nil, err
			}
			if left {
				out = append(out, area+"/"+e.Name())
			}
		}
	}
	return out, nil
}

var scopeName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// notCopied reports whether the old store has a file missing at the same place in the current store. Things rebuilt per store (lock, check marker, index, log) are ignored.
func notCopied(old, own string) (bool, error) {
	left := false
	err := filepath.WalkDir(old, func(path string, d os.DirEntry, err error) error {
		if err != nil || left {
			return err
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") || d.Name() == "index.md" || d.Name() == "log.md" {
			return nil
		}
		rel, err := filepath.Rel(old, path)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(filepath.Join(own, rel)); os.IsNotExist(err) {
			left = true
		} else if err != nil {
			return err
		}
		return nil
	})
	return left, err
}

// fromOtherPath reports whether a captured source record is whole but was captured under another path (its id no longer matches this path).
func (b Book) fromOtherPath(dir, id string) bool {
	data, err := readSourceRecord(filepath.Join(dir, id+".json"))
	if err != nil {
		return false
	}
	var o Observation
	if json.Unmarshal(data, &o) != nil || o.ID != id || !o.valid() {
		return false
	}
	_, err = b.readObservation(dir, id, "")
	return err != nil
}

// UncheckedWaiting lists the waiting source records captured under another path: no page cites them, so they cannot be checked or sorted
// until the same evidence is captured again under this path.
func (b Book) UncheckedWaiting() ([]string, error) {
	dir, err := b.directory(false, "sources")
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ids, err := capturedIDs(dir)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, id := range ids {
		if _, err := os.Lstat(filepath.Join(dir, id+".reviewed")); err == nil {
			continue
		}
		if b.fromOtherPath(dir, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// sameEvidence reports whether two captured source records hold the same evidence (everything but the id): the same observation captured again
// after the folder was renamed gets the new path's id.
func sameEvidence(a, b []byte) bool {
	var x, y Observation
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil || x.Kind == "" || y.Kind == "" {
		return false
	}
	x.ID, y.ID = "", ""
	return x == y
}

// recaptured reports whether a page's earlier source was captured under the previous path and the same evidence, captured again under this path,
// is among the sources sent now (raw): the new copy takes its place instead of sitting beside it.
func (b Book) recaptured(dir string, ref Source, raw map[string][]byte) bool {
	if _, err := b.readObservation(dir, ref.ID, ""); err == nil {
		return false
	}
	data, err := readSourceRecord(filepath.Join(dir, ref.ID+".json"))
	if err != nil || digest(data) != ref.Hash {
		return false
	}
	for id, sent := range raw {
		if id != ref.ID && sameEvidence(data, sent) {
			return true
		}
	}
	return false
}

// SourceHeadBytes is how much of a pending source's body the reflection and the wiki listing show.
// A source has no size limit of its own, so a long one is listed by its head; the whole body is read with wiki query <source id>.
const SourceHeadBytes = 1500

// ObservationHead is a pending source as listed for sorting: everything but the body, the body's length, and its head.
type ObservationHead struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Title        string    `json:"title"`
	Content      string    `json:"content"`
	ContentBytes int       `json:"content_bytes"`
	ContentCut   bool      `json:"content_cut,omitempty"` // true: read the whole body with wiki query <id>
	Reference    string    `json:"reference"`
	Version      string    `json:"version"`
	ObservedAt   time.Time `json:"observed_at"`
}

// Heads lists sources by their head.
func Heads(list []Observation) []ObservationHead {
	out := make([]ObservationHead, 0, len(list))
	for _, o := range list {
		h := ObservationHead{ID: o.ID, Kind: o.Kind, Title: o.Title, Content: o.Content, ContentBytes: len(o.Content), Reference: o.Reference, Version: o.Version, ObservedAt: o.ObservedAt}
		if len(h.Content) > SourceHeadBytes {
			end := SourceHeadBytes
			for end > 0 && !utf8.RuneStart(h.Content[end]) { // do not cut a character in half
				end--
			}
			h.Content, h.ContentCut = h.Content[:end], true
		}
		out = append(out, h)
	}
	return out
}
