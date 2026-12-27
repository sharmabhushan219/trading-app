package stockresearch

import (
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/stockath"
	"trading-gate-offline-data-proof/internal/stockdecision"
)

func testBar(interval string, day int, high float64) marketdata.Candle {
	loc := time.FixedZone("IST", 5*60*60+30*60)
	month := time.December
	switch interval {
	case "1w":
		month = time.November
	case "1mo":
		if day == 1 {
			month = time.October
		} else {
			month = time.November
		}
	}
	return marketdata.Candle{Instrument: "RELIANCE", Interval: interval,
		Timestamp: time.Date(2026, month, day, 9, 15, 0, 0, loc),
		Open:      high - 2, High: high, Low: high - 4, Close: high - 1, Volume: 100}
}
func validInput(open bool, price float64) Input {
	loc := time.FixedZone("IST", 5*60*60+30*60)
	return Input{Snapshot: stockdecision.Snapshot{
		ObservedAt: time.Date(2026, time.December, 18, 15, 10, 5, 0, loc),
		Instrument: "RELIANCE", CurrentPrice: price, PreviousDayHigh: 105,
		PreviousDayLow: 99, PositionOpen: open,
		ATHHistory: stockath.History{Instrument: "RELIANCE",
			Daily:   []marketdata.Candle{testBar("1d", 14, 100), testBar("1d", 15, 105)},
			Weekly:  []marketdata.Candle{testBar("1w", 2, 103), testBar("1w", 9, 105)},
			Monthly: []marketdata.Candle{testBar("1mo", 1, 102), testBar("1mo", 2, 105)},
		},
	}}
}
func TestReportExplainsAvailableHistoryAndEntry(t *testing.T) {
	got, err := Evaluate(validInput(false, 106))
	if err != nil {
		t.Fatal(err)
	}
	if got.DecisionAction != stockdecision.ActionEntryCandidate {
		t.Fatalf("action=%s", got.DecisionAction)
	}
	if got.Daily.BarsChecked != 2 || got.Daily.HistoricalHigh != 105 {
		t.Fatalf("daily: %+v", got.Daily)
	}
	if got.ATHScope != ATHScopeAvailableHistory || got.LifetimeATHVerified || got.StrictStrategyEligible {
		t.Fatalf("scope: %+v", got)
	}
	if got.CoverageStatus != CoverageNotAssessed {
		t.Fatalf("coverage=%s", got.CoverageStatus)
	}
}
func TestExitIsIntradayNotEndOfDay(t *testing.T) {
	got, err := Evaluate(validInput(true, 98))
	if err != nil {
		t.Fatal(err)
	}
	if got.DecisionAction != stockdecision.ActionExitCandidate || !got.Exit.IntradayCandidate {
		t.Fatalf("exit: %+v", got.Exit)
	}
	if got.Exit.EndOfDayCloseConfirmed {
		t.Fatal("15:10 snapshot cannot confirm end-of-day close")
	}
}
func TestEqualityDoesNotTriggerExit(t *testing.T) {
	got, err := Evaluate(validInput(true, 99))
	if err != nil {
		t.Fatal(err)
	}
	if got.Exit.IntradayCandidate || got.DecisionAction != stockdecision.ActionHold {
		t.Fatalf("exit: %+v", got.Exit)
	}
}
func TestRejectsMissingTimeframeHistory(t *testing.T) {
	input := validInput(false, 106)
	input.Snapshot.ATHHistory.Monthly = nil
	if _, err := Evaluate(input); err == nil {
		t.Fatal("expected missing monthly history error")
	}
}
