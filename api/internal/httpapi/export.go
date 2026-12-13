package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"chaintax/api/internal/costing"
	"chaintax/api/internal/decimal"
	"chaintax/api/internal/jcs"
	"chaintax/api/internal/ledger"
	"chaintax/api/internal/questions"
	"chaintax/api/internal/solana"
)

const (
	// maxExportBody bounds a POST /v1/export body: the pages as served plus
	// the answers chain.
	maxExportBody = 16 << 20
	// maxExportPages bounds how many pages one package holds.
	maxExportPages = 200
	// maxExportRawBytes bounds the stored bodies one package carries.
	maxExportRawBytes = 64 << 20

	// ExportSchema names the layout of the package, so a reader knows what to
	// expect. It changes only when a file changes meaning.
	ExportSchema = "chaintax.export/v1"
	exportName   = "chaintax-export.zip"
)

// exportRequest is what the app already has: the pages exactly as the API
// served them, and the answers chain of its ledger. The pages stay raw so the
// package carries them byte for byte and the replay can run on them.
type exportRequest struct {
	Method  costing.Method    `json:"method"`
	Network string            `json:"network"`
	Pages   []json.RawMessage `json:"pages"`
	Records []ledger.Record   `json:"records"`
}

// exportManifest is the table of contents of the package. It says what is
// inside, what the result was, and what evidence could not be included.
type exportManifest struct {
	Schema       string         `json:"schema"`
	GeneratedAt  time.Time      `json:"generated_at"`
	Network      string         `json:"network"`
	Wallet       string         `json:"wallet"`
	Method       costing.Method `json:"method"`
	Pages        int            `json:"pages"`
	Transactions int            `json:"transactions"`
	// Events counts the events that went into the cost: those in the totals.
	Events int           `json:"events"`
	Result costing.Total `json:"result"`
	// EvidenceComplete is false when a cited response is not in the package.
	// The replay then answers "unverifiable" for what it cannot rebuild.
	EvidenceComplete bool `json:"evidence_complete"`
	// RawMissing lists the hashes of cited responses the API no longer has.
	RawMissing []string       `json:"raw_missing"`
	Files      []manifestFile `json:"files"`
}

type manifestFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

type packageFile struct {
	path string
	data []byte
}

// exportPackage builds the accountant's package for one wallet: the events and
// the results as CSV, the method, the answers, the pages as served and every
// raw response they cite, so the receiver can check it with no network and no
// trust in the app: the replay rebuilds the pages from raw/, and verify-ledger
// checks the answers.
//
// It is stateless like POST /v1/costing: the numbers come from what the caller
// sends, and the only thing read from the API is the stored bodies, each
// checked against its hash before it goes in.
func (s *Server) exportPackage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var request exportRequest
	if !decodeBody(w, r, maxExportBody, &request) {
		return
	}
	switch {
	case request.Method != costing.FIFO && request.Method != costing.AverageCost:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "method must be fifo or average_cost")
		return
	case request.Network == "":
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "network is required")
		return
	case request.Network != s.network:
		writeError(w, http.StatusBadRequest, codeWrongNetwork, "the pages are from another network than the one this server reads")
		return
	case len(request.Pages) == 0:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "at least one page is required")
		return
	case len(request.Pages) > maxExportPages || len(request.Records) > maxVerifyRecords:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "too many pages or records")
		return
	}

	wallet, transactions, ok := decodeExportPages(w, request)
	if !ok {
		return
	}
	if err := ledger.Verify(request.Records); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidLedger, "records do not form a verified chain")
		return
	}
	answers, err := questions.AnswersFromLedger(request.Records)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidLedger, "records hold an answer that cannot be read")
		return
	}
	result, err := cost(request.Method, transactions, answers)
	switch {
	case err == nil:
	case errors.Is(err, errBadCosting), errors.Is(err, costing.ErrInvalidMovement), errors.Is(err, questions.ErrDuplicateEvent):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "transactions hold an event that cannot be costed")
		return
	default:
		s.logger.Error("export costing failed", "request_id", requestIDFrom(r.Context()), "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "the package could not be built")
		return
	}

	hashes, ok := citedHashes(transactions)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "a page cites something that is not a SHA-256 hash")
		return
	}
	bodies, missing, failure := s.collectRaw(r.Context(), hashes)
	switch {
	case failure == nil:
	case errors.Is(failure, errRawCorrupt):
		s.logger.Error("export refused: a stored response does not match its hash", "request_id", requestIDFrom(r.Context()))
		writeError(w, http.StatusInternalServerError, codeRawCorrupt, "a stored response does not match its hash")
		return
	case errors.Is(failure, errExportTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, codeInvalidRequest, "the package would be too large")
		return
	default:
		s.logger.Error("export could not read the stored responses", "request_id", requestIDFrom(r.Context()), "error", failure)
		writeError(w, http.StatusInternalServerError, codeInternal, "the package could not be built")
		return
	}

	generated := s.now().UTC()
	archive, err := buildPackage(packageInput{
		generated: generated,
		network:   s.network,
		wallet:    wallet,
		request:   request,
		costing:   result,
		bodies:    bodies,
		missing:   missing,
	})
	if err != nil {
		s.logger.Error("export could not be written", "request_id", requestIDFrom(r.Context()), "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "the package could not be built")
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+exportName+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(archive)
}

// decodeExportPages reads every page as the replay would, and checks that they
// are of one wallet on this server's network. It writes the error itself.
func decodeExportPages(w http.ResponseWriter, request exportRequest) (wallet string, transactions []transactionResponse, ok bool) {
	for i, raw := range request.Pages {
		page, err := decodeSavedPage(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, fmt.Sprintf("page %d is not a wallet events page", i+1))
			return "", nil, false
		}
		if _, err := solana.ParseAddress(page.Address); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidAddress, fmt.Sprintf("page %d names an address that is not a Solana public key", i+1))
			return "", nil, false
		}
		switch {
		case page.Network != request.Network:
			writeError(w, http.StatusBadRequest, codeWrongNetwork, fmt.Sprintf("page %d is from another network than the request", i+1))
			return "", nil, false
		case i > 0 && page.Address != wallet:
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "the pages are of more than one wallet")
			return "", nil, false
		}
		wallet = page.Address
		transactions = append(transactions, page.Transactions...)
		if len(transactions) > maxCostingTransactions {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "too many transactions")
			return "", nil, false
		}
	}
	return wallet, transactions, true
}

// citedHashes lists, sorted and once each, every response body the pages cite:
// the RPC body of each transaction and the price responses of every claim,
// pools included. It reports false for a citation that is not a SHA-256 hash.
func citedHashes(transactions []transactionResponse) ([]string, bool) {
	seen := make(map[string]bool)
	valid := true
	add := func(hash string) {
		if !isSHA256Hex(hash) {
			valid = false
			return
		}
		seen[hash] = true
	}
	addClaim := func(claim priceClaim) {
		if claim.RawHash != nil {
			add(*claim.RawHash)
		}
		for _, pool := range claim.Pools {
			add(pool.RawHash)
		}
	}
	for _, transaction := range transactions {
		add(transaction.RawHash)
		for _, event := range transaction.Events {
			addClaim(event.Price)
		}
		if transaction.Fee != nil {
			addClaim(transaction.Fee.Price)
		}
	}
	hashes := make([]string, 0, len(seen))
	for hash := range seen {
		hashes = append(hashes, hash)
	}
	slices.Sort(hashes)
	return hashes, valid
}

var errExportTooLarge = errors.New("export too large")

// collectRaw reads the stored bodies of hashes. A body the API no longer has is
// listed as missing and the package says so; a body that does not hash to its
// name stops the export, because a package must not carry a forged response.
func (s *Server) collectRaw(ctx context.Context, hashes []string) (bodies map[string][]byte, missing []string, err error) {
	bodies = make(map[string][]byte, len(hashes))
	missing = []string{}
	total := 0
	for _, hash := range hashes {
		body, err := s.readRaw(ctx, hash)
		switch {
		case err == nil:
		case errors.Is(err, errRawNotFound):
			missing = append(missing, hash)
			continue
		default:
			return nil, nil, err
		}
		total += len(body)
		if total > maxExportRawBytes {
			return nil, nil, errExportTooLarge
		}
		bodies[hash] = body
	}
	return bodies, missing, nil
}

type packageInput struct {
	generated time.Time
	network   string
	wallet    string
	request   exportRequest
	costing   costingResponse
	bodies    map[string][]byte
	missing   []string
}

// buildPackage lays the files out in a fixed order with fixed timestamps, so
// the same input gives the same bytes.
func buildPackage(in packageInput) ([]byte, error) {
	var all []transactionResponse
	for _, raw := range in.request.Pages {
		page, err := decodeSavedPage(raw)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Transactions...)
	}

	eventsCSV, err := eventsCSV(in.wallet, in.network, all)
	if err != nil {
		return nil, err
	}
	resultsCSV, err := resultsCSV(in.costing)
	if err != nil {
		return nil, err
	}
	questionsCSV, err := questionsCSV(in.costing.Questions)
	if err != nil {
		return nil, err
	}
	costingJSON, err := json.MarshalIndent(in.costing, "", "  ")
	if err != nil {
		return nil, err
	}
	ledgerLines, err := ledgerLines(in.request.Records)
	if err != nil {
		return nil, err
	}

	files := []packageFile{
		{"README.md", []byte(packageReadme)},
		{"methodology.md", []byte(methodology(in.request.Method))},
		{"events.csv", eventsCSV},
		{"results.csv", resultsCSV},
		{"questions.csv", questionsCSV},
		{"costing.json", append(costingJSON, '\n')},
		{"ledger.jsonl", ledgerLines},
	}
	for i, raw := range in.request.Pages {
		files = append(files, packageFile{fmt.Sprintf("pages/page-%03d.json", i+1), raw})
	}
	hashes := make([]string, 0, len(in.bodies))
	for hash := range in.bodies {
		hashes = append(hashes, hash)
	}
	slices.Sort(hashes)
	for _, hash := range hashes {
		files = append(files, packageFile{"raw/" + hash + ".json", in.bodies[hash]})
	}

	manifest := exportManifest{
		Schema:           ExportSchema,
		GeneratedAt:      in.generated,
		Network:          in.network,
		Wallet:           in.wallet,
		Method:           in.request.Method,
		Pages:            len(in.request.Pages),
		Transactions:     len(all),
		Events:           in.costing.Events,
		Result:           in.costing.Total,
		EvidenceComplete: len(in.missing) == 0,
		RawMissing:       in.missing,
		Files:            make([]manifestFile, len(files)),
	}
	for i, file := range files {
		manifest.Files[i] = manifestFile{Path: file.path, SHA256: solana.SHA256Hex(file.data), Bytes: len(file.data)}
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}

	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, file := range append([]packageFile{{"manifest.json", append(manifestJSON, '\n')}}, files...) {
		header := &zip.FileHeader{Name: file.path, Method: zip.Deflate, Modified: in.generated}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(file.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}

// ledgerLines writes the chain as the ledger file does: one canonical record
// per line, so verify-ledger reads it unchanged.
func ledgerLines(records []ledger.Record) ([]byte, error) {
	var out bytes.Buffer
	for _, record := range records {
		line, err := jcs.Marshal(record)
		if err != nil {
			return nil, fmt.Errorf("encode record %s: %w", record.ID, err)
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	return out.Bytes(), nil
}

var eventsHeader = []string{
	"wallet", "network", "signature", "slot", "block_time", "succeeded", "kind",
	"event_id", "direction", "asset", "symbol", "amount", "in_totals", "excluded_reason",
	"proof_level", "price_lo_usd", "price_hi_usd", "value_lo_usd", "value_hi_usd", "price_reason",
	"price_endpoint", "price_queried_at", "valuation_network", "price_raw_hash", "transaction_raw_hash",
}

func eventsCSV(wallet, network string, transactions []transactionResponse) ([]byte, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	if err := writer.Write(eventsHeader); err != nil {
		return nil, err
	}
	for _, transaction := range transactions {
		for _, event := range transaction.Events {
			claim := event.Price
			var valueLo, valueHi string
			if claim.ValueUSD != nil {
				valueLo, valueHi = number(claim.ValueUSD.Lo), number(claim.ValueUSD.Hi)
			}
			var endpoint string
			if claim.Source != nil {
				endpoint = text(claim.Source.Endpoint)
			}
			row := []string{
				text(wallet), text(network), text(transaction.Signature),
				strconv.FormatUint(transaction.Slot, 10), timeText(transaction.BlockTime),
				strconv.FormatBool(transaction.Succeeded), text(transaction.Kind),
				text(event.ID), text(event.Direction), text(event.Asset.Key()), text(deref(event.Asset.Symbol)),
				number(event.Amount), strconv.FormatBool(event.InTotals), text(deref(event.ExcludedReason)),
				text(claim.ProofLevel), number(deref(claim.LoUSD)), number(deref(claim.HiUSD)), valueLo, valueHi,
				text(deref(claim.Reason)), endpoint, timeText(claim.QueriedAt),
				text(deref(claim.ValuationNetwork)), text(deref(claim.RawHash)), text(transaction.RawHash),
			}
			if err := writer.Write(row); err != nil {
				return nil, err
			}
		}
	}
	writer.Flush()
	return out.Bytes(), writer.Error()
}

var resultsHeader = []string{
	"asset", "symbol", "sale_id", "at", "quantity",
	"proceeds_lo_usd", "proceeds_hi_usd", "cost_lo_usd", "cost_hi_usd", "gain_lo_usd", "gain_hi_usd",
	"reason", "shortfall",
}

func resultsCSV(result costingResponse) ([]byte, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	if err := writer.Write(resultsHeader); err != nil {
		return nil, err
	}
	for _, asset := range result.Assets {
		for _, sale := range asset.Ledger.Sales {
			proceedsLo, proceedsHi := bounds(sale.Proceeds)
			costLo, costHi := bounds(sale.Cost)
			gainLo, gainHi := bounds(sale.Gain)
			row := []string{
				text(asset.Asset), text(deref(asset.Symbol)), text(sale.ID), sale.At.UTC().Format(time.RFC3339),
				sale.Quantity.String(), proceedsLo, proceedsHi, costLo, costHi, gainLo, gainHi,
				text(sale.Reason), sale.Shortfall.String(),
			}
			if err := writer.Write(row); err != nil {
				return nil, err
			}
		}
	}
	writer.Flush()
	return out.Bytes(), writer.Error()
}

var questionsHeader = []string{"question_id", "event_id", "asset", "state", "answer", "narrowing_usd"}

// questionsCSV lists every question, answered or not, with the user's answer.
func questionsCSV(queue []questions.Question) ([]byte, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	if err := writer.Write(questionsHeader); err != nil {
		return nil, err
	}
	for _, question := range queue {
		var voi string
		if question.VOI != nil {
			voi = question.VOI.String()
		}
		row := []string{text(question.ID), text(question.EventID), text(question.Asset), text(question.State), text(question.Answer), voi}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return out.Bytes(), writer.Error()
}

func bounds(interval *costing.Interval) (lo, hi string) {
	if interval == nil {
		return "", ""
	}
	return interval.Lo.String(), interval.Hi.String()
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func timeText(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

// text makes a cell safe to open in a spreadsheet. A cell that starts with =,
// +, -, @, a tab or a carriage return is read as a formula, and a token's
// symbol is chosen by whoever made the token.
func text(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

// number keeps a decimal as it is, with its minus sign, and treats anything
// that is not a decimal as text.
func number(value string) string {
	if value == "" {
		return ""
	}
	if _, err := decimal.Parse(value); err != nil {
		return text(value)
	}
	return value
}
