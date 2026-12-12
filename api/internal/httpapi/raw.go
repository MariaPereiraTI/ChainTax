package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"chaintax/api/internal/solana"
)

const (
	codeInvalidHash = "invalid_hash"
	// codeRawCorrupt: a stored body no longer hashes to its name.
	codeRawCorrupt = "raw_body_corrupt"
)

var (
	// errRawNotFound: no stored body has the hash, or nothing is stored at all.
	errRawNotFound = errors.New("raw body not found")
	// errRawCorrupt: the stored bytes do not hash to the key they are stored under.
	errRawCorrupt = errors.New("raw body does not match its hash")
)

// rawBody serves one stored response by the SHA-256 of its bytes: the body of a
// raw_hash that a page cites, for the last link of "Why this number?". It is
// read-only and keyed by content, so it cannot be steered to another file.
//
// The bytes are checked against the hash before they leave: a body that does
// not hash to its name is never served, because the hash is the whole point.
func (s *Server) rawBody(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	hash := r.PathValue("hash")
	if !isSHA256Hex(hash) {
		writeError(w, http.StatusBadRequest, codeInvalidHash,
			"hash must be 64 lowercase hexadecimal digits")
		return
	}

	body, err := s.readRaw(r.Context(), hash)
	switch {
	case err == nil:
	case errors.Is(err, errRawNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "no stored response has this hash")
		return
	case errors.Is(err, errRawCorrupt):
		// Only the short hash is logged: never the body.
		s.logger.Error("stored response does not match its hash", "request_id", requestIDFrom(r.Context()), "hash", hash[:12])
		writeError(w, http.StatusInternalServerError, codeRawCorrupt, "the stored response does not match its hash")
		return
	default:
		s.logger.Error("stored response could not be read", "request_id", requestIDFrom(r.Context()), "hash", hash[:12], "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "the stored response could not be read")
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	// The status is committed; a write failure can only mean the client left.
	_, _ = w.Write(body)
}

// readRaw returns the stored body of hash after checking that it hashes to hash.
func (s *Server) readRaw(ctx context.Context, hash string) ([]byte, error) {
	if s.raw == nil {
		return nil, errRawNotFound
	}
	body, err := s.raw.Get(ctx, hash)
	if errors.Is(err, solana.ErrNotFound) {
		return nil, errRawNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read raw %s…: %w", hash[:12], err)
	}
	if solana.SHA256Hex(body) != hash {
		return nil, errRawCorrupt
	}
	return body, nil
}
