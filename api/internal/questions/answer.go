package questions

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"chaintax/api/internal/ledger"
)

// RecordType is the ledger type of a sealed answer.
const RecordType = "answer"

// answerIDLength is how many hex digits of prev_hash name an answer record.
const answerIDLength = 16

// eventIDPattern keeps the question id within the ledger's field rules
// (128 characters, letters, digits and _ . : -) once QuestionPrefix is added.
var eventIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,125}$`)

// ValidEventID reports whether eventID can be asked about and recorded.
func ValidEventID(eventID string) bool { return eventIDPattern.MatchString(eventID) }

// AnswerPayload is what a sealed answer records (technical document §8.2).
type AnswerPayload struct {
	QuestionID string `json:"question_id"`
	EventID    string `json:"event_id"`
	Value      string `json:"value"`
}

// AnswerDraft prepares the ledger record of an answer to the question about
// eventID, to be sealed after prevHash. Its id comes from prevHash, which
// is unique in a chain, so the same answer at another position gets another
// id.
func AnswerDraft(prevHash, eventID, value string, at time.Time) (ledger.Draft, error) {
	if !ValidAnswer(value) {
		return ledger.Draft{}, fmt.Errorf("%w: %q", ErrInvalidAnswer, value)
	}
	if !ValidEventID(eventID) {
		return ledger.Draft{}, fmt.Errorf("%w: event id", ErrInvalidAnswer)
	}
	if len(prevHash) < answerIDLength {
		return ledger.Draft{}, fmt.Errorf("%w: prev_hash too short", ledger.ErrInvalidRecord)
	}
	return ledger.Draft{
		Type:      RecordType,
		ID:        "ans:" + prevHash[:answerIDLength],
		CreatedAt: at,
		Payload:   AnswerPayload{QuestionID: QuestionID(eventID), EventID: eventID, Value: value},
	}, nil
}

// AnswersFromLedger reads the answers in a verified chain. A later answer to
// the same event replaces an earlier one: a correction is a new record, never
// an edit. Records of other types are skipped.
func AnswersFromLedger(records []ledger.Record) (map[string]string, error) {
	answers := make(map[string]string)
	for _, record := range records {
		if record.Type != RecordType {
			continue
		}
		var payload AnswerPayload
		if err := json.Unmarshal(record.Payload, &payload); err != nil {
			return nil, fmt.Errorf("answer %s: %w", record.ID, err)
		}
		if !ValidAnswer(payload.Value) || !ValidEventID(payload.EventID) || payload.QuestionID != QuestionID(payload.EventID) {
			return nil, fmt.Errorf("answer %s: %w", record.ID, ErrInvalidAnswer)
		}
		answers[payload.EventID] = payload.Value
	}
	return answers, nil
}
