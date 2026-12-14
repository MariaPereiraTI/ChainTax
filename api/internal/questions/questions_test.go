package questions

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"chaintax/api/internal/costing"
	"chaintax/api/internal/decimal"
	"chaintax/api/internal/ledger"
)

var start = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

func dec(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func price(t *testing.T, lo, hi string) *costing.Interval {
	t.Helper()
	return &costing.Interval{Lo: dec(t, lo), Hi: dec(t, hi)}
}

func move(t *testing.T, id string, day int, direction costing.Direction, quantity string, unit *costing.Interval, ambiguous bool) Movement {
	t.Helper()
	return Movement{
		Movement: costing.Movement{
			ID:        id,
			At:        start.AddDate(0, 0, day),
			Direction: direction,
			Quantity:  dec(t, quantity),
			UnitPrice: unit,
		},
		Ambiguous: ambiguous,
	}
}

// holding: 10 received (ambiguous, market 1 to 1.2), 5 bought at 2, 12 sold
// at 3, then 1 more received (ambiguous, market 5) and never sold.
//
// FIFO sells the 10 received and 2 bought. Proceeds are 36 and the bought part
// costs 4. The received part costs 10 x [0, 1.2] while open, [10, 12] at
// market value and 0 at no cost, so the gain is [20, 32] (width 12), [20, 22]
// (width 2) or 32 (width 0). VOI = 12 - max(2, 0) = 10. The last receipt is
// never sold, so its answer changes nothing: VOI 0.
func holding(t *testing.T) Holding {
	return Holding{Asset: "TOKEN", Movements: []Movement{
		move(t, "sig1:0", 1, costing.In, "10", price(t, "1", "1.2"), true),
		move(t, "sig2:1", 2, costing.In, "5", price(t, "2", "2"), false),
		move(t, "sig3:0", 3, costing.Out, "12", price(t, "3", "3"), false),
		move(t, "sig4:0", 4, costing.In, "1", price(t, "5", "5"), true),
	}}
}

func summary(queue []Question) []string {
	lines := make([]string, 0, len(queue))
	for _, question := range queue {
		voi := "none"
		if question.VOI != nil {
			voi = question.VOI.String()
		}
		lines = append(lines, question.ID+" "+question.State+" "+question.Answer+" voi="+voi)
	}
	return lines
}

func TestQueueOrdersByValueOfInformation(t *testing.T) {
	for _, method := range []costing.Method{costing.FIFO, costing.AverageCost} {
		t.Run(string(method), func(t *testing.T) {
			queue, err := Queue(method, []Holding{holding(t)}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(queue) != 2 || queue[0].EventID != "sig1:0" || queue[1].EventID != "sig4:0" {
				t.Fatalf("queue = %q", summary(queue))
			}
			if !slices.Equal(queue[0].Hypotheses, []string{MarketValue, NoCost}) {
				t.Fatalf("hypotheses = %v", queue[0].Hypotheses)
			}
			if queue[1].VOI == nil || !queue[1].VOI.IsZero() {
				t.Fatalf("unsold receipt: %q", summary(queue))
			}
			if method == costing.FIFO && queue[0].VOI.Cmp(dec(t, "10")) != 0 {
				t.Fatalf("FIFO VOI = %s, want 10", queue[0].VOI)
			}
			if queue[0].VOI.Sign() <= 0 {
				t.Fatalf("VOI = %s, want positive", queue[0].VOI)
			}
		})
	}
}

func TestAnswersNarrowTheResult(t *testing.T) {
	for answer, wantGain := range map[string]costing.Interval{
		"":          {Lo: dec(t, "20"), Hi: dec(t, "32")},
		DontKnow:    {Lo: dec(t, "20"), Hi: dec(t, "32")},
		MarketValue: {Lo: dec(t, "20"), Hi: dec(t, "22")},
		NoCost:      {Lo: dec(t, "32"), Hi: dec(t, "32")},
	} {
		ledger, err := costing.Run(costing.FIFO, Resolve(holding(t), map[string]string{"sig1:0": answer}))
		if err != nil {
			t.Fatal(err)
		}
		gain := ledger.Total.Gain
		if gain == nil || gain.Lo.Cmp(wantGain.Lo) != 0 || gain.Hi.Cmp(wantGain.Hi) != 0 {
			t.Fatalf("answer %q: gain = %+v, want %+v", answer, gain, wantGain)
		}
	}
}

func TestQueueStatesAndTies(t *testing.T) {
	h := holding(t)
	h.Movements = append(h.Movements, move(t, "sig0:0", 5, costing.In, "1", price(t, "5", "5"), true))
	queue, err := Queue(costing.FIFO, []Holding{h}, map[string]string{"sig1:0": NoCost, "sig4:0": DontKnow})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"q:sig0:0 open  voi=0.000000",
		"q:sig4:0 dont_know  voi=0.000000",
		"q:sig1:0 answered no_cost voi=none",
	}
	if got := summary(queue); !slices.Equal(got, want) {
		t.Fatalf("queue =\n%q\nwant\n%q", got, want)
	}
}

func TestReceiptWithoutPriceHasNoVOI(t *testing.T) {
	h := holding(t)
	h.Movements = append(h.Movements, move(t, "sig5:0", 0, costing.In, "3", nil, true))
	queue, err := Queue(costing.FIFO, []Holding{h}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, question := range queue {
		if (question.VOI == nil) != (question.EventID == "sig5:0") {
			t.Fatalf("queue = %q", summary(queue))
		}
	}
	// It still ranks after every question with a VOI.
	if queue[len(queue)-1].EventID != "sig5:0" {
		t.Fatalf("queue = %q", summary(queue))
	}
}

func TestQueueIsReproducible(t *testing.T) {
	first, err := Queue(costing.FIFO, []Holding{holding(t)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		again, err := Queue(costing.FIFO, []Holding{holding(t)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(summary(again), summary(first)) {
			t.Fatalf("queue changed: %q vs %q", summary(again), summary(first))
		}
	}
}

func TestQueueRejectsBadInput(t *testing.T) {
	if _, err := Queue(costing.FIFO, []Holding{holding(t)}, map[string]string{"sig1:0": "maybe"}); !errors.Is(err, ErrInvalidAnswer) {
		t.Fatalf("error = %v, want ErrInvalidAnswer", err)
	}
	h := holding(t)
	h.Movements = append(h.Movements, h.Movements[0])
	if _, err := Queue(costing.FIFO, []Holding{h}, nil); !errors.Is(err, ErrDuplicateEvent) {
		t.Fatalf("error = %v, want ErrDuplicateEvent", err)
	}
}

func TestAnswerIsSealedAndReadBack(t *testing.T) {
	book, err := ledger.Open(context.Background(), &ledger.MemoryStore{})
	if err != nil {
		t.Fatal(err)
	}
	var records []ledger.Record
	for _, answer := range []struct{ event, value string }{
		{"sig1:0", DontKnow},
		{"sig4:0", MarketValue},
		{"sig1:0", NoCost}, // a correction is a new record
	} {
		draft, err := AnswerDraft(book.Head(), answer.event, answer.value, start)
		if err != nil {
			t.Fatal(err)
		}
		record, err := book.Append(context.Background(), draft)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	if err := ledger.Verify(records); err != nil {
		t.Fatal(err)
	}
	answers, err := AnswersFromLedger(records)
	if err != nil {
		t.Fatal(err)
	}
	if len(answers) != 2 || answers["sig1:0"] != NoCost || answers["sig4:0"] != MarketValue {
		t.Fatalf("answers = %v", answers)
	}
	if string(records[0].Payload) != `{"event_id":"sig1:0","question_id":"q:sig1:0","value":"dont_know"}` {
		t.Fatalf("payload = %s", records[0].Payload)
	}
}

func TestAnswerDraftRejectsBadInput(t *testing.T) {
	if _, err := AnswerDraft(ledger.GenesisHash, "sig1:0", "sold", start); !errors.Is(err, ErrInvalidAnswer) {
		t.Fatalf("error = %v, want ErrInvalidAnswer", err)
	}
	if _, err := AnswerDraft("abc", "sig1:0", NoCost, start); !errors.Is(err, ledger.ErrInvalidRecord) {
		t.Fatalf("error = %v, want ErrInvalidRecord", err)
	}
}

func TestAnswersFromLedgerRejectsAForgedPayload(t *testing.T) {
	record, err := ledger.Seal(ledger.GenesisHash, ledger.Draft{
		Type: RecordType, ID: "ans:x", CreatedAt: start,
		Payload: AnswerPayload{QuestionID: "q:other", EventID: "sig1:0", Value: NoCost},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AnswersFromLedger([]ledger.Record{record}); !errors.Is(err, ErrInvalidAnswer) {
		t.Fatalf("error = %v, want ErrInvalidAnswer", err)
	}
}
