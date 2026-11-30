package main

import (
	"net/http"

	"github.com/hayaenfj/shikii/internal/store"
)

func newServer(o serveOpts) http.Handler { return newServerState(o).handler() }

func newServerState(o serveOpts) *server {
	o.resolve()
	o.ef.store = o.storeDir // the decisions of this page or MCP project follow that project's model choice
	return &server{o: o, st: store.Store{Dir: o.storeDir}, lastCal: map[string]calibrationReport{}, tuning: map[string]bool{}, tuneErr: map[string]string{}}
}

// storeMux is the server's routes with the store they serve. An operation that does not go through HTTP (forget over MCP, which asks
// the person on the MCP connection) finds the store of the call from it, as the routes do.
type storeMux struct {
	*http.ServeMux
	root, scope string
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleUI)
	mux.HandleFunc("/v1/specs", s.handleSpecs)
	mux.HandleFunc("/v1/decide", s.handleDecide)
	mux.HandleFunc("/v1/label", s.handleLabel)
	mux.HandleFunc("/v1/model", s.handleModel)
	mux.HandleFunc("/v1/queue", s.handleQueue)
	mux.HandleFunc("/v1/answered", s.handleAnswered)
	mux.HandleFunc("/v1/redo", s.handleRedo)
	mux.HandleFunc("/v1/answers/restore", s.handleAnswersRestore)
	mux.HandleFunc("/v1/status", s.handleStatus)
	mux.HandleFunc("/v1/page-health", s.handlePageHealth)
	mux.HandleFunc("/v1/tune", s.handleTuneGet)
	mux.HandleFunc("/v1/tune/run", s.handleTuneRun)
	mux.HandleFunc("/v1/tune/sync", s.handleTuneSync)
	mux.HandleFunc("/v1/tune/adopt", s.handleTuneAdopt)
	mux.HandleFunc("/v1/tune/review", s.handleTuneReview)
	mux.HandleFunc("/v1/tune/variant", s.handleTuneVariant)
	mux.HandleFunc("/v1/wiki", s.handleWikiList)
	mux.HandleFunc("/v1/wiki/claim", s.handleWikiClaim)
	mux.HandleFunc("/v1/wiki/notebook", s.handleNotebook)
	mux.HandleFunc("/v1/wiki/article", s.handleArticle)
	mux.HandleFunc("/v1/handoff/file", s.handleHandoffFile)
	mux.HandleFunc("/v1/handoff/list", s.handleHandoffList)
	mux.HandleFunc("/v1/review", s.handleReview)
	mux.HandleFunc("/v1/reflect", s.handleReflect)
	return &storeMux{ServeMux: mux, root: s.o.storeDir, scope: s.o.projectScope}
}
