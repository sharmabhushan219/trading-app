package stockath

import (
	"math"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func location(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func bar(instrument, interval string, high float64, timestamp time.Time) marketdata.Candle {
	return marketdata.Candle{
		Instrument: instrument,
		Interval:   interval,
		Timestamp:  timestamp,
		Open:       high - 2,
		High:       high,
		Low:        high - 3,
		Close:      high - 1,
		Volume:     100,
	}
}

func localTime(t *testing.T, year int, month time.Month, day, hour, minute int) time.Time {
	t.Helper()
	return time.Date(year, month, day, hour, minute, 0, 0, location(t))
}

func validHistory(t *testing.T) History {
	return History{
		Instrument: "RELIANCE",
		AsOf:       localTime(t, 2026, time.December, 18, 15, 10),
		Location:   location(t),
		Daily: []marketdata.Candle{
			bar("RELIANCE", "1d", 100, localTime(t, 2026, time.December, 14, 9, 15)),
			bar("RELIANCE", "1d", 105, localTime(t, 2026, time.December, 15, 9, 15)),
		},
		Weekly: []marketdata.Candle{
			bar("RELIANCE", "1w", 103, localTime(t, 2026, time.November, 30, 9, 15)),
			bar("RELIANCE", "1w", 105, localTime(t, 2026, time.December, 7, 9, 15)),
		},
		Monthly: []marketdata.Candle{
			bar("RELIANCE", "1mo", 102, localTime(t, 2026, time.October, 1, 9, 15)),
			bar("RELIANCE", "1mo", 105, localTime(t, 2026, time.November, 2, 9, 15)),
		},
	}
}

func TestEvaluateAtHistoricalHighOnAllTimeframes(t *testing.T) {
	got, err := Evaluate(105, validHistory(t))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Eligible {
		t.Fatalf("expected ATH eligibility at equality, got %+v", got)
	}
	if got.Daily.HistoricalHigh != 105 || got.Weekly.HistoricalHigh != 105 || got.Monthly.HistoricalHigh != 105 {
		t.Fatalf("unexpected historical highs: %+v", got)
	}
}

func TestEvaluateNewHighOnAllTimeframes(t *testing.T) {
	got, err := Evaluate(106, validHistory(t))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Eligible || !got.Daily.AtOrAboveHistorical || !got.Weekly.AtOrAboveHistorical || !got.Monthly.AtOrAboveHistorical {
		t.Fatalf("expected all timeframe checks to pass: %+v", got)
	}
}

func TestEvaluateFailsWhenOneTimeframeIsNotAtHigh(t *testing.T) {
	history := validHistory(t)
	history.Monthly[1].High = 108
	history.Monthly[1].Open = 106
	history.Monthly[1].Close = 107
	got, err := Evaluate(106, history)
	if err != nil {
		t.Fatal(err)
	}
	if got.Eligible || got.Monthly.AtOrAboveHistorical {
		t.Fatalf("expected monthly check to fail: %+v", got)
	}
}

func TestEvaluateEntryRequiresStrictBreakAbovePreviousDayHigh(t *testing.T) {
	ath, err := Evaluate(106, validHistory(t))
	if err != nil {
		t.Fatal(err)
	}
	atEquality, err := EvaluateEntry(ath, 106)
	if err != nil {
		t.Fatal(err)
	}
	if atEquality.Candidate || atEquality.AbovePreviousHigh {
		t.Fatalf("equality must not count as a breakout: %+v", atEquality)
	}
	above, err := EvaluateEntry(ath, 105.99)
	if err != nil {
		t.Fatal(err)
	}
	if !above.Candidate || !above.AbovePreviousHigh {
		t.Fatalf("expected candidate above previous high: %+v", above)
	}
}

func TestEvaluateEntryRejectsWhenATHFails(t *testing.T) {
	history := validHistory(t)
	history.Daily[1].High = 110
	history.Daily[1].Open = 108
	history.Daily[1].Close = 109
	ath, err := Evaluate(106, history)
	if err != nil {
		t.Fatal(err)
	}
	got, err := EvaluateEntry(ath, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got.Candidate || got.ATHEligible {
		t.Fatalf("expected no candidate when ATH gate fails: %+v", got)
	}
}

func TestEvaluateRejectsMissingHistory(t *testing.T) {
	history := validHistory(t)
	history.Weekly = nil
	_, err := Evaluate(106, history)
	if err == nil || !strings.Contains(err.Error(), "weekly history") {
		t.Fatalf("expected weekly history error, got %v", err)
	}
}

func TestEvaluateRequiresAsOf(t *testing.T) {
	history := validHistory(t)
	history.AsOf = time.Time{}
	_, err := Evaluate(106, history)
	if err == nil || !strings.Contains(err.Error(), "as_of") {
		t.Fatalf("expected missing as_of error, got %v", err)
	}
}

func TestEvaluateRejectsMismatchedInstrument(t *testing.T) {
	history := validHistory(t)
	history.Daily[0].Instrument = "INFY"
	_, err := Evaluate(106, history)
	if err == nil || !strings.Contains(err.Error(), `expected "RELIANCE"`) {
		t.Fatalf("expected instrument mismatch error, got %v", err)
	}
}

func TestEvaluateRejectsWrongTimeframeInterval(t *testing.T) {
	history := validHistory(t)
	history.Weekly[0].Interval = "1d"
	_, err := Evaluate(106, history)
	if err == nil || !strings.Contains(err.Error(), `expected "1w"`) {
		t.Fatalf("expected weekly interval error, got %v", err)
	}
}

func TestEvaluateRejectsCurrentDailySessionBar(t *testing.T) {
	history := validHistory(t)
	history.Daily = append(history.Daily, bar("RELIANCE", "1d", 106, localTime(t, 2026, time.December, 18, 9, 15)))
	_, err := Evaluate(107, history)
	if err == nil || !strings.Contains(err.Error(), "current or a future period") {
		t.Fatalf("expected current daily bar rejection, got %v", err)
	}
}

func TestEvaluateRejectsCurrentWeeklyPeriodBar(t *testing.T) {
	history := validHistory(t)
	history.Weekly = append(history.Weekly, bar("RELIANCE", "1w", 106, localTime(t, 2026, time.December, 14, 9, 15)))
	_, err := Evaluate(107, history)
	if err == nil || !strings.Contains(err.Error(), "current or a future period") {
		t.Fatalf("expected current weekly period rejection, got %v", err)
	}
}

func TestEvaluateRejectsCurrentMonthlyPeriodBar(t *testing.T) {
	history := validHistory(t)
	history.Monthly = append(history.Monthly, bar("RELIANCE", "1mo", 106, localTime(t, 2026, time.December, 1, 9, 15)))
	_, err := Evaluate(107, history)
	if err == nil || !strings.Contains(err.Error(), "current or a future period") {
		t.Fatalf("expected current monthly period rejection, got %v", err)
	}
}

func TestEvaluateRejectsOutOfOrderBars(t *testing.T) {
	history := validHistory(t)
	history.Daily[0], history.Daily[1] = history.Daily[1], history.Daily[0]
	_, err := Evaluate(106, history)
	if err == nil || !strings.Contains(err.Error(), "strictly chronological") {
		t.Fatalf("expected chronological order error, got %v", err)
	}
}

func TestEvaluateRejectsDuplicatePeriodBars(t *testing.T) {
	history := validHistory(t)
	history.Daily[1].Timestamp = history.Daily[0].Timestamp.Add(30 * time.Minute)
	_, err := Evaluate(106, history)
	if err == nil || !strings.Contains(err.Error(), "more than one candle") {
		t.Fatalf("expected duplicate-period error, got %v", err)
	}
}

func TestEvaluateRejectsInvalidOHLC(t *testing.T) {
	history := validHistory(t)
	history.Daily[0].High = math.NaN()
	_, err := Evaluate(106, history)
	if err == nil || !strings.Contains(err.Error(), "finite") {
		t.Fatalf("expected non-finite OHLC validation error, got %v", err)
	}
}

func TestEvaluateRejectsInvalidPrices(t *testing.T) {
	for _, price := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, err := Evaluate(price, validHistory(t)); err == nil {
			t.Errorf("expected invalid current price %v to fail", price)
		}
	}
	ath, err := Evaluate(106, validHistory(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluateEntry(ath, 0); err == nil {
		t.Fatal("expected invalid previous-day high to fail")
	}
}
