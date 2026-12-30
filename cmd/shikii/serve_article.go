package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// articleReply is the saved page with the save's warnings beside it. The page's own fields are unchanged (a save with no warning has no "warnings" key),
// and the warnings are not a field of Page, because Page's fields go into its revision.
type articleReply struct {
	notebook.Page
	Warnings []string `json:"warnings,omitempty"`
}

func (s *server) handleArticle(w http.ResponseWriter, r *http.Request) {
	if !acceptJSONPost(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	var change notebook.Change
	data, err := io.ReadAll(r.Body)
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		writeErr(w, 413, errors.New("article request exceeds 128 KiB"))
		return
	}
	if err != nil {
		writeErr(w, 400, errors.New("invalid article request"))
		return
	}
	if err := checkJSONText(data); err != nil { // as the other readers of a JSON body: a byte that is not UTF-8 is not saved as U+FFFD
		writeErr(w, 400, err)
		return
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&change); err != nil {
		writeErr(w, 400, errors.New("invalid article request"))
		return
	}
	if err := duplicateKeyError(data, &change); err != nil {
		writeErr(w, 400, err)
		return
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		writeErr(w, 400, errors.New("article request must contain exactly one JSON object"))
		return
	}
	book := notebook.Book{Root: s.o.storeDir, Scope: s.o.projectScope}
	if change.Action == "reconcile" {
		plan, err := book.ReconcileChange(change)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, plan)
		return
	}
	p, warnings, err := book.Manage(change)
	if err != nil {
		code := 400
		if errors.Is(err, notebook.ErrArticleConflict) {
			code = 409
		}
		if errors.Is(err, notebook.ErrArticleMissing) {
			code = 404
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, 200, articleReply{Page: p, Warnings: warnings})
}
