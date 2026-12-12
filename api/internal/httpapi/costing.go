package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"chaintax/api/internal/costing"
	"chaintax/api/internal/decimal"
	"chaintax/api/internal/events"
	"chaintax/api/internal/ledger"
	"chaintax/api/internal/questions"
)

const (
	// maxCostingBody bounds a POST /v1/costing body. A transaction with its
	// price claims is a few kilobytes, so this fits a few thousand events.
	maxCostingBody = 8 << 20
	// maxCostingTransactions bounds the history one request can cost.
	maxCostingTransactions = 2000

	codeInvalidLedger = "invalid_ledger"

	// skipMissingBlockTime: an event with no time cannot be placed in order.
	skipMissingBlockTime = "missing_block_time"
)

// costingRequest is what the app already has: the pages it read from
// GET /v1/wallets/{address}/events, and the answers chain of its ledger.
type costingRequest struct {
	Method costing.Method `json:"method"`
	// Network is the network the pages were read from. It must be the one this
	// server reads: the history of two networks is never costed together.
	Network      string                `json:"network"`
	Transactions []transactionResponse `json:"transactions"`
	// Records is the ledger chain on the device. Only its answers matter here.
	Records []ledger.Record `json:"records"`
}

type costingResponse struct {
	Method costing.Method `json:"method"`
	// Events is how many events went into the cost: those in the totals.
	Events    int                  `json:"events"`
	Assets    []costedAsset        `json:"assets"`
	Total     costing.Total        `json:"total"`
	Questions []questions.Question `json:"questions"`
	// Skipped lists the events left out because they cannot be placed in time.
	Skipped []skippedEvent `json:"skipped"`
}

// costedAsset is the cost ledger of one asset under the answers given.
type costedAsset struct {
	Asset  string         `json:"asset"`
	Symbol *string        `json:"symbol"`
	Ledger costing.Ledger `json:"ledger"`
}

type skippedEvent struct {
	EventID string `json:"event_id"`
	Reason  string `json:"reason"`
}

// errBadCosting marks a request the engine cannot use.
var errBadCosting = errors.New("costing request")

// costWallet runs the cost engine over a wallet's history, with prices, and
// builds the queue of questions. It is stateless: every number comes from the
// claims the caller sends, nothing is read from the chain or from a price
// source, and the answers come from a ledger chain that is verified first.
func (s *Server) costWallet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var request costingRequest
	if !decodeBody(w, r, maxCostingBody, &request) {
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
	case len(request.Transactions) > maxCostingTransactions || len(request.Records) > maxVerifyRecords:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "too many transactions or records")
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

	response, err := cost(request.Method, request.Transactions, answers)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, response)
	case errors.Is(err, errBadCosting), errors.Is(err, costing.ErrInvalidMovement), errors.Is(err, questions.ErrDuplicateEvent):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "transactions hold an event that cannot be costed")
	default:
		s.logger.Error("costing failed", "request_id", requestIDFrom(r.Context()), "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "costing could not be completed")
	}
}

// cost turns events into holdings and runs the engine under the answers.
func cost(method costing.Method, transactions []transactionResponse, answers map[string]string) (costingResponse, error) {
	holdings, symbols, skipped, count, err := holdingsOf(transactions)
	if err != nil {
		return costingResponse{}, err
	}

	queue, err := questions.Queue(method, holdings, answers)
	if err != nil {
		return costingResponse{}, err
	}
	response := costingResponse{
		Method:    method,
		Events:    count,
		Assets:    make([]costedAsset, 0, len(holdings)),
		Questions: nonNil(queue),
		Skipped:   nonNil(skipped),
		Total:     costing.Total{Unknown: []string{}, Complete: true},
	}
	for _, holding := range holdings {
		ledgerOfAsset, err := costing.Run(method, questions.Resolve(holding, answers))
		if err != nil {
			return costingResponse{}, err
		}
		response.Assets = append(response.Assets, costedAsset{Asset: holding.Asset, Symbol: symbols[holding.Asset], Ledger: ledgerOfAsset})
		response.Total = addTotals(response.Total, ledgerOfAsset.Total)
	}
	return response, nil
}

// holdingsOf groups the events that are in the totals by asset. A receipt is
// ambiguous: the chain does not say why the asset arrived. Fees are not
// modelled here; the cost of an asset moves only with its own events.
func holdingsOf(transactions []transactionResponse) (holdings []questions.Holding, symbols map[string]*string, skipped []skippedEvent, count int, err error) {
	byAsset := make(map[string]*questions.Holding)
	symbols = make(map[string]*string)
	for _, item := range transactions {
		for _, event := range item.Events {
			if !event.InTotals {
				continue
			}
			if item.BlockTime == nil {
				skipped = append(skipped, skippedEvent{EventID: event.ID, Reason: skipMissingBlockTime})
				continue
			}
			movement, err := movementOf(item, event)
			if err != nil {
				return nil, nil, nil, 0, err
			}
			key := event.Asset.Key()
			if key == "" {
				return nil, nil, nil, 0, fmt.Errorf("%w: %s has no asset", errBadCosting, event.ID)
			}
			holding, ok := byAsset[key]
			if !ok {
				holding = &questions.Holding{Asset: key}
				byAsset[key] = holding
				symbols[key] = event.Asset.Symbol
			}
			holding.Movements = append(holding.Movements, movement)
			count++
		}
	}
	for _, holding := range byAsset {
		holdings = append(holdings, *holding)
	}
	slices.SortFunc(holdings, func(a, b questions.Holding) int {
		switch {
		case a.Asset < b.Asset:
			return -1
		case a.Asset > b.Asset:
			return 1
		}
		return 0
	})
	return holdings, symbols, skipped, count, nil
}

func movementOf(item transactionResponse, event eventResponse) (questions.Movement, error) {
	quantity, err := decimal.Parse(event.Amount)
	if err != nil {
		return questions.Movement{}, fmt.Errorf("%w: %s amount: %v", errBadCosting, event.ID, err)
	}
	direction := costing.Direction(event.Direction)
	price, err := unitPriceOf(event.Price)
	if err != nil {
		return questions.Movement{}, fmt.Errorf("%w: %s price: %v", errBadCosting, event.ID, err)
	}
	return questions.Movement{
		Movement: costing.Movement{
			ID:        event.ID,
			At:        *item.BlockTime,
			Direction: direction,
			Quantity:  quantity,
			UnitPrice: price,
		},
		Ambiguous: item.Kind == events.KindReceipt && direction == costing.In,
	}, nil
}

// unitPriceOf is the range of a claim, or nil when the claim has no price.
func unitPriceOf(claim priceClaim) (*costing.Interval, error) {
	if claim.ProofLevel != "reference" || claim.LoUSD == nil || claim.HiUSD == nil {
		return nil, nil
	}
	lo, err := decimal.Parse(*claim.LoUSD)
	if err != nil {
		return nil, err
	}
	hi, err := decimal.Parse(*claim.HiUSD)
	if err != nil {
		return nil, err
	}
	return &costing.Interval{Lo: lo, Hi: hi}, nil
}

// addTotals sums the totals of two assets. A gain is a range in USD, so ranges
// add end to end, and the result is complete only if both are.
func addTotals(a, b costing.Total) costing.Total {
	sum := costing.Total{
		Sales:    a.Sales + b.Sales,
		Known:    a.Known + b.Known,
		Unknown:  append(slices.Clone(a.Unknown), b.Unknown...),
		Complete: a.Complete && b.Complete,
	}
	switch {
	case a.Gain != nil && b.Gain != nil:
		gain := a.Gain.Add(*b.Gain)
		sum.Gain = &gain
	case a.Gain != nil:
		sum.Gain = a.Gain
	default:
		sum.Gain = b.Gain
	}
	return sum
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
