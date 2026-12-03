package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProposerErrorsDoNotCarryTheURLCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer srv.Close()
	base := strings.Replace(srv.URL, "http://", "http://user:s3cret-token@", 1)
	_, _, err := askProposer(t.Context(), base, "", "s", "u")
	if err == nil || strings.Contains(err.Error(), "s3cret-token") {
		t.Fatalf("the proposer's error must not repeat the URL's credentials: %v", err)
	}
	// the same server unreachable: the transport's own error
	srv.Close()
	_, _, err = askProposer(t.Context(), base, "", "s", "u")
	if err == nil || strings.Contains(err.Error(), "s3cret-token") {
		t.Fatalf("the proposer's transport error must not repeat the URL's credentials: %v", err)
	}
}
