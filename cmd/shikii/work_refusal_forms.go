package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// errWorkArticleLimit is the refusal of a work that holds 64 article revisions. The articles a work reads are kept in its session
// record with their text (retainWorkKnowledge), so the count is what keeps that record small, and the batches of a memory upgrade count
// like any others: the refusal carries the prepare that goes on (withPrepareForm, added where the query in force is known).
var errWorkArticleLimit = errors.New("this work has reached its 64 article-revision limit; prepare a new context")

// prepareFormQueryMax is the longest query a refusal repeats in the form it shows, counted as the form shows it (JSON writes a control
// character in six bytes and a quote in two, so the length as sent says little); a longer one is left for the agent to write.
const prepareFormQueryMax = 100

// upgradeRequest is the task a refusal writes into the prepare that goes on with the memory upgrade.
const upgradeRequest = "Review the next batch of the memory upgrade."

// prepareForm is a prepare that starts a work of its own, as one JSON object: no ids and no receipt. It repeats the query in force (the one the call sent, or the one a receipt-only call inherited)
// and leaves the task for the agent to write, except for the memory upgrade, whose task is known. A form that goes on with a work (goOn)
// asks the upgrade to continue, never to start again: the query memory-optimize reviews every article again.
func prepareForm(query string, goOn bool) string {
	query = strings.TrimSpace(query)
	form := map[string]string{"query": query, "request": "<the task>"}
	switch {
	case isMemoryUpgradeQuery(query):
		form["request"] = upgradeRequest
		if goOn {
			form["query"] = "memory-upgrade"
		}
	case query == "" || len(formJSON(query))-2 > prepareFormQueryMax: // the two quotes around the text are not the query
		form["query"] = "<topic words>"
	}
	return formJSON(form)
}

// formJSON is v (a string, or a map of strings) as JSON, as a refusal shows it.
func formJSON(v any) string {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // "<the task>" stays as it reads
	_ = enc.Encode(v)        // a string and a map of strings always encode
	return strings.TrimSpace(out.String())
}

// withPrepareForm adds to the refusal of a work that holds as many article revisions as it may the prepare that goes on, with the values
// the work knows. The memory upgrade keeps its progress on its own, so the new context takes up where the old one stopped.
func withPrepareForm(err error, req workRequest) error {
	if !errors.Is(err, errWorkArticleLimit) {
		return err
	}
	return fmt.Errorf("%w: send prepare with %s and no receipt; its reply gives the receipt of the new context", err, prepareForm(req.Query, true))
}
