package stockdecision

import (
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/stockath"
)

func istTime(day int, hour, minute, second int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, second, 0, time.FixedZone("IST", 5*60*60+30*60))
}

func historyBar(interval string, month time.Month, day int, high float64) marketdata.Candle {
	return marketdata.Candle{
		Instrument: "RELIANCE", Interval: interval,
		Timestamp: time.Date(2026, month, day, 9, 15, 0, 0, time.FixedZone("IST", 5*60*60+30*60)),
		Open:      high - 2, High: high, Low: high - 4, Close: high - 1, Volume: 100,
	}
}

func history() stockath.History {
	return stockath.History{
		Instrument: "RELIANCE",
		Daily:      []marketdata.Candle{historyBar("1d", time.December, 17, 105)},
		Weekly:     []marketdata.Candle{historyBar("1w", time.December, 7, 105)},
		Monthly:    []marketdata.Candle{historyBar("1mo", time.November, 2, 105)},
	}
}

func baseSnapshot() Snapshot {
	return Snapshot{
		ObservedAt:      istTime(18, 15, 10, 5),
		Instrument:      "RELIANCE",
		CurrentPrice:    106,
		PreviousDayHigh: 105,
		PreviousDayLow:  99,
		ATHHistory:      history(),
	}
}

func TestEntryCandidateAt1510WhenATHAndPreviousHighPass(t *testing.T) {
	got, err := Evaluate(baseSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != ActionEntryCandidate {
		t.Fatalf("got action %s; want %s", got.Action, ActionEntryCandidate)
	}
	if got.ATHEligible == nil || !*got.ATHEligible {
		t.Fatalf("expected ATH eligibility true, got %+v", got.ATHEligible)
	}
	if got.DecisionKey != "RELIANCE|2026-12-18|15:10" {
		t.Fatalf("unexpected decision key %q", got.DecisionKey)
	}
}

func TestNoEntryAtEqualityWithPreviousDayHigh(t *testing.T) {
	s := baseSnapshot()
	s.CurrentPrice = s.PreviousDayHigh
	got, err := Evaluate(s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != ActionNoAction {
		t.Fatalf("got %s; want %s", got.Action, ActionNoAction)
	}
}

func TestNoEntryWhenATHFails(t *testing.T) {
	s := baseSnapshot()
	s.ATHHistory.Monthly = []marketdata.Candle{historyBar("1mo", time.November, 2, 110)}
	got, err := Evaluate(s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != ActionNoAction {
		t.Fatalf("got %s; want %s", got.Action, ActionNoAction)
	}
	if got.ATHEligible == nil || *got.ATHEligible {
		t.Fatal("expected ATH eligibility false")
	}
}

func TestExitAt1510WhenLivePriceBelowPreviousDayLow(t *testing.T) {
	s := baseSnapshot()
	s.PositionOpen = true
	s.CurrentPrice = 98.99
	// An existing position does not need ATH history to evaluate its exit.
	s.ATHHistory = stockath.History{}
	got, err := Evaluate(s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != ActionExitCandidate {
		t.Fatalf("got %s; want %s", got.Action, ActionExitCandidate)
	}
}

func TestHoldWhenLivePriceEqualsPreviousDayLow(t *testing.T) {
	s := baseSnapshot()
	s.PositionOpen = true
	s.CurrentPrice = s.PreviousDayLow
	got, err := Evaluate(s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != ActionHold {
		t.Fatalf("got %s; want %s", got.Action, ActionHold)
	}
}

func TestExitTakesPrecedenceWhenPositionAlreadyOpen(t *testing.T) {
	s := baseSnapshot()
	s.PositionOpen = true
	s.CurrentPrice = 98
	got, err := Evaluate(s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != ActionExitCandidate {
		t.Fatalf("got %s; want exit", got.Action)
	}
	if got.ATHEligible != nil {
		t.Fatal("ATH must not be evaluated for an open position")
	}
}

func TestRequires1510ISTMinute(t *testing.T) {
	s := baseSnapshot()
	s.ObservedAt = istTime(18, 15, 9, 59)
	_, err := Evaluate(s)
	if err == nil || !strings.Contains(err.Error(), "15:10") {
		t.Fatalf("expected decision-time error, got %v", err)
	}
}

func TestAcceptsEquivalentUTCInstant(t *testing.T) {
	s := baseSnapshot()
	s.ObservedAt = s.ObservedAt.UTC()
	got, err := Evaluate(s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != ActionEntryCandidate {
		t.Fatalf("got %s; want entry candidate", got.Action)
	}
}

func TestRejectsPreviousDayRangeWithLowAboveHigh(t *testing.T) {
	s := baseSnapshot()
	s.PreviousDayLow = 106
	s.PreviousDayHigh = 105
	_, err := Evaluate(s)
	if err == nil {
		t.Fatal("expected invalid previous-day range error")
	}
}
