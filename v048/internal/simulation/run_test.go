package simulation

import (
	"context"
	"errors"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instrumentreplay"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/strategy"
)

func simulationFixtures(t *testing.T) (*instruments.Master, []marketdata.Candle, marketdata.Report, datasetaudit.Config) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	master, err := instruments.NewMaster([]instruments.Instrument{
		{Provider: "fixture", Exchange: "NSE", Segment: "NSE-INDEX", TradingSymbol: "NIFTY50", Token: "NIFTY", Type: instruments.TypeIndex, LotSize: 1, TickSize: 0.05},
		{Provider: "fixture", Exchange: "NFO", Segment: "NFO-OPT", TradingSymbol: "SYNTH_CE", Token: "CE", Type: instruments.TypeOption, Underlying: "NIFTY", Expiry: time.Date(2026, 12, 22, 0, 0, 0, 0, loc), Strike: 26000, OptionType: instruments.Call, LotSize: 1, TickSize: 0.05},
	}, loc)
	if err != nil {
		t.Fatal(err)
	}
	candles := []marketdata.Candle{
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 100, High: 102, Low: 99, Close: 101, Volume: 10},
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 30*time.Minute), Open: 101, High: 103, Low: 100, Close: 102, Volume: 11},
	}
	source := marketdata.Report{RowsRead: 2, ValidRows: 2}
	cfg := datasetaudit.Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}}}
	return master, candles, source, cfg
}

func TestRunAuditsThenReplaysCompleteDataset(t *testing.T) {
	master, candles, source, auditCfg := simulationFixtures(t)
	seen := 0
	result, err := Run(context.Background(), Config{Provider: "fixture", Master: master, Candles: candles, SourceReport: source, Audit: auditCfg}, func(_ context.Context, event instrumentreplay.Event) error {
		seen++
		if event.Sequence != seen {
			t.Fatalf("expected sequence %d, got %d", seen, event.Sequence)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "PASS" {
		t.Fatalf("expected PASS, got %s", result.Status)
	}
	if result.Replay == nil || result.Replay.EventCount != 2 {
		t.Fatalf("unexpected replay summary: %+v", result.Replay)
	}
	if seen != 2 {
		t.Fatalf("expected 2 handler calls, got %d", seen)
	}
}

func TestRunBlocksIncompleteDatasetBeforeReplay(t *testing.T) {
	master, candles, source, auditCfg := simulationFixtures(t)
	candles = candles[:1]
	source.RowsRead = 1
	called := false
	result, err := Run(context.Background(), Config{Provider: "fixture", Master: master, Candles: candles, SourceReport: source, Audit: auditCfg}, func(context.Context, instrumentreplay.Event) error { called = true; return nil })
	if !errors.Is(err, ErrDatasetNotReady) {
		t.Fatalf("expected ErrDatasetNotReady, got %v", err)
	}
	if called {
		t.Fatal("handler must not run for incomplete dataset")
	}
	if result.Status != "INCOMPLETE" {
		t.Fatalf("expected INCOMPLETE, got %s", result.Status)
	}
	if result.Replay != nil {
		t.Fatal("replay summary must be absent when audit blocks replay")
	}
}

type captureStrategy struct {
	seen int
}

func (s *captureStrategy) Name() string { return "capture" }

func (s *captureStrategy) Evaluate(_ context.Context, event replay.Event) ([]strategy.Signal, error) {
	if event.Instrument == nil {
		return nil, errors.New("expected instrument metadata on canonical event")
	}
	if event.Instrument.TradingSymbol != event.Candle.Instrument {
		return nil, errors.New("event metadata does not match candle instrument")
	}
	s.seen++
	return nil, nil
}

func TestStrategyReplayHandlerFitsUnifiedSimulationHandler(t *testing.T) {
	master, candles, source, auditCfg := simulationFixtures(t)
	observer := &captureStrategy{}
	handler, err := strategy.NewReplayHandler(observer, func(context.Context, strategy.Signal) error {
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// This assignment is the compile-time contract check: the strategy adapter
	// and the unified simulation use the same canonical replay event handler.
	var simulationHandler Handler = handler
	result, err := Run(context.Background(), Config{
		Provider: "fixture", Master: master, Candles: candles,
		SourceReport: source, Audit: auditCfg,
	}, simulationHandler)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "PASS" || observer.seen != 2 {
		t.Fatalf("simulation=%s strategy events=%d, want PASS and 2 events", result.Status, observer.seen)
	}
}

func TestRunCausalDeliversOnlyWhenCandlesBecomeAvailable(t *testing.T) {
	master, candles, source, auditCfg := simulationFixtures(t)
	var batches []replay.EventBatch
	result, err := RunCausal(context.Background(), Config{
		Provider: "fixture", Master: master, Candles: candles,
		SourceReport: source, Audit: auditCfg,
	}, replay.FixedIntradayAvailabilityResolver{}, func(_ context.Context, batch replay.EventBatch) error {
		batches = append(batches, batch)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "PASS" || result.CausalReplay == nil {
		t.Fatalf("unexpected causal result: %+v", result)
	}
	if result.CausalReplay.EventCount != 2 || result.CausalReplay.BatchCount != 2 {
		t.Fatalf("unexpected causal summary: %+v", result.CausalReplay)
	}
	loc := auditCfg.Location
	wantFirst := time.Date(2026, 12, 18, 9, 30, 0, 0, loc)
	if len(batches) != 2 || !batches[0].AvailableAt.Equal(wantFirst) {
		t.Fatalf("first batch availability incorrect: %+v", batches)
	}
}

func TestRunCausalBlocksIncompleteDatasetBeforeBatchHandler(t *testing.T) {
	master, candles, source, auditCfg := simulationFixtures(t)
	candles = candles[:1]
	source.RowsRead = 1
	called := false
	result, err := RunCausal(context.Background(), Config{
		Provider: "fixture", Master: master, Candles: candles,
		SourceReport: source, Audit: auditCfg,
	}, replay.FixedIntradayAvailabilityResolver{}, func(context.Context, replay.EventBatch) error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrDatasetNotReady) {
		t.Fatalf("expected ErrDatasetNotReady, got %v", err)
	}
	if called || result.CausalReplay != nil {
		t.Fatal("causal handler must not run when dataset is incomplete")
	}
}

type captureBatchStrategy struct {
	batches []replay.EventBatch
}

func (s *captureBatchStrategy) Name() string { return "capture-batches" }

func (s *captureBatchStrategy) EvaluateBatch(_ context.Context, batch replay.EventBatch) ([]strategy.Signal, error) {
	s.batches = append(s.batches, batch)
	return []strategy.Signal{{Kind: strategy.EntryCandidate, Bias: strategy.Bullish, Reason: "causal batch integration test"}}, nil
}

func TestBatchStrategyAdapterFitsCausalSimulation(t *testing.T) {
	master, candles, source, auditCfg := simulationFixtures(t)
	observer := &captureBatchStrategy{}
	var signals []strategy.Signal
	handler, err := strategy.NewBatchReplayHandler(observer, func(_ context.Context, signal strategy.Signal) error {
		signals = append(signals, signal)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunCausal(context.Background(), Config{
		Provider: "fixture", Master: master, Candles: candles,
		SourceReport: source, Audit: auditCfg,
	}, replay.FixedIntradayAvailabilityResolver{}, handler)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "PASS" || len(observer.batches) != 2 || len(signals) != 2 {
		t.Fatalf("unexpected causal strategy integration: status=%s batches=%d signals=%d", result.Status, len(observer.batches), len(signals))
	}
	if signals[0].EvaluationAvailableAt.IsZero() || len(signals[0].EvaluationEvents) != 1 {
		t.Fatalf("signal provenance missing causal availability: %+v", signals[0])
	}
	if !signals[0].EvaluationAvailableAt.Equal(time.Date(2026, 12, 18, 9, 30, 0, 0, auditCfg.Location)) {
		t.Fatalf("first signal availability = %s, want 09:30", signals[0].EvaluationAvailableAt)
	}
}

func TestCandlesInAuditWindowExcludesOtherDatesAndOutOfWindowBars(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	candles := []marketdata.Candle{
		{Instrument: "X", Interval: "1m", Timestamp: date.Add(9*time.Hour + 14*time.Minute), Open: 1, High: 1, Low: 1, Close: 1, Volume: 1},
		{Instrument: "X", Interval: "1m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 1, High: 1, Low: 1, Close: 1, Volume: 1},
		{Instrument: "X", Interval: "1m", Timestamp: date.Add(9*time.Hour + 16*time.Minute), Open: 1, High: 1, Low: 1, Close: 1, Volume: 1},
		{Instrument: "X", Interval: "1m", Timestamp: date.AddDate(0, 0, 1).Add(9*time.Hour + 15*time.Minute), Open: 1, High: 1, Low: 1, Close: 1, Volume: 1},
	}
	selected, err := candlesInAuditWindow(candles, datasetaudit.Config{SessionDate: date, WindowStart: "09:15", WindowEnd: "09:17", Location: loc})
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 2 || selected[0].Timestamp.Minute() != 15 || selected[1].Timestamp.Minute() != 16 {
		t.Fatalf("unexpected selected candles: %+v", selected)
	}
}
