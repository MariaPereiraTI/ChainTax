// Package server exposes the ChainTax engine over HTTP.
package server

import (
	"io"
	"net/http"
)

// New returns the HTTP handler of the API.
func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", health)
	return mux
}

// health reports that the service is up, without internal details.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"status":"ok"}`+"\n")
}
