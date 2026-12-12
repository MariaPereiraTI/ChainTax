package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaintax/api/internal/solana"
)

// memoryRaw is a RawReader that holds bodies under the key it is given, which
// lets a test store a body under a hash that is not its own.
type memoryRaw map[string][]byte

func (m memoryRaw) Get(_ context.Context, key string) ([]byte, error) {
	body, ok := m[key]
	if !ok {
		return nil, solana.ErrNotFound
	}
	return body, nil
}

// storeOf keeps each body under its own SHA-256 and returns the hashes in order.
func storeOf(bodies ...string) (memoryRaw, []string) {
	store := make(memoryRaw, len(bodies))
	hashes := make([]string, len(bodies))
	for i, body := range bodies {
		hashes[i] = solana.SHA256Hex([]byte(body))
		store[hashes[i]] = []byte(body)
	}
	return store, hashes
}

type failingRaw struct{ err error }

func (f failingRaw) Get(context.Context, string) ([]byte, error) { return nil, f.err }

func rawServer(t *testing.T, raw RawReader, customize ...func(*Config)) http.Handler {
	t.Helper()
	return newTestServer(t, &fakeReader{}, append([]func(*Config){func(c *Config) { c.Raw = raw }}, customize...)...)
}

func getRaw(handler http.Handler, hash string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/raw/"+hash, nil))
	return recorder
}

func errorCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var envelope errorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("body is not the error envelope: %v: %s", err, recorder.Body.String())
	}
	return envelope.Error.Code
}

func TestRawServesTheBodyOfAHashExactly(t *testing.T) {
	body := `{"result":{"slot":7},  "spacing":  "kept"}`
	store, hashes := storeOf(body)

	recorder := getRaw(rawServer(t, store), hashes[0])

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.String() != body {
		t.Fatalf("the body changed on the way out: %q", recorder.Body.String())
	}
	if solana.SHA256Hex(recorder.Body.Bytes()) != hashes[0] {
		t.Fatal("the served bytes do not hash to the hash asked for")
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("content type = %q", got)
	}
	if recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("a stored body must be served with nosniff")
	}
}

func TestRawUnknownHashIsNotFound(t *testing.T) {
	store, _ := storeOf(`{"a":1}`)
	recorder := getRaw(rawServer(t, store), strings.Repeat("a", 64))

	if recorder.Code != http.StatusNotFound || errorCode(t, recorder) != codeNotFound {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
}

func TestRawWithoutAStoreHasNothing(t *testing.T) {
	recorder := getRaw(rawServer(t, nil), strings.Repeat("a", 64))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
}

func TestRawRefusesAnythingButASha256(t *testing.T) {
	store, _ := storeOf(`{"a":1}`)
	handler := rawServer(t, store)
	for name, hash := range map[string]string{
		"too short":       strings.Repeat("a", 63),
		"too long":        strings.Repeat("a", 65),
		"upper case":      strings.Repeat("A", 64),
		"not hexadecimal": strings.Repeat("g", 64),
		"a path":          "..%2f..%2fetc%2fpasswd",
		"a dotfile":       ".env",
	} {
		t.Run(name, func(t *testing.T) {
			recorder := getRaw(handler, hash)
			// A path-like value may not even reach the route; it must never
			// reach the store, and never be served.
			if recorder.Code == http.StatusOK {
				t.Fatalf("%s was served", name)
			}
			if recorder.Code == http.StatusBadRequest && errorCode(t, recorder) != codeInvalidHash {
				t.Fatalf("code = %s", errorCode(t, recorder))
			}
		})
	}
}

func TestRawNeverServesABodyThatDoesNotMatchItsHash(t *testing.T) {
	const forged = `{"result":"FORGED-BODY-MARKER"}`
	_, hashes := storeOf(`{"result":"genuine"}`)
	store := memoryRaw{hashes[0]: []byte(forged)}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	recorder := getRaw(rawServer(t, store, func(c *Config) { c.Logger = logger }), hashes[0])

	if recorder.Code != http.StatusInternalServerError || errorCode(t, recorder) != codeRawCorrupt {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "FORGED") || strings.Contains(logs.String(), "FORGED") {
		t.Fatal("a body that fails its hash must reach neither the client nor the log")
	}
	if !strings.Contains(logs.String(), hashes[0][:12]) {
		t.Fatalf("the failure was not logged with the short hash: %s", logs.String())
	}
}

func TestRawHidesWhyAReadFailed(t *testing.T) {
	store := failingRaw{err: errors.New("open /srv/chaintax/data/raw/secret-path: permission denied")}

	recorder := getRaw(rawServer(t, store), strings.Repeat("b", 64))

	if recorder.Code != http.StatusInternalServerError || errorCode(t, recorder) != codeInternal {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "secret-path") {
		t.Fatal("the error leaked a server path")
	}
}

func TestRawOnlyAcceptsGet(t *testing.T) {
	store, hashes := storeOf(`{"a":1}`)
	recorder := httptest.NewRecorder()
	rawServer(t, store).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/raw/"+hashes[0], nil))

	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("status = %d, Allow = %q", recorder.Code, recorder.Header().Get("Allow"))
	}
}
