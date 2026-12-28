package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hayaenfj/shikii/internal/notebook"
	"github.com/hayaenfj/shikii/internal/rootfile"
	"github.com/hayaenfj/shikii/internal/store"
)

type workQuote struct {
	Ref  string `json:"ref"`
	Text string `json:"text"`
}
type workFact struct {
	Unknown bool        `json:"unknown,omitempty"`
	Summary string      `json:"summary,omitempty"`
	Quotes  []workQuote `json:"quotes,omitempty"`
}
type workObservation struct {
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Reference string `json:"reference,omitempty"`
	Version   string `json:"version,omitempty"`
	// source is set by shikii (never read from a request) on a source it writes about a work: its kind fixes the title and whether
	// evidence may cite it. Only workArchive sets it; an observation without it is the agent's (or the person's), and the
	// notebook refuses it under a title of a work source.
	source notebook.WorkSource
}

// workArchive is a source shikii writes about a work (a report, an archive of its state, a record of what the agent did): its
// title is its kind's.
func workArchive(k notebook.WorkSource, content, reference string) workObservation {
	return workObservation{Kind: "agent", Title: k.Title(), Content: content, Reference: reference, source: k}
}

type workNote struct {
	notebook.Draft
	Ref    string              `json:"ref,omitempty"`
	Target string              `json:"target,omitempty"`
	Edits  []notebook.TextEdit `json:"edits,omitempty"`
}
type workReview struct {
	Ref    string `json:"ref"`
	Answer string `json:"answer"`
	Reason string `json:"reason"`
}
type workMemory struct {
	Ref              string `json:"ref"`
	Result           string `json:"result"`
	Decision         string `json:"decision"`
	Evidence         string `json:"evidence"`
	CorrectionResult string `json:"correction_result,omitempty"`
}
type workMaintenance struct {
	Ref     string `json:"ref"`
	Reason  string `json:"reason"`
	Blocked bool   `json:"blocked,omitempty"`
}
type workDiscovery struct {
	Ref      string `json:"ref"`
	Context  string `json:"context"`
	Decision string `json:"decision"`
	Evidence string `json:"evidence"`
	CaseID   string `json:"case_id,omitempty"`
}
type workOutcome struct {
	Ref        string   `json:"ref"`
	Conditions string   `json:"conditions"`
	Action     string   `json:"action"`
	Failure    string   `json:"failure,omitempty"`
	Correction string   `json:"correction,omitempty"`
	Result     string   `json:"result"`
	Sources    []string `json:"sources"`
}
type workCompletion struct {
	Ref        string   `json:"ref,omitempty"`
	Sufficient *bool    `json:"sufficient,omitempty"`
	Changed    string   `json:"changed"`
	Checked    string   `json:"checked,omitempty"`
	Evidence   []string `json:"evidence,omitempty"`
	Remaining  string   `json:"remaining,omitempty"`
	// Coverage lists what the work examined and what it did not (the coverage ledger, work_coverage.go). It is saved with the result.
	Coverage []workCoverageRow `json:"coverage,omitempty"`
}
type workCompletionRef struct {
	ReviewGeneration uint64   `json:"review_generation,omitempty"`
	Unresolved       bool     `json:"unresolved,omitempty"`
	Signature        string   `json:"signature"`
	Ready            bool     `json:"ready"`
	Source           string   `json:"source"`
	Evidence         []string `json:"evidence,omitempty"`
}
type workRequest struct {
	fromHook          bool                   // Internal preparation whose complete reply is delivered by the prompt hook.
	responseSize      func(any) int          // Host transport sizing; never supplied by the caller.
	taskMax           int                    // The hook's bound on the delivered task, in characters as the hook writes it; 0 is none.
	taskMeasure       func(string) int       // How taskMax counts the task as the hook writes it: the agent's own count (hook_bound.go); nil is Claude Code's.
	leaveOutLast      bool                   // Internal: the bound may leave out its last fields (work_budget_tail.go). Only the hook sets it, after its two other tries were refused.
	MaxBytes          int                    `json:"max_bytes,omitempty"`
	Result            *workCompletion        `json:"result,omitempty"`
	Reading           *workReadingFeedback   `json:"reading,omitempty"`
	Trial             *workTrialRequest      `json:"trial,omitempty"`
	Comparison        *workComparisonRequest `json:"comparison,omitempty"`
	Reasoning         *workReasoning         `json:"reasoning,omitempty"`
	Assignment        *assignmentContext     `json:"assignment,omitempty"`
	Event             *assignmentEvent       `json:"event,omitempty"`
	SessionID         string                 `json:"session_id,omitempty"`
	TurnID            string                 `json:"turn_id,omitempty"`
	Query             string                 `json:"query,omitempty"`
	Request           string                 `json:"request,omitempty"`
	Proposal          string                 `json:"proposal,omitempty"`
	Conditions        string                 `json:"conditions,omitempty"`
	Cursor            string                 `json:"cursor,omitempty"`
	Receipt           string                 `json:"receipt,omitempty"`
	Agreed            *workFact              `json:"agreed,omitempty"`
	Open              *workFact              `json:"open,omitempty"`
	ContinuesPrevious *bool                  `json:"continues_previous,omitempty"`
	Observations      []workObservation      `json:"observations,omitempty"`
	Notes             []workNote             `json:"notes,omitempty"`
	Reviews           []workReview           `json:"reviews,omitempty"`
	Memory            []workMemory           `json:"memory,omitempty"`
	Reviewed          []string               `json:"reviewed,omitempty"`
	Maintenance       []workMaintenance      `json:"maintenance,omitempty"`
	Discoveries       []workDiscovery        `json:"discoveries,omitempty"`
	Outcomes          []workOutcome          `json:"outcomes,omitempty"`
}
type workReviewRef struct {
	Source string `json:"source"`
	Trace  string `json:"trace"`
}
type workMemoryRef struct {
	Source string `json:"source"`
	Key    string `json:"key"`
}
type workCapture struct {
	Archive  string           `json:"archive,omitempty"`
	Original *workObservation `json:"original,omitempty"`
	Ref      string           `json:"ref"`
	ID       string           `json:"id,omitempty"`
	At       time.Time        `json:"at"`
	Version  string           `json:"version"`
	// Source: the kind of a source shikii writes about the work (0 for an observation). The capture carries it so that a capture
	// that failed once is finished later as the same kind, and a report is noted in workState.Reports in the very save that gives
	// it a name (audit of 0.31.0: a later finish saved a report as an observation).
	Source notebook.WorkSource `json:"source,omitzero"`
}
type workItem struct {
	Ref      string   `json:"ref"`
	Kind     string   `json:"kind"`
	ID       string   `json:"id,omitempty"`
	Revision string   `json:"revision,omitempty"`
	Error    string   `json:"error,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}
type workReply struct {
	Plan       *planningReceipt `json:"plan,omitempty"`
	Reflection *reflectResult   `json:"reflection,omitempty"`
}
type workState struct {
	reviewingResult bool                                // Trusted ending persistence; never decoded from input.
	candidateCursor func(kept int) string               // This reply's search page: the cursor that continues after its first kept candidates; never saved.
	leaveOutLast    bool                                // The bound of this reply may leave out its last fields (workRequest.leaveOutLast); never saved.
	Loop            *workLoopState                      `json:"loop,omitempty"`
	Delivery        *workDeliveryState                  `json:"delivery,omitempty"`
	Result          *workCompletionRef                  `json:"result,omitempty"`
	NextPending     uint64                              `json:"next_pending,omitempty"`
	ActiveNote      string                              `json:"-"`
	Reasoning       *reasoningProgress                  `json:"reasoning,omitempty"`
	Collective      *workCollective                     `json:"collective,omitempty"`
	Replies         map[string]workReply                `json:"replies"`
	PendingOrigins  map[string]string                   `json:"pending_origins"`
	Nonce           string                              `json:"nonce"`
	At              time.Time                           `json:"at"`
	Standalone      bool                                `json:"standalone,omitempty"`
	HookPrepared    bool                                `json:"hook_prepared,omitempty"`
	Query           string                              `json:"query"`
	Task            string                              `json:"task,omitempty"`
	Current         string                              `json:"current,omitempty"`
	Pages           []string                            `json:"pages,omitempty"`
	Keys            map[string]string                   `json:"keys"`
	Sources         map[string]string                   `json:"sources"`
	Articles        map[string]store.KnowledgeReference `json:"articles"`
	Reviews         map[string]workReviewRef            `json:"reviews"`
	Memory          map[string]workMemoryRef            `json:"memory"`
	Maintenance     map[string]workMaintenanceRef       `json:"maintenance"`
	Reread          []string                            `json:"reread,omitempty"` // pages whose review was refused because they changed after they were read, and not recorded since (work_record_reread.go)
	Captures        map[string]workCapture              `json:"captures"`
	Saved           map[string]workItem                 `json:"saved"`
	Pending         map[string]notebook.Draft           `json:"pending"`
	PendingKeys     map[string]string                   `json:"pending_keys"`
	Expected        map[string]store.KnowledgeReference `json:"expected"`
	ObservedBase    int                                 `json:"observed_base,omitempty"` // observedN taken over from an interrupted request: new ones follow
	Reports         map[string]bool                     `json:"reports,omitempty"`       // sources this work wrote about itself (results, ending reviews): never its evidence, never handed over
	CoverageShown   []string                            `json:"coverage_shown,omitempty"`
	CoverageHandled []string                            `json:"coverage_handled,omitempty"` // sources of the results whose coverage was handled: newest first, at most workCoverageHandledMax (work_coverage.go)
	CoverageLeft    []string                            `json:"coverage_left,omitempty"`    // sources of the results whose row of remaining was given to the ledger: newest first, at most workCoverageHandledMax
	Resolved        map[string]string                   `json:"resolved,omitempty"`         // how each pending note ref this work saved was resolved (noteResolution)
	placedNow       map[string]bool                     // the pending note refs this record gave out; never saved
	citingEvidence  bool                                // a refusal names what evidence can cite, not every source; never saved
}
type workToken struct {
	Session string `json:"s"`
	Turn    string `json:"t"`
	Nonce   string `json:"n"`
}
type workResult struct {
	Procedure        *notebook.ProcedureStatus `json:"procedure,omitempty"`
	Storage          map[string]any            `json:"storage,omitempty"`
	NextAction       string                    `json:"next_action,omitempty"`
	Comparison       *workComparisonView       `json:"comparison,omitempty"`
	Reasoning        recordReasoning           `json:"reasoning"`
	Complete         bool                      `json:"complete"`
	ReviewComplete   *bool                     `json:"review_complete,omitempty"`
	Saved            []workItem                `json:"saved"`
	Errors           []workItem                `json:"errors,omitempty"`
	Pending          []any                     `json:"pending"`
	Plan             any                       `json:"plan,omitempty"`
	Reflection       any                       `json:"reflection,omitempty"`
	ProcedureReviews []workProcedureReview     `json:"procedure_reviews,omitempty"`
	LessonsToAssess  *workLessonsToAssess      `json:"lessons_to_assess,omitempty"` // lessons delivered during this request and not assessed yet
	Coverage         *workCoverageReply        `json:"coverage,omitempty"`          // the coverage rows of the recorded result, or how to send one when it left something in remaining
	MissedSearches   *workMissedSearches       `json:"missed_searches,omitempty"`   // searches of the wiki that found nothing since the work was prepared (work_missed.go)
	rereadLeft       int                       // how many pages still have to be read again (work_record_reread.go); next_action says so, never in the reply by itself
	gradeNext        string                    // what next_action adds for a grade left out of a complete record (workGradeNote.Next); never in the reply by itself
}

type workProcedureReview struct {
	notebook.MaintenanceTask
	Ref          string            `json:"ref"`
	Article      *notebook.Page    `json:"article,omitempty"`
	ArticleQuery map[string]string `json:"article_query,omitempty"`
}

func workHash(v any) string {
	data, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func workEncode(t workToken) string {
	b, _ := json.Marshal(t)
	return base64.RawURLEncoding.EncodeToString(b)
}

// errInvalidReceipt says what a receipt is and where it comes from: the call was refused with "invalid work receipt" alone when
// the receipt was left out, left as the help's <receipt>, or the hook's ids were sent to record instead (audit of 0.31.0).
var errInvalidReceipt = errors.New("invalid work receipt: pass the receipt of the reply of work prepare (prepare first, with the ids of the hook notice or with query and request)")

func workDecode(token string) (workToken, error) {
	var t workToken
	if len(token) > 1000 {
		return t, errInvalidReceipt
	}
	data, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || json.Unmarshal(data, &t) != nil || t.Session == "" || len(t.Session) > 200 || len(t.Turn) != 16 || len(t.Nonce) != 32 {
		return t, errInvalidReceipt
	}
	if workEncode(t) != token {
		return t, errors.New("the work receipt changed")
	}
	return t, nil
}

func openWorkSessions(root string) (*os.Root, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if err = r.Mkdir("sessions", 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	return planningSessionRoot(root)
}
func workLock(dir *os.Root, name string) (func(), error) {
	f, err := rootfile.OpenNoFollow(dir, name+".work.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("invalid work lock")
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("this work is being saved; retry the same request")
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}

// flockSessionWithin takes the lock of an open lock file, waiting at most wait (the callers pass hookLockWait, as long as a hook waits
// for it): the hooks hold it only for a short read, change and write.
func flockSessionWithin(f *os.File, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func writeWorkSession(dir *os.Root, name string, s *hookSession) error {
	data, err := encodeHookSession(s)
	if err != nil {
		return err
	}
	return writeWorkSessionBytes(dir, name, data)
}

func writeWorkSessionBytes(dir *os.Root, name string, data []byte) error {
	temp := ".work-" + store.NewTraceID() + ".tmp"
	if err := writeWorkTemp(dir, temp, data); err != nil {
		return err
	}
	defer dir.Remove(temp)
	return dir.Rename(temp, name)
}
func saveWorkState(dir *os.Root, name, scope, turn string, w *workState, install bool, checkpoints ...*workSessionCheckpoint) error {
	return saveWorkContext(dir, name, scope, turn, w, install, nil, checkpoints...)
}

func saveWorkContext(dir *os.Root, name, scope, turn string, w *workState, install bool, update func(*hookSession) error, checkpoints ...*workSessionCheckpoint) error {
	f, err := rootfile.OpenNoFollow(dir, name+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("invalid session lock")
	}
	if err = flockSessionWithin(f, hookLockWait); err != nil {
		return errors.New("the session record is being updated by a hook; retry")
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	s, err := readPlanningSession(dir, name)
	if err != nil {
		return err
	}
	if err = currentPlanningFrame(s, turn, scope); err != nil {
		return err
	}
	if !install && (s.Planning.Work == nil || s.Planning.Work.Nonce != w.Nonce) {
		return errors.New("the work receipt is no longer current; prepare again")
	}
	if update != nil {
		if err = update(s); err != nil {
			return err
		}
	}
	if w.Reasoning != nil {
		syncReasoningCaptures(w)
		if w.Reasoning.TurnID != turn {
			return errors.New("reasoning belongs to another turn")
		}
		if !install && reasoningMaterial(s.Planning.Work) != reasoningMaterial(w) {
			w.Reasoning.Generation++
			if s.RitualRecovery != nil && !s.RitualRecovery.Pending {
				s.RitualRecovery = nil
			}
		}
		if w.reviewingResult && w.Result != nil && w.Result.Ready {
			w.Result.ReviewGeneration = w.Reasoning.Generation
		}
		s.Reasoning = w.Reasoning
	}
	retainCollectiveSeen(s, w)
	s.Planning.Work = w
	var checkpoint *workSessionCheckpoint
	if len(checkpoints) > 0 {
		checkpoint = checkpoints[0]
	}
	if err := writeWorkCheckpoint(dir, name, s, checkpoint); err != nil {
		if errors.Is(err, errHookSessionCapacity) && w.Reasoning != nil && (len(w.Reasoning.RequiredNotes) > 0 || len(w.Reasoning.PendingCaptures) > 0 || trialPendingCount(w.Reasoning) > 0 || pendingResultCount(w.Reasoning) > 0 || pendingWorkProcedure(w)) {
			book := notebook.Book{Root: filepath.Dir(dir.Name()), Scope: scope}
			if recoveryErr := archiveWorkCapacity(book, s); recoveryErr != nil {
				// Keep original note/capture payloads in the compact turn state
				// when the source store itself cannot accept the archive. A new
				// preparation must recover them before completion is available.
				s.Reasoning, s.Planning.Work = w.Reasoning, nil
				if saveErr := writeWorkSession(dir, name, s); saveErr != nil {
					return fmt.Errorf("%w; recovery could not archive or save the required work: %v; %v", err, recoveryErr, saveErr)
				}
				return fmt.Errorf("%w; the receipt was retired with required work retained, but its archive failed: %v", err, recoveryErr)
			}
			if recoveryErr := writeWorkSession(dir, name, s); recoveryErr != nil {
				return fmt.Errorf("%w; recovery could not save the required work: %v", err, recoveryErr)
			}
		}
		return err
	}
	return nil
}
func loadWorkState(dir *os.Root, scope string, t workToken) (*workState, string, error) {
	name := filepath.Base(sessionPath("", t.Session))
	s, err := readPlanningSession(dir, name)
	if err != nil {
		return nil, name, err
	}
	if s.Scope == scope && s.TurnID != t.Turn && s.Planning != nil && s.Planning.Work != nil && s.Planning.Work.Nonce == t.Nonce {
		// The work is the current one and only the request id differs: an agent changed the receipt while copying it (OpenCode
		// 2.3.0, 2026-11-15), so no newer request started.
		return nil, name, errors.New("this receipt was changed while copying: its work is the current one but its request id is not; send the receipt exactly as prepare returned it")
	}
	if err = currentPlanningFrame(s, t.Turn, scope); err != nil {
		return nil, name, err
	}
	w := s.Planning.Work
	switch { // the refusal says which: an agent holding a replaced receipt needs the latest one, not another guess
	case w == nil || w.Nonce != t.Nonce:
		return nil, name, errors.New("the work receipt is expired or no longer current: a later work prepare or hook plan query for this request replaced it; use the receipt of the latest work prepare, or prepare again")
	case time.Since(w.At) > hookSessionTTL || time.Since(w.At) < -time.Minute:
		return nil, name, errors.New("the work receipt is expired or no longer current: it is older than the session limit; prepare again")
	}
	return w, name, nil
}
func runWork(root, scope, operation string, req workRequest) (any, error) {
	encoded, _ := json.Marshal(req)
	if len(encoded) > 1<<20 || scope == "" {
		return nil, errors.New("work input must fit 1 MiB in this project")
	}
	if req.Assignment != nil {
		return runAssignmentWork(root, scope, operation, req)
	}
	if req.Event != nil {
		return nil, errors.New("an event needs its prepared assignment")
	}
	switch operation {
	case "prepare":
		out, err := prepareWork(root, scope, req)
		if req.Receipt != "" {
			return out, err // extendWork has shown the prepare that goes on, with the query in force
		}
		return out, withPrepareForm(err, req)
	case "record":
		return recordWork(root, scope, req)
	}
	return nil, errors.New("work operation must be prepare or record")
}

func prepareWork(root, scope string, req workRequest) (out any, err error) {
	if _, e := workOutputBudget(req.MaxBytes); e != nil {
		return nil, e
	}
	depth, err := preparationDepth(req.Reasoning)
	if err != nil {
		return nil, err
	}
	if sent := workContentFields(req); len(sent) > 0 {
		return nil, fmt.Errorf("prepare reads context; send content with record (prepare was sent %s)", strings.Join(sent, ", "))
	}
	if req.Receipt != "" {
		return extendWork(root, scope, req)
	}
	if req.Proposal != "" || req.Conditions != "" || req.Cursor != "" {
		return nil, errors.New("prepare once, then pass its receipt to add a search, proposal or current conditions")
	}
	switch { // the refusal names which bound was passed: before, one sentence stood for all four
	case strings.TrimSpace(req.Query) == "":
		return nil, errors.New("prepare needs topic words in query (at most 1500 bytes) and bounded task text")
	case len(req.Query) > requestMax:
		return nil, fmt.Errorf("prepare needs topic words in query of at most %d bytes (got %d) and bounded task text", requestMax, len(req.Query))
	case len(req.Request) > 16000:
		return nil, fmt.Errorf("prepare needs topic words and bounded task text: request takes at most 16000 bytes (got %d); state the task in a few sentences", len(req.Request))
	case len(req.SessionID) > 200:
		return nil, errors.New("prepare needs topic words and bounded task text: session_id takes at most 200 bytes")
	}
	dir, err := openWorkSessions(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	standalone := req.SessionID == "" && req.TurnID == ""
	if !standalone && (req.SessionID == "" || len(req.TurnID) != 16) {
		return nil, fmt.Errorf("pass both session_id and turn_id from this request's hook, or leave both out and send %s", prepareForm(req.Query, false))
	}
	if standalone {
		req.SessionID = "work-" + store.NewTraceID()
		req.TurnID = store.NewTraceID()
	}
	name := filepath.Base(sessionPath(root, req.SessionID))
	unlock, err := workLock(dir, name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var planningContext any
	var s *hookSession
	var contextRevision string
	if standalone {
		s = &hookSession{Scope: scope, TurnID: req.TurnID, At: time.Now(), Planning: &planningFrame{TurnID: req.TurnID, At: time.Now(), Sources: map[string]string{}}}
		if err = writeWorkSession(dir, name, s); err != nil {
			return nil, err
		}
		// A preparation without hook ids makes a session record of its own before it knows that the reply fits. When it is
		// refused, no receipt names that record: it is taken away again (the CLI's widening ran the preparation up to three
		// times and each refused attempt left one, until the cleaning after seven days: audit of 0.31.0).
		defer func() {
			if err != nil {
				dir.Remove(name)
				dir.Remove(name + ".work.lock")
			}
		}()
		contextRevision = workHash(s.Planning)
	} else {
		value, e := runPlanning(root, scope, "query", planningRequest{SessionID: req.SessionID, TurnID: req.TurnID, Query: req.Query, workPrepare: true})
		if e != nil {
			return nil, e
		}
		staged := value.(stagedPlanningQuery)
		s, contextRevision, planningContext = staged.Session, staged.Revision, staged.Notice
		if req.fromHook && s.Planning.Work != nil {
			return nil, errors.New("this request was already prepared; keep its existing receipt")
		}
		if err := archiveReasoningPending(notebook.Book{Root: root, Scope: scope}, s); err != nil {
			return nil, err
		}
	}
	if previous := s.Planning.Work; previous != nil {
		previous.Reasoning = cloneReasoning(s.Reasoning)
		if previous.Reasoning != nil {
			if err := bindReasoningOwner(previous.Reasoning, req.SessionID); err != nil {
				return nil, err
			}
			token := workToken{Session: req.SessionID, Turn: req.TurnID, Nonce: previous.Nonce}
			commit := workCommitter(func(action func() error) error { return commitWorkTurn(dir, name, scope, token, action) })
			if err := preserveReasoningHistory(notebook.Book{Root: root, Scope: scope}, previous, true, commit); err != nil {
				return nil, err
			}
		}
	}
	w := &workState{Replies: map[string]workReply{}, Nonce: store.NewTraceID() + store.NewTraceID(), At: time.Now().UTC(), Standalone: standalone, Query: req.Query, Current: s.Planning.Sources["current_user"], Pages: s.Planning.KnowledgePages, Keys: map[string]string{}, Sources: map[string]string{}, Articles: map[string]store.KnowledgeReference{}, Reviews: map[string]workReviewRef{}, Memory: map[string]workMemoryRef{}, Maintenance: map[string]workMaintenanceRef{}, Captures: map[string]workCapture{}, Saved: map[string]workItem{}, Pending: map[string]notebook.Draft{}, PendingKeys: map[string]string{}, PendingOrigins: map[string]string{}, Expected: map[string]store.KnowledgeReference{}}
	w.HookPrepared = req.fromHook && s.Planning.Work == nil
	w.leaveOutLast = req.leaveOutLast
	handover, again := s.Planning.Handover, false // the references of the request this one interrupted
	if previous := s.Planning.Work; previous != nil {
		// This request prepared again (the agent no longer held the receipt). The new receipt keeps what the earlier one read,
		// observed and wrote, as after an interruption, and the names of its observations are not given out again. What the work
		// reported about itself stays noted: a report of the earlier preparation is no evidence under the new receipt either.
		if h := handoverOf(previous); h != nil {
			handover, again = h, true
		}
		for id := range previous.Reports {
			markReport(w, id)
		}
	}
	if handover != nil {
		// A record written before reports were noted (0.30.8) hands its reports over as observations: they are known by what they
		// are, noted here and not handed on.
		for ref, id := range handover.Sources {
			if workReportSource(notebook.Book{Root: root, Scope: scope}, id) {
				markReport(w, id)
				delete(handover.Sources, ref)
			}
		}
	}
	carried := takeOver(w, handover)
	if carried != nil && again {
		carried["next_action"] = "This request was prepared before. The references of that preparation are valid with this receipt: cite the pages and the saved sources without reading them again, and edit the pages it did not edit. A page it edited is read again before another edit (prepare with this receipt and query lesson:<id>). Record with this receipt."
	}
	w.Reasoning = cloneReasoning(s.Reasoning)
	if w.Reasoning == nil {
		w.Reasoning = &reasoningProgress{TurnID: req.TurnID, Required: !standalone}
	}
	if depth != "" {
		w.Reasoning.AttentionDepth = depth
	}
	if w.Reasoning.PreparedAt.IsZero() {
		w.Reasoning.PreparedAt = w.At
	}
	w.Result = w.Reasoning.Result
	if w.Result != nil && w.Result.Source != "" {
		w.Sources["result"] = w.Result.Source
	}
	restoreReasoningCaptures(w)
	if err := bindReasoningOwner(w.Reasoning, req.SessionID); err != nil {
		return nil, err
	}
	conversation, conversationContext := preparedWorkConversation(s, w, req.TurnID)
	knowledge := initialPlanningKnowledge(s, w)
	book, err := (notebook.Book{Root: root, Scope: scope}).PrepareReadSnapshot()
	if err != nil {
		return nil, err
	}
	var knowledgeContext map[string]any
	var knowledgeQuery map[string]any
	if standalone {
		view, after, e := book.QueryPageCursors(req.Query, "")
		if e != nil {
			return nil, e
		}
		w.candidateCursor = after
		// A query "lesson:<id>" returns the article whatever its state; one a work withdrew or a person deleted is not handed out.
		var notRead []string
		if view.Lessons, e = keepHandedOut(book, view.Lessons, &notRead); e != nil {
			return nil, e
		}
		if note := notReadNotice(notRead); note != "" {
			planningContext = note
		}
		view.Lookup, e = book.RecordLookup(req.Query, view.Lessons)
		if e != nil {
			return nil, e
		}
		knowledgeContext, e = preparedKnowledgeContext(view, req.Query)
		if e != nil {
			return nil, e
		}
		knowledgeQuery = map[string]any{"operation": "query", "query": req.Query}
		if view.NextCursor != "" {
			knowledgeQuery["cursor"] = view.NextCursor
		}
		for _, p := range view.Lessons {
			ref := "knowledge" + strconv.Itoa(len(knowledge)+1)
			w.Articles[ref] = store.KnowledgeReference{ID: p.ID, Revision: p.Revision}
			knowledge = append(knowledge, map[string]any{"ref": ref, "id": p.ID, "revision": p.Revision, "article": p, "body_included": true, "query": map[string]any{"operation": "query", "query": "lesson:" + p.ID + "@" + p.Revision}})
		}
	}
	reflection, err := reflectQueryBook(book, reflectHeadsMax, workViewer(w, req.SessionID))
	if err != nil {
		return nil, err
	}
	if req.Assignment != nil && req.Assignment.EvidenceScope != "" {
		// Scoped hosts receive bounded peer reports through teamwork. Raw
		// reflection observations have no execution scope, so require an
		// explicit source read instead of automatically mixing their originals.
		reflection.Observations = nil
	}
	pending, evidence, maintenance := prepareWorkReflection(book, w, reflection)
	task, taskContext, err := preparedWorkTask(s, w, req)
	if err != nil {
		return nil, err
	}
	if standalone {
		w.Task = task
	}
	delivered := task
	if req.taskMax > 0 {
		delivered = deliveredTaskHead(task, taskContext, req.taskMax, req.taskMeasure)
	}
	quoted := map[string]string{}
	stage := ""
	if req.Assignment != nil {
		stage = req.Assignment.Stage
	}
	attention, err := prepareReadingAttention(book, w, knowledge, req.Query, stage)
	if err != nil {
		return nil, err
	}
	if err = focusWorkKnowledge(book, knowledge, req.Query, req.Query+" "+task, quoted, &attention); err != nil {
		return nil, err
	}
	var read []store.KnowledgeReference
	attention.Loop = prepareWorkLoop(book, w, req, knowledge, quoted, task, stage)
	attention.Procedure = procedureAttention(w)
	trackWorkReading(w, knowledge, attention, req.Query, task, stage)
	var memoryUpgrade map[string]any
	if req.Assignment == nil {
		var upgradeRead []store.KnowledgeReference
		if req.Query == memoryOptimizeQuery {
			if e := book.ReopenMemoryUpgrade(); e != nil {
				return nil, e
			}
		}
		memoryUpgrade, upgradeRead, err = prepareMemoryUpgrade(book, w, quoted, isMemoryUpgradeQuery(req.Query))
		if err != nil {
			return nil, err
		}
		read = append(read, upgradeRead...)
	}
	reflectionContext, err := preparedReflectionContext(reflection, attention.Depth == "brief")
	if err != nil {
		return nil, err
	}
	if workContextSize(map[string]any{"conversation": conversation, "conversation_context": conversationContext}) > workSourceBudget {
		return nil, errors.New("the conversation context exceeds the preparation budget; read the original host conversation and use the individual planning operations")
	}
	collective, err := preparedCollective(book, w, s.KnowledgeSeen, knowledge)
	if err != nil {
		return nil, err
	}
	reply := map[string]any{"memory_upgrade": memoryUpgrade, "reading": w.Reasoning.Reading, "attention": attention, "reasoning": currentReasoningView(book, w.Reasoning), "planning_required": !standalone && !s.Planning.ReasoningOnly, "collective": collective, "receipt": workEncode(workToken{req.SessionID, req.TurnID, w.Nonce}), "task": delivered, "task_context": taskContext, "agent_supplied_task": standalone, "conversation": conversation, "conversation_context": conversationContext, "context_notice": planningContext, "knowledge": knowledge, "knowledge_context": knowledgeContext, "knowledge_query": knowledgeQuery, "pending": pending, "reflection_context": reflectionContext, "more_pending": reflection.MorePending, "observations": evidence, "maintenance": maintenance, "how_to_record": compactWorkHowTo}
	if carried != nil {
		reply["carried"] = carried
	}
	if standalone { // no hook recorded a request, so there is no current to cite
		reply["how_to_record"] = compactHowToRecord(w)
	} else if w.HookPrepared {
		reply["how_to_record"] = strings.Replace(compactWorkHowTo, "with this receipt", "with the hook's session_id/turn_id (or this receipt)", 1)
	}
	if coverage := preparedCoverage(root, scope); coverage != nil {
		reply["coverage"] = coverage
	}
	read, err = limitWorkPreparation(book, w, reply, quoted, req.MaxBytes, req.responseSize)
	if err != nil {
		if req.fromHook {
			err = &hookRefusal{err: err, reply: reply} // the same message; the hook's log names what was left at the refusal
		}
		return nil, err
	}
	if reply["coverage"] != nil { // the areas this reply names, after the bound: the result this work records takes over those made from remaining. A bound that left coverage out handed it none, and a row it did not name stays open
		w.CoverageShown = coverageAreasNamed(reply["coverage"])
	}
	initialWorkReading(s, w, knowledge, quoted)
	rememberWorkMetadata(w, reply)
	if err = saveWorkContext(dir, name, scope, req.TurnID, w, true, func(current *hookSession) error {
		if err := book.ValidateRead(); err != nil {
			return err
		}
		if workHash(current.Planning) != contextRevision {
			return errors.New("the planning context changed while preparing; prepare again")
		}
		current.Planning.Sources, current.Planning.Knowledge, current.Planning.KnowledgePages = s.Planning.Sources, s.Planning.Knowledge, s.Planning.KnowledgePages
		return retainWorkKnowledge(current, w, quoted, read)
	}); err != nil {
		return nil, err
	}
	recoverPreparedProcedure(root, scope, dir, name, w, workToken{req.SessionID, req.TurnID, w.Nonce}, reply)
	if err = limitRecoveredPreparation(reply, req.MaxBytes, req.responseSize); err != nil {
		return nil, err
	}
	return reply, nil
}

const workHowToRecord = "Optional reading:{check,sufficient,evidence:[captured refs]} reports checked reading quality against automatically measured knowledge bytes and full recoveries. Inspect attention.learning for a candidate or adopted depth; compare with focused on another task using the same check. An omission retracts that default. Recover an interrupted reading with reading:{ref} only. Never invent quality reports. Prepare may use reasoning:{depth:brief|focused|deep} alone as a reading intent, never a saved start. Optional trial:{plan:{case,question,expected,method,conditions,decision,effort:small|medium|large,evidence}} then trial:{ref,result:{assessment:supports|challenges|inconclusive,observed,evidence,measurements?}} records an actual check. Cite challenged results by trial ref in the next judgment. comparison:{before,after,reason} compares matched saved executions; ref-only retries recover pending captures. reasoning.depth:brief|focused|deep and next_trial refine reading and the next check. No trial is required without a decision-changing uncertainty. reasoning:{phase:start|update|finish,focus,assessment:revise|retain|unresolved,reason,evidence:[current|knowledgeN|observedN|newN],next_action,result?}: save a concise evidence-linked judgment at start, update it when work changes the premise, and finish with the checked result. Do not report private deliberation. Retaining an approach and evidence gaps are valid; do not invent discoveries or experiments. New saved work evidence reopens finish. Resolve failed/pending notes first. This is not permission, success or a human truth. Use record with this receipt and the content you judged. agreed/open: {summary,quotes:[{ref,text}]} or {unknown:true}; open defaults to unknown; continues_previous: true only for a continuation with no new request, false for an addition, omit when unsure. Keep summaries within 600 bytes, with 1-3 verbatim quotes of at most 240 bytes each. Quote current/previous human words for agreement. reviews:[{ref,answer:yes|no|unknown,reason}], memory:[{ref,result,decision,evidence,correction_result?}], reviewed:[source/evidence refs] when no lasting lesson; knowledgeN confirms inspected initial evidence, changeN acknowledges only the inspected change, never usefulness. observations:[{kind,title,content,reference?,version?}] become immutable sources with time and recording version supplied; new1 names the first observation in this call. notes:[{title,lesson,body,applies_to,kind,scene,sources:[refs],target?,edits?}]. For a read article use target knowledgeN and exact edits and/or passages:[{role,quote,conditions,reason}]; metadata and revisions are retained. Read orientation before mixed chronology; unclassified text and changed premises remain unresolved. For a new note placement runs internally; if uncertain, read the returned candidates and resubmit that note with target new or a returned article ref and edits. Add knowledge mid-work with prepare:{receipt,query} (optional cursor), or pass proposal for consult or conditions for reuse. Keep the returned article refs and the same receipt. Record evidenced discoveries:[{ref,context,decision,evidence,case_id?}]. Record procedure executions with outcomes:[{ref,conditions,action,failure?,correction?,result,sources:[observation refs]}]; this reports an outcome, never success or a truth. Handle procedure_reviews by checking current text, correction and evidence, then save a supported note. Notes return updated procedure_reviews; check the change and complete review with maintenance:[{ref,reason}] using that latest ref. An edit alone does not complete review; old refs are refused. With no edit, save the checked reason with the original ref. Check complete, errors and pending; resend corrected content with the same receipt. Read/saved is never helpfulness, permission or human truth."

func cmdWork(args []string) error {
	if helpAsked(args, 2) {
		return printAgentUsage("work")
	}
	if problem, ok := operationProblem("work", []string{"prepare", "record"}, args); !ok {
		return usageRefusal("work", problem)
	}
	data, err := io.ReadAll(io.LimitReader(stdin, (8<<20)+1))
	if err != nil || len(data) > 8<<20 {
		return errors.New("work JSON transport exceeds 8 MiB")
	}
	if noJSON(data) {
		return emptyInputRefusal("work", "work "+args[0])
	}
	var req workRequest
	err, extra := decodeStrictObject(data, &req)
	if err != nil {
		return err // the reader's own words: where the JSON is malformed, not encoding/json's
	}
	if extra {
		return errors.New("work takes exactly one JSON object")
	}
	cliDefault := args[0] == "prepare" && req.MaxBytes == 0
	if cliDefault {
		req.MaxBytes = cliPrepareBytes
	}
	root, scope, err := agentProjectStore()
	if err != nil {
		return err
	}
	result, err := runWork(root, scope, args[0], req)
	if cliDefault {
		// The person's request itself does not fit the CLI's own default (a request of 27 KB): the call the notice asks for was
		// refused and the agent held no receipt (audit of 0.31.0). A task is never cut, so the default widens: to the bound of
		// the other entries, and for a request that does not fit that either (60 KB and more; the hook keeps 64 KiB of it) to the
		// largest bound a caller can name. The receipt still comes first in the reply. A refused preparation saves nothing, and
		// the source it may write before the refusal has the same content and so the same id in the next attempt.
		other, _ := workOutputBudget(0)
		for _, wider := range []int{other, workSourceBudget * 3} {
			if err == nil || !strings.Contains(err.Error(), "exceed max_bytes") {
				break
			}
			req.MaxBytes = wider
			result, err = runWork(root, scope, args[0], req)
		}
	}
	if err != nil {
		return err
	}
	return writeReply(stdout, result)
}
