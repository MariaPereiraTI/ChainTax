package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chaintax/api/internal/ledger"
	"chaintax/api/internal/questions"
)

var sealedAt = time.Date(2026, 12, 11, 15, 4, 5, 999, time.UTC)

func ledgerServer(t *testing.T) http.Handler {
	t.Helper()
	return newTestServer(t, &fakeReader{}, func(c *Config) {
		c.Now = func() time.Time { return sealedAt }
	})
}

func post(t *testing.T, handler http.Handler, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func sealAnswer(t *testing.T, handler http.Handler, prevHash, eventID, value string) ledger.Record {
	t.Helper()
	body := `{"prev_hash":"` + prevHash + `","event_id":"` + eventID + `","value":"` + value + `"}`
	recorder := post(t, handler, "/v1/answers", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	var record ledger.Record
	if err := json.Unmarshal(recorder.Body.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	return record
}

func verify(t *testing.T, handler http.Handler, records []ledger.Record) verifyResponse {
	t.Helper()
	body, err := json.Marshal(verifyRequest{Records: records})
	if err != nil {
		t.Fatal(err)
	}
	recorder := post(t, handler, "/v1/ledger/verify", string(body))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	var response verifyResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response
}

func TestSealAnswerReturnsAChainedRecord(t *testing.T) {
	handler := ledgerServer(t)
	first := sealAnswer(t, handler, ledger.GenesisHash, "sig1:0", questions.MarketValue)
	if first.PrevHash != ledger.GenesisHash || first.Type != questions.RecordType || first.CreatedAt != "2026-12-11T15:04:05Z" {
		t.Fatalf("record = %+v", first)
	}
	if string(first.Payload) != `{"event_id":"sig1:0","question_id":"q:sig1:0","value":"market_value"}` {
		t.Fatalf("payload = %s", first.Payload)
	}
	second := sealAnswer(t, handler, first.RecordHash, "sig2:0", questions.DontKnow)
	if second.PrevHash != first.RecordHash || second.ID == first.ID {
		t.Fatalf("second = %+v", second)
	}

	response := verify(t, handler, []ledger.Record{first, second})
	if !response.Verified || response.Count != 2 || response.Head != second.RecordHash || response.Failure != nil {
		t.Fatalf("verify = %+v", response)
	}
}

func TestSealAnswerRejectsBadRequests(t *testing.T) {
	handler := ledgerServer(t)
	cases := map[string]struct {
		body string
		code string
	}{
		"bad value":     {`{"prev_hash":"` + ledger.GenesisHash + `","event_id":"sig:0","value":"sold"}`, codeInvalidAnswer},
		"bad event":     {`{"prev_hash":"` + ledger.GenesisHash + `","event_id":"has space","value":"no_cost"}`, codeInvalidAnswer},
		"bad prev hash": {`{"prev_hash":"` + strings.Repeat("Z", 64) + `","event_id":"sig:0","value":"no_cost"}`, codeInvalidAnswer},
		"unknown field": {`{"prev_hash":"` + ledger.GenesisHash + `","event_id":"sig:0","value":"no_cost","extra":1}`, codeInvalidRequest},
		"two objects":   {`{"prev_hash":"` + ledger.GenesisHash + `","event_id":"sig:0","value":"no_cost"}{}`, codeInvalidRequest},
		"too large":     {`{"prev_hash":"` + strings.Repeat("0", maxAnswerBody) + `"}`, codeInvalidRequest},
		"not json":      {`hello`, codeInvalidRequest},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			recorder := post(t, handler, "/v1/answers", tc.body)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
			}
			if code, _ := decodeError(t, recorder); code != tc.code {
				t.Fatalf("code = %q, want %q", code, tc.code)
			}
		})
	}
}

func TestLedgerRoutesAcceptOnlyPost(t *testing.T) {
	handler := ledgerServer(t)
	for _, target := range []string{"/v1/answers", "/v1/ledger/verify"} {
		recorder := get(t, handler, target)
		if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodPost {
			t.Fatalf("%s: status = %d, allow %q", target, recorder.Code, recorder.Header().Get("Allow"))
		}
	}
}

func TestVerifyReportsTheFirstBadRecord(t *testing.T) {
	handler := ledgerServer(t)
	first := sealAnswer(t, handler, ledger.GenesisHash, "sig1:0", questions.MarketValue)
	second := sealAnswer(t, handler, first.RecordHash, "sig2:0", questions.NoCost)

	edited := second
	edited.Payload = json.RawMessage(`{"event_id":"sig2:0","question_id":"q:sig2:0","value":"market_value"}`)
	cases := map[string]struct {
		records []ledger.Record
		index   int
		reason  string
	}{
		"edited answer":  {[]ledger.Record{first, edited}, 1, "hash_mismatch"},
		"removed record": {[]ledger.Record{second}, 0, "broken_chain"},
		"replayed":       {[]ledger.Record{first, second, first}, 2, "duplicate_id"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			response := verify(t, handler, tc.records)
			if response.Verified || response.Failure == nil {
				t.Fatalf("verify = %+v", response)
			}
			if response.Failure.Index != tc.index || response.Failure.Reason != tc.reason {
				t.Fatalf("failure = %+v, want index %d reason %s", response.Failure, tc.index, tc.reason)
			}
		})
	}
}

func TestVerifyEmptyChain(t *testing.T) {
	response := verify(t, ledgerServer(t), nil)
	if !response.Verified || response.Head != ledger.GenesisHash || response.Count != 0 {
		t.Fatalf("verify = %+v", response)
	}
}

func TestVerifyRejectsTooManyRecords(t *testing.T) {
	var body bytes.Buffer
	body.WriteString(`{"records":[`)
	for i := range maxVerifyRecords + 1 {
		if i > 0 {
			body.WriteByte(',')
		}
		body.WriteString(`{}`)
	}
	body.WriteString(`]}`)
	recorder := post(t, ledgerServer(t), "/v1/ledger/verify", body.String())
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}
