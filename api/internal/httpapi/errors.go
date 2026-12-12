package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Public error codes from the API contract.
const (
	codeInvalidAddress      = "invalid_address"
	codeInvalidCursor       = "invalid_cursor"
	codeInvalidLimit        = "invalid_limit"
	codeNotFound            = "not_found"
	codeMethodNotAllowed    = "method_not_allowed"
	codeRateLimited         = "rate_limited"
	codeInternal            = "internal"
	codeUpstreamUnavailable = "upstream_unavailable"
	codeWrongNetwork        = "wrong_network"
)

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeError emits the shared error envelope; internal details never reach
// the client.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: errorBody{Code: code, Message: message}})
}

func methodNotAllowed(w http.ResponseWriter, allowed ...string) {
	w.Header().Set("Allow", strings.Join(allowed, ", "))
	writeError(w, http.StatusMethodNotAllowed, codeMethodNotAllowed, "method not allowed")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	// The response is already committed; a encoder failure can only mean the
	// client went away.
	_ = json.NewEncoder(w).Encode(payload)
}
