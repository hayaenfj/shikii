package main

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"github.com/hayaenfj/shikii/internal/decide"
	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
	"github.com/hayaenfj/shikii/internal/systemone"
)

// hookEndpoints are where the hook sends: only to a decision model somebody named. A key names TypeSafe's Jev, and the choice "local"
// (the project's, else SHIKII_MODEL: modelChoiceFor) names the local model. With neither the hooks ask nothing, not even a local model
// that happens to be running (decided 2026-12-14: most of the built-in questions changed no result, so a model is no longer a
// requirement). With a key and no choice the local model stays the second endpoint, as before. The first one that can send, in the
// spec's send_to order, is used. store is the project's store.
func hookEndpoints(store string) []decide.Endpoint {
	var eps []decide.Endpoint
	choice := modelChoiceFor(store)
	key := hostedKey()
	if key != "" && choice != "local" {
		eps = append(eps, decide.Endpoint{Kind: "hosted", Client: systemone.New(hookHostedURL, key, "jev-latest")})
	}
	if choice == "local" || (choice != "hosted" && (key != "" || flagNamesLocal)) {
		eps = append(eps, decide.Endpoint{Kind: "local", Client: systemone.New(hookLocalURL, "", "jev-latest")})
	}
	return eps
}

// flagNamesLocal: this process is a serve a person started with --local (Docker's compose, or by hand). That flag names the local
// model for the process, as it did before a model had to be named; the page a hook starts and the MCP server carry --local every
// time, so theirs names nothing.
var flagNamesLocal bool

// asksModel reports whether the hooks of the project of store ask a decision model at all: a key is set, or local was chosen.
func asksModel(store string) bool {
	return len(hookEndpoints(store)) > 0
}

// usesHosted reports whether the decisions of the project of store use Jev (a key is set and neither the project nor SHIKII_MODEL
// chose local). An empty store asks about the machine (SHIKII_MODEL alone).
func usesHosted(store string) bool {
	return hostedKey() != "" && modelChoiceFor(store) != "local"
}

// hookDecide decides with the project's spec, maps the band to behaviour and records it. Without a line the band never becomes act (= the shadow period).
// Human notices and record explanations may include the configured language; agent instructions remain English.
func hookDecide(agent, specID string, inputs map[string]string, project string, originals ...map[string]string) (*decide.Decision, hookOut, error) {
	return hookDecideWithCommit(agent, specID, inputs, project, nil, originals...)
}

func hookDecideWithCommit(agent, specID string, inputs map[string]string, project string, commit workCommitter, originals ...map[string]string) (*decide.Decision, hookOut, error) {
	if commit == nil {
		commit = func(action func() error) error { return action() }
	}
	if !asksModel(agent) {
		return nil, hookOut{}, nil // no decision model was named: nothing is asked, recorded or logged
	}
	sp, err := spec.Load(hookSpecPath(agent, specID))
	if err != nil {
		return nil, hookOut{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookDecideTimeout)
	defer cancel()
	d, err := decide.Decide(ctx, sp, inputs, decide.Session{}, hookEndpoints(agent))
	if err != nil {
		return nil, hookOut{}, err
	}
	st := store.Store{Dir: agent}
	attachReceipt(sp, st, d)
	l := localize(sp, d, hookLang())
	out := hookOutcome(specID, d, l)
	if d.Band == decide.Discard && sp.Type == spec.Noul && !discardTrusted(sp, d) {
		out = hookOut{} // the confident "no" was not right often enough when the line was drawn (0.10)
	}
	page := pageRef(feedbackScope(filepath.Dir(agent))) // absolute: MCP started with --store .shikii would look up and start a second page under "."
	out.Context = strings.ReplaceAll(out.Context, hookPageURL+"/", page)
	out.System = strings.ReplaceAll(out.System, hookPageURL+"/", page)
	out.RecordMessage = strings.ReplaceAll(out.RecordMessage, hookPageURL+"/", page)
	out.Context, out.System, out.RecordMessage = pageNotUpInJapaneseLines(out.Context), pageNotUpInJapaneseLines(out.System), pageNotUpInJapaneseLines(out.RecordMessage) // an English line and a Japanese line each say it in their language
	if d.Band != decide.Abstain {
		rec := recordOf(sp, d, inputs)
		rec.ReviewPending = store.ReviewSpec(specID)
		rec.Project = project                                                         // which work the decision belongs to (a marker to separate on the page and in status. Not an input, so the hash does not change)
		if l.Lang != "" && (l.Question != "" || l.Top != "" || out.message() != "") { // no display with only the language (nothing to read)
			rec.Display = &store.RecordDisplay{Lang: l.Lang, Question: l.Question, Top: l.Top, Message: out.message()}
		}
		if e := commit(func() error {
			if e := recordDecisionRec(st, sp, d, rec); e != nil {
				return e
			}
			for _, text := range originals {
				if e := st.SaveRecordText(rec, text); e != nil {
					return e
				}
			}
			return nil
		}); e != nil {
			return nil, hookOut{}, e
		}
	}
	return d, out, nil
}

// discardTrusted reports whether the line the decision used put real "no" answers below ask at least as often as act asks of the
// confident side (measured when the line was drawn; PrecisionAtDiscard).
func discardTrusted(sp *spec.Spec, d *decide.Decision) bool {
	rs := sp
	if d.Rung == "context" && sp.ContextSpec() != nil {
		rs = sp.ContextSpec()
	}
	c := rs.CalibrationFor(d.Model)
	return c != nil && c.PrecisionAtDiscard >= sp.Thresholds.Act
}

// hookDecideAll asks several specs with the same input in parallel (waiting for each in turn inside one hook gets close to the timeout).
// Returned in specIDs order. A spec not asked (skipped) is nil.
func hookDecideAll(agent string, specIDs []string, inputs map[string]string, project string, skip func(id string) bool, originals ...map[string]string) ([]*decide.Decision, []hookOut, error) {
	return hookDecideAllWithCommit(agent, specIDs, inputs, project, skip, nil, originals...)
}

func hookDecideAllWithCommit(agent string, specIDs []string, inputs map[string]string, project string, skip func(id string) bool, commit workCommitter, originals ...map[string]string) ([]*decide.Decision, []hookOut, error) {
	ds := make([]*decide.Decision, len(specIDs))
	outs := make([]hookOut, len(specIDs))
	errs := make([]error, len(specIDs))
	var wg sync.WaitGroup
	for i, id := range specIDs {
		if (skip != nil && skip(id)) || hookSkipsStopped(agent, id, inputs) {
			continue
		}
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			ds[i], outs[i], errs[i] = hookDecideWithCommit(agent, id, inputs, project, commit, originals...)
			if ds[i] != nil {
				resumeOnNewModel(agent, id, ds[i].Model)
			}
		}(i, id)
	}
	wg.Wait()
	var firstErr error
	for _, e := range errs {
		if e != nil && firstErr == nil {
			firstErr = e
		}
	}
	return ds, outs, firstErr
}

// langCodes maps Claude Code's `language` setting → a language code (the README's 15 languages). English and unknown are "" (nothing alongside).
var langCodes = map[string]string{
	"japanese": "ja", "日本語": "ja", "chinese": "zh", "simplified chinese": "zh", "简体中文": "zh", "traditional chinese": "zh-TW", "繁體中文": "zh-TW",
	"korean": "ko", "한국어": "ko", "german": "de", "deutsch": "de", "spanish": "es", "español": "es", "french": "fr", "français": "fr",
	"italian": "it", "italiano": "it", "portuguese": "pt-BR", "português": "pt-BR", "russian": "ru", "русский": "ru", "ukrainian": "uk", "українська": "uk",
	"polish": "pl", "polski": "pl", "turkish": "tr", "türkçe": "tr", "vietnamese": "vi", "tiếng việt": "vi", "indonesian": "id", "bahasa indonesia": "id",
}
