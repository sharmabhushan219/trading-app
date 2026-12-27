package instrumentreplay

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

func loadMaster(t *testing.T) (*instruments.Master, *time.Location) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	master, err := instruments.LoadCSV(filepath.Join("..", "..", "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	return master, loc
}

func sampleCandles() []marketdata.Candle {
	loc := time.FixedZone("IST", 5*60*60+30*60)
	return []marketdata.Candle{
		{Instrument: "SYNTH_NIFTY_20261222_26000_CE", Interval: "1m", Timestamp: time.Date(2026, 12, 18, 9, 16, 0, 0, loc), Open: 110, High: 113, Low: 109, Close: 112, Volume: 100},
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: time.Date(2026, 12, 18, 9, 15, 0, 0, loc), Open: 26000, High: 26020, Low: 25990, Close: 26010, Volume: 1000},
		{Instrument: "SYNTH_NIFTY_20261222_26000_PE", Interval: "5m", Timestamp: time.Date(2026, 12, 18, 9, 15, 0, 0, loc), Open: 100, High: 102, Low: 99, Close: 101, Volume: 80},
	}
}

func TestRunResolvesAndSortsEventsChronologically(t *testing.T) {
	master, loc := loadMaster(t)
	var got []Event
	summary, err := Run(context.Background(), master, "fixture", sampleCandles(), loc, func(_ context.Context, event Event) error {
		got = append(got, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || summary.EventCount != 3 {
		t.Fatalf("events=%d summary=%+v, want 3", len(got), summary)
	}
	if got[0].Instrument == nil {
		t.Fatal("instrument-aware replay must populate canonical event metadata")
	}
	if got[0].Instrument.TradingSymbol != "NIFTY50" {
		t.Fatalf("first event = %s, want NIFTY50", got[0].Instrument.TradingSymbol)
	}
	if !got[0].Timestamp.Before(got[2].Timestamp) {
		t.Fatal("events were not sorted chronologically")
	}
	if summary.CountsByType[string(instruments.TypeOption)] != 2 || summary.CountsByType[string(instruments.TypeIndex)] != 1 {
		t.Fatalf("unexpected type counts: %+v", summary.CountsByType)
	}
}

func TestRunRejectsUnknownInstrument(t *testing.T) {
	master, loc := loadMaster(t)
	candles := sampleCandles()[:1]
	candles[0].Instrument = "UNKNOWN_SYMBOL"
	_, err := Run(context.Background(), master, "fixture", candles, loc, func(context.Context, Event) error { return nil })
	if err == nil {
		t.Fatal("expected unknown instrument to be rejected")
	}
}

func TestRunRejectsWrongProviderNamespace(t *testing.T) {
	master, loc := loadMaster(t)
	_, err := Run(context.Background(), master, "zerodha", sampleCandles(), loc, func(context.Context, Event) error { return nil })
	if err == nil {
		t.Fatal("expected provider namespace mismatch to be rejected")
	}
}

func TestRunRejectsOptionCandleAfterExpiry(t *testing.T) {
	master, loc := loadMaster(t)
	candles := sampleCandles()[:1]
	candles[0].Timestamp = time.Date(2026, 12, 23, 9, 16, 0, 0, loc)
	_, err := Run(context.Background(), master, "fixture", candles, loc, func(context.Context, Event) error { return nil })
	if err == nil {
		t.Fatal("expected post-expiry option candle to be rejected")
	}
}

func TestRunRejectsDuplicateCandles(t *testing.T) {
	master, loc := loadMaster(t)
	candles := sampleCandles()
	candles = append(candles, candles[0])
	_, err := Run(context.Background(), master, "fixture", candles, loc, func(context.Context, Event) error { return nil })
	if err == nil {
		t.Fatal("expected duplicate candle to be rejected")
	}
}

func TestRunPropagatesHandlerError(t *testing.T) {
	master, loc := loadMaster(t)
	want := errors.New("stop")
	_, err := Run(context.Background(), master, "fixture", sampleCandles(), loc, func(context.Context, Event) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped stop", err)
	}
}

func TestRunRejectsNilHandler(t *testing.T) {
	master, loc := loadMaster(t)
	_, err := Run(context.Background(), master, "fixture", sampleCandles(), loc, nil)
	if !errors.Is(err, ErrNilHandler) {
		t.Fatalf("error = %v, want ErrNilHandler", err)
	}
}

func TestRunCausalBatchesGroupsCandlesByAvailabilityNotStart(t *testing.T) {
	master, loc := loadMaster(t)
	start := time.Date(2026, 12, 18, 9, 15, 0, 0, loc)
	candles := []marketdata.Candle{
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: start, Open: 26000, High: 26020, Low: 25990, Close: 26010, Volume: 1000},
		{Instrument: "SYNTH_NIFTY_20261222_26000_CE", Interval: "1m", Timestamp: start.Add(14 * time.Minute), Open: 110, High: 111, Low: 109, Close: 110.5, Volume: 100},
		{Instrument: "SYNTH_NIFTY_20261222_26000_PE", Interval: "5m", Timestamp: start.Add(10 * time.Minute), Open: 100, High: 102, Low: 99, Close: 101, Volume: 80},
	}
	var delivered []replay.EventBatch
	summary, err := RunCausalBatches(context.Background(), master, "fixture", candles, loc, replay.FixedIntradayAvailabilityResolver{}, func(_ context.Context, batch replay.EventBatch) error {
		delivered = append(delivered, batch)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.EventCount != 3 || summary.BatchCount != 1 {
		t.Fatalf("unexpected causal summary: %+v", summary)
	}
	if len(delivered) != 1 || len(delivered[0].Events) != 3 {
		t.Fatalf("expected one simultaneous batch with three events, got %+v", delivered)
	}
	wantAvailable := start.Add(15 * time.Minute)
	if !delivered[0].AvailableAt.Equal(wantAvailable) {
		t.Fatalf("batch available at %s, want %s", delivered[0].AvailableAt, wantAvailable)
	}
	if summary.CountsByType[string(instruments.TypeIndex)] != 1 || summary.CountsByType[string(instruments.TypeOption)] != 2 {
		t.Fatalf("unexpected instrument type counts: %+v", summary.CountsByType)
	}
	for _, event := range delivered[0].Events {
		if event.Instrument == nil {
			t.Fatal("causal instrument replay must resolve every instrument")
		}
		if !event.AvailableAt.Equal(wantAvailable) {
			t.Fatalf("event availability = %s, want %s", event.AvailableAt, wantAvailable)
		}
	}
}

func TestRunCausalBatchesPreventsLookAheadAcrossIntervals(t *testing.T) {
	master, loc := loadMaster(t)
	start := time.Date(2026, 12, 18, 9, 15, 0, 0, loc)
	candles := []marketdata.Candle{
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: start, Open: 26000, High: 26020, Low: 25990, Close: 26010, Volume: 1000},
		{Instrument: "SYNTH_NIFTY_20261222_26000_CE", Interval: "1m", Timestamp: start, Open: 110, High: 111, Low: 109, Close: 110.5, Volume: 100},
	}
	var delivered []replay.EventBatch
	_, err := RunCausalBatches(context.Background(), master, "fixture", candles, loc, replay.FixedIntradayAvailabilityResolver{}, func(_ context.Context, batch replay.EventBatch) error {
		delivered = append(delivered, batch)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 2 {
		t.Fatalf("got %d batches, want 2", len(delivered))
	}
	if !delivered[0].AvailableAt.Equal(start.Add(time.Minute)) {
		t.Fatalf("first batch availability = %s, want 09:16", delivered[0].AvailableAt)
	}
	if delivered[0].Events[0].Candle.Interval != "1m" {
		t.Fatalf("first available event interval = %s, want 1m", delivered[0].Events[0].Candle.Interval)
	}
	if !delivered[1].AvailableAt.Equal(start.Add(15 * time.Minute)) {
		t.Fatalf("second batch availability = %s, want 09:30", delivered[1].AvailableAt)
	}
	if delivered[1].Events[0].Candle.Interval != "15m" {
		t.Fatalf("second available event interval = %s, want 15m", delivered[1].Events[0].Candle.Interval)
	}
}
