package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/hayaenfj/shikii/internal/decide"
	"github.com/hayaenfj/shikii/internal/spec"
)

func (s *server) handleDecide(w http.ResponseWriter, r *http.Request) {
	if !acceptJSONPost(w, r) {
		return
	}
	var req struct {
		Spec    string            `json:"spec"`
		Inputs  map[string]string `json:"inputs"`
		Tainted bool              `json:"tainted"`
		Record  *bool             `json:"record"`
	}
	if err := decodeObject(r.Body, &req); err != nil { // the reader's words for what it cannot read (shikii_decide reaches this entry)
		writeBodyErr(w, err)
		return
	}
	sp, err := s.spec(req.Spec)
	if errors.Is(err, errNotFound) {
		writeUnknownSpec(w, req.Spec)
		return
	} else if err != nil {
		writeErr(w, 500, err)
		return
	}
	d, ok := s.askModel(w, r, sp, req.Inputs, req.Tainted)
	if !ok {
		return
	}
	attachReceipt(sp, s.st, d)
	if (req.Record == nil || *req.Record) && d.Band != decide.Abstain {
		if err := recordDecision(s.st, sp, d, req.Inputs); err != nil {
			writeErr(w, 500, err)
			return
		}
	}
	// with the band, what this project already knows about such a request (0.11): the person's answers on similar requests with the two
	// answers they judged between, and the closest lessons. An agent consulting the decision model mid-task reads these as the project's
	// own judgment, not only a probability
	if request := strings.TrimSpace(req.Inputs["request"]); request != "" && s.o.projectScope != "" {
		similar, lessons, kerr := decideKnowledge(s.st.Dir, s.o.projectScope, request)
		if kerr != nil {
			log.Printf("shikii serve: decide: what the project knows could not be read, the decision is returned alone: %v", kerr) // audit 0.11
		}
		if kerr == nil && (len(similar) > 0 || len(lessons) > 0) {
			var reply map[string]any
			raw, _ := json.Marshal(d)
			if json.Unmarshal(raw, &reply) == nil {
				if len(similar) > 0 {
					reply["similar_decisions"] = similar
				}
				if len(lessons) > 0 {
					reply["lessons"] = lessons
				}
				writeJSON(w, 200, reply)
				return
			}
		}
	}
	writeJSON(w, 200, d)
}

// askModel asks the decision model for a decision a person or an agent asked this server for. ok=false when the reply is already
// written: no model is named for this process (the reason, 409), or the model could not be asked (502).
func (s *server) askModel(w http.ResponseWriter, r *http.Request, sp *spec.Spec, inputs map[string]string, tainted bool) (d *decide.Decision, ok bool) {
	if msg := s.o.ef.unnamed(); msg != "" {
		writeErr(w, 409, errors.New(msg))
		return nil, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	d, err := decide.Decide(ctx, sp, inputs, decide.Session{Tainted: tainted || s.o.ef.tainted}, s.o.ef.endpoints())
	if err != nil {
		writeErr(w, 502, err)
		return nil, false
	}
	return d, true
}
