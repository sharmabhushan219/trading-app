package stockstrategy

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/strategy"
)

func TestCausal1510EntryCandidateUsesCompletedBars(t *testing.T) {
	s, loc := fixtureStrategy(t, false)
	at := time.Date(2026, 12, 18, 15, 10, 0, 0, loc)
	signals, err := s.EvaluateBatch(context.Background(), decisionBatch(at, 106))
	if err != nil {
		t.Fatal(err)
	}
	if len(signals) != 1 || signals[0].Kind != strategy.EntryCandidate {
		t.Fatalf("expected one entry candidate, got %#v", signals)
	}
	if signals[0].TargetInstrument == nil || signals[0].TargetInstrument.TradingSymbol != "RELIANCE" {
		t.Fatalf("missing explicit equity target: %#v", signals[0])
	}
	if !signals[0].HasReferencePrice || signals[0].ReferencePrice != 106 {
		t.Fatalf("wrong reference price: %#v", signals[0])
	}
}

func TestCausal1510ExitCandidateUsesPortfolioPosition(t *testing.T) {
	s, loc := fixtureStrategy(t, true)
	at := time.Date(2026, 12, 18, 15, 10, 0, 0, loc)
	signals, err := s.EvaluateBatch(context.Background(), decisionBatch(at, 99))
	if err != nil {
		t.Fatal(err)
	}
	if len(signals) != 1 || signals[0].Kind != strategy.ExitCandidate {
		t.Fatalf("expected one exit candidate, got %#v", signals)
	}
	if signals[0].Bias != strategy.Bearish {
		t.Fatalf("exit candidate should carry bearish bias: %#v", signals[0])
	}
}

func TestStrategyDoesNotUse15mOr15_10StartCandleAs1510Snapshot(t *testing.T) {
	s, loc := fixtureStrategy(t, false)
	at := time.Date(2026, 12, 18, 15, 10, 0, 0, loc)
	batch := decisionBatch(at, 106)
	batch.Events[0].Candle.Interval = "15m"
	signals, err := s.EvaluateBatch(context.Background(), batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(signals) != 0 {
		t.Fatalf("unexpected signal from non-1m candle: %#v", signals)
	}

	later := at.Add(time.Minute)
	signals, err = s.EvaluateBatch(context.Background(), decisionBatch(later, 106))
	if err != nil {
		t.Fatal(err)
	}
	if len(signals) != 0 {
		t.Fatalf("unexpected signal at 15:11: %#v", signals)
	}
}

func fixtureStrategy(t *testing.T, positionOpen bool) (*Strategy, *time.Location) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..")
	master, err := instruments.LoadCSV(filepath.Join(root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	load := func(name string) []marketdata.Candle {
		t.Helper()
		candles, _, readErr := marketdata.ReadCSVWithOptions(filepath.Join(root, "testdata", name), marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
		if readErr != nil {
			t.Fatal(readErr)
		}
		out := make([]marketdata.Candle, 0)
		for _, candle := range candles {
			if candle.Instrument == "RELIANCE" {
				out = append(out, candle)
			}
		}
		return out
	}
	s, err := New(Config{Master: master, Provider: "fixture", Location: loc,
		HistoryBySymbol: map[string]History{"RELIANCE": {Daily: load("stock_ath_daily.csv"), Weekly: load("stock_ath_weekly.csv"), Monthly: load("stock_ath_monthly.csv")}},
		IsPositionOpen:  func(instruments.Instrument) bool { return positionOpen },
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, loc
}

func decisionBatch(availableAt time.Time, close float64) replay.EventBatch {
	start := availableAt.Add(-time.Minute)
	candle := marketdata.Candle{Instrument: "RELIANCE", Interval: "1m", Timestamp: start, Open: close, High: close, Low: close, Close: close, Volume: 1000}
	return replay.EventBatch{Sequence: 1, AvailableAt: availableAt, Events: []replay.Event{{Sequence: 1, Timestamp: start, AvailableAt: availableAt, Candle: candle}}}
}
