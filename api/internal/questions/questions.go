// Package questions turns ambiguous receipts into questions for the user and
// orders them by how much each answer narrows the result (technical document
// §9.6, RF-04 to RF-06).
//
// A receipt does not say why the asset arrived. The plausible hypotheses are
// kept side by side and never get an invented probability: while a question
// is open, the receipt's unit cost is the hull of every hypothesis, so the
// result range covers all of them. An answer pins the cost to one hypothesis
// and is sealed in the ledger as evidence.
package questions

import (
	"errors"
	"fmt"
	"slices"

	"chaintax/api/internal/costing"
	"chaintax/api/internal/decimal"
)

// Hypotheses about where a received asset came from. Each is a value the user
// can answer with.
const (
	// MarketValue: the owner paid for the asset or earned it, so its cost is
	// the market price when it arrived.
	MarketValue = "market_value"
	// NoCost: an airdrop or a gift; the asset cost nothing.
	NoCost = "no_cost"
)

// DontKnow is an answer that keeps the question open with every hypothesis.
const DontKnow = "dont_know"

// Question states.
const (
	StateOpen     = "open"
	StateDontKnow = "dont_know"
	StateAnswered = "answered"
)

// QuestionPrefix starts every question id; the rest is the event id.
const QuestionPrefix = "q:"

// Hypotheses lists every hypothesis in a fixed order.
var Hypotheses = []string{MarketValue, NoCost}

var (
	// ErrInvalidAnswer reports a value that is not a hypothesis or DontKnow.
	ErrInvalidAnswer = errors.New("questions: invalid answer")
	// ErrDuplicateEvent reports an ambiguous receipt id that appears twice.
	ErrDuplicateEvent = errors.New("questions: duplicate event")
)

// Movement is one change of a holding. Ambiguous marks a receipt whose origin
// the chain does not tell; its UnitPrice is the market price on arrival.
type Movement struct {
	costing.Movement
	Ambiguous bool
}

// Holding is the movements of one asset.
type Holding struct {
	Asset     string
	Movements []Movement
}

// Question asks the origin of one ambiguous receipt.
type Question struct {
	ID         string   `json:"id"`
	EventID    string   `json:"event_id"`
	Asset      string   `json:"asset"`
	Hypotheses []string `json:"hypotheses"`
	State      string   `json:"state"`
	// Answer is the hypothesis chosen; empty while the question is open.
	Answer string `json:"answer,omitempty"`
	// VOI is the worst-case narrowing of the asset's result width if
	// answered. Nil when the receipt has no market price, because the market
	// hypothesis then has no cost to measure.
	VOI *decimal.Decimal `json:"voi"`
}

// QuestionID returns the id of the question about eventID.
func QuestionID(eventID string) string { return QuestionPrefix + eventID }

// ValidAnswer reports whether value can answer a question.
func ValidAnswer(value string) bool {
	return value == DontKnow || slices.Contains(Hypotheses, value)
}

// Queue lists one question per ambiguous receipt, answered ones included,
// with open questions first. Within each state the order is VOI descending,
// questions without a VOI last, ties broken by id, so it is reproducible.
// answers maps an event id to its latest answer.
func Queue(method costing.Method, holdings []Holding, answers map[string]string) ([]Question, error) {
	if err := checkAnswers(answers); err != nil {
		return nil, err
	}
	if err := checkEvents(holdings); err != nil {
		return nil, err
	}

	var queue []Question
	for _, holding := range holdings {
		for _, movement := range holding.Movements {
			if !movement.Ambiguous || movement.Direction != costing.In {
				continue
			}
			question, err := ask(method, holding, answers, movement)
			if err != nil {
				return nil, err
			}
			queue = append(queue, question)
		}
	}
	slices.SortStableFunc(queue, compareQuestions)
	return queue, nil
}

func ask(method costing.Method, holding Holding, answers map[string]string, movement Movement) (Question, error) {
	question := Question{
		ID:         QuestionID(movement.ID),
		EventID:    movement.ID,
		Asset:      holding.Asset,
		Hypotheses: slices.Clone(Hypotheses),
		State:      StateOpen,
	}
	switch answer := answers[movement.ID]; answer {
	case "":
	case DontKnow:
		question.State = StateDontKnow
	default:
		question.State = StateAnswered
		question.Answer = answer
		return question, nil
	}
	if movement.UnitPrice == nil {
		return question, nil
	}

	voi, err := valueOfInformation(method, holding, answers, movement.ID)
	if err != nil {
		return Question{}, fmt.Errorf("question %s: %w", question.ID, err)
	}
	question.VOI = &voi
	return question, nil
}

// valueOfInformation is W_current - max over hypotheses of W_h for the
// question's asset. Other assets do not change with the answer, so they
// cancel out of the formula.
func valueOfInformation(method costing.Method, holding Holding, answers map[string]string, eventID string) (decimal.Decimal, error) {
	current, err := resultWidth(method, holding, answers)
	if err != nil {
		return decimal.Decimal{}, err
	}
	var widest *decimal.Decimal
	for _, hypothesis := range Hypotheses {
		pinned := make(map[string]string, len(answers)+1)
		for id, answer := range answers {
			pinned[id] = answer
		}
		pinned[eventID] = hypothesis
		width, err := resultWidth(method, holding, pinned)
		if err != nil {
			return decimal.Decimal{}, err
		}
		if widest == nil || width.Cmp(*widest) > 0 {
			widest = &width
		}
	}
	return current.Sub(*widest), nil
}

// resultWidth is the width of the holding's total gain under answers. Sales
// whose gain is unknown are not in the total, under any answer.
func resultWidth(method costing.Method, holding Holding, answers map[string]string) (decimal.Decimal, error) {
	ledger, err := costing.Run(method, Resolve(holding, answers))
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("cost %s: %w", holding.Asset, err)
	}
	if ledger.Total.Gain == nil {
		return decimal.Decimal{}, nil
	}
	return ledger.Total.Gain.Width(), nil
}

// Resolve sets the unit cost of each ambiguous receipt from its answer, or to
// the hull of every hypothesis while it is open. A receipt without a market
// price keeps an unknown cost unless the answer is no_cost.
func Resolve(holding Holding, answers map[string]string) []costing.Movement {
	movements := make([]costing.Movement, 0, len(holding.Movements))
	for _, movement := range holding.Movements {
		resolved := movement.Movement
		if movement.Ambiguous && movement.Direction == costing.In {
			resolved.UnitPrice = unitCost(movement.UnitPrice, answers[movement.ID])
		}
		movements = append(movements, resolved)
	}
	return movements
}

// unitCost is the cost one answer gives a receipt with the given market
// price. An open question takes the hull of all hypotheses: [0, market high].
func unitCost(market *costing.Interval, answer string) *costing.Interval {
	switch {
	case answer == NoCost:
		return &costing.Interval{}
	case answer == MarketValue || market == nil:
		return market
	default:
		return &costing.Interval{Hi: market.Hi}
	}
}

// checkEvents refuses an ambiguous receipt id seen twice, in one holding or
// across holdings, since its question would be asked twice.
func checkEvents(holdings []Holding) error {
	seen := make(map[string]struct{})
	for _, holding := range holdings {
		for _, movement := range holding.Movements {
			if !movement.Ambiguous {
				continue
			}
			if _, duplicate := seen[movement.ID]; duplicate {
				return fmt.Errorf("%w: %s", ErrDuplicateEvent, movement.ID)
			}
			seen[movement.ID] = struct{}{}
		}
	}
	return nil
}

func checkAnswers(answers map[string]string) error {
	for eventID, answer := range answers {
		if !ValidAnswer(answer) {
			return fmt.Errorf("%w: %q for %s", ErrInvalidAnswer, answer, eventID)
		}
	}
	return nil
}

func compareQuestions(a, b Question) int {
	if rank, other := stateRank(a.State), stateRank(b.State); rank != other {
		return rank - other
	}
	switch {
	case a.VOI != nil && b.VOI == nil:
		return -1
	case a.VOI == nil && b.VOI != nil:
		return 1
	case a.VOI != nil && b.VOI != nil:
		if order := b.VOI.Cmp(*a.VOI); order != 0 {
			return order
		}
	}
	switch {
	case a.ID < b.ID:
		return -1
	case a.ID > b.ID:
		return 1
	}
	return 0
}

func stateRank(state string) int {
	switch state {
	case StateOpen:
		return 0
	case StateDontKnow:
		return 1
	}
	return 2
}
