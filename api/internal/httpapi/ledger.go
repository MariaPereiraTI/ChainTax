package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"chaintax/api/internal/ledger"
	"chaintax/api/internal/questions"
)

const (
	// maxAnswerBody bounds a POST /v1/answers body.
	maxAnswerBody = 4 << 10
	// maxVerifyBody bounds a POST /v1/ledger/verify body.
	maxVerifyBody = 1 << 20
	// maxVerifyRecords bounds the chain one request can verify.
	maxVerifyRecords = 4096

	codeInvalidRequest = "invalid_request"
	codeInvalidAnswer  = "invalid_answer"
)

type answerRequest struct {
	PrevHash string `json:"prev_hash"`
	EventID  string `json:"event_id"`
	Value    string `json:"value"`
}

type verifyRequest struct {
	Records []ledger.Record `json:"records"`
}

type verifyResponse struct {
	Verified bool   `json:"verified"`
	Count    int    `json:"count"`
	Head     string `json:"head"`
	// Failure is null when the chain verifies.
	Failure *verifyFailure `json:"failure"`
}

// verifyFailure locates the first record that did not verify.
type verifyFailure struct {
	Index  int    `json:"index"`
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// verifyReasons maps ledger errors to the contract's reasons.
var verifyReasons = []struct {
	err    error
	reason string
}{
	{ledger.ErrHashMismatch, "hash_mismatch"},
	{ledger.ErrBrokenChain, "broken_chain"},
	{ledger.ErrDuplicateID, "duplicate_id"},
	{ledger.ErrInvalidRecord, "invalid_record"},
}

// sealAnswer seals one answer after the caller's last record and returns it.
// The ledger lives on the device (decision #002): nothing is stored here.
func (s *Server) sealAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var request answerRequest
	if !decodeBody(w, r, maxAnswerBody, &request) {
		return
	}
	draft, err := questions.AnswerDraft(request.PrevHash, request.EventID, request.Value, s.now().UTC().Truncate(time.Second))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidAnswer, "value must be market_value, no_cost or dont_know, with a valid event_id and prev_hash")
		return
	}
	record, err := ledger.Seal(request.PrevHash, draft)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidAnswer, "prev_hash must be 64 lowercase hex digits")
		return
	}
	writeJSON(w, http.StatusOK, record)
}

// verifyLedger checks a chain the caller sends. A chain that does not verify
// is a result, not a request error, so it answers 200 with the failure.
func (s *Server) verifyLedger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var request verifyRequest
	if !decodeBody(w, r, maxVerifyBody, &request) {
		return
	}
	if len(request.Records) > maxVerifyRecords {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "too many records")
		return
	}

	response := verifyResponse{Verified: true, Count: len(request.Records), Head: ledger.GenesisHash}
	if err := ledger.Verify(request.Records); err != nil {
		response.Verified = false
		response.Head = ""
		response.Failure = failureOf(err)
	} else if len(request.Records) > 0 {
		response.Head = request.Records[len(request.Records)-1].RecordHash
	}
	writeJSON(w, http.StatusOK, response)
}

func failureOf(err error) *verifyFailure {
	failure := &verifyFailure{Reason: "invalid_record"}
	var verifyErr *ledger.VerifyError
	if errors.As(err, &verifyErr) {
		failure.Index, failure.ID = verifyErr.Index, verifyErr.ID
	}
	for _, known := range verifyReasons {
		if errors.Is(err, known.err) {
			failure.Reason = known.reason
			break
		}
	}
	return failure
}

// decodeBody reads one JSON object of at most limit bytes and refuses
// unknown fields and trailing data. It writes the error itself.
func decodeBody(w http.ResponseWriter, r *http.Request, limit int64, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "body must be one JSON object with the documented fields")
		return false
	}
	if decoder.More() {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "body must be one JSON object with the documented fields")
		return false
	}
	return true
}
