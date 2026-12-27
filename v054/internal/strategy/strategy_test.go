package strategy

import (
	"context"
	"errors"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

type testStrategy struct {
	name       string
	candidates []Signal
	err        error
	calls      int
	lastEvent  replay.Event
}

func (s *testStrategy) Name() string { return s.name }

func (s *testStrategy) Evaluate(_ context.Context, event replay.Event) ([]Signal, error) {
	s.calls++
	s.lastEvent = event
	return s.candidates, s.err
}

func TestNewReplayHandlerRejectsMissingDependencies(t *testing.T) {
	sink := func(context.Context, Signal) error { return nil }
	if _, err := NewReplayHandler(nil, sink); err == nil {
		t.Fatal("expected nil strategy to be rejected")
	}
	if _, err := NewReplayHandler(&testStrategy{name: "valid"}, nil); err == nil {
		t.Fatal("expected nil sink to be rejected")
	}
	if _, err := NewReplayHandler(&testStrategy{name: "  "}, sink); err == nil {
		t.Fatal("expected empty strategy name to be rejected")
	}
}

func TestReplayHandlerAddsEventProvenance(t *testing.T) {
	strategy := &testStrategy{
		name: "test-breakout",
		candidates: []Signal{{
			Kind:              EntryCandidate,
			Bias:              Bullish,
			Reason:            "test rule satisfied",
			ReferencePrice:    101.5,
			HasReferencePrice: true,
		}},
	}
	var received []Signal
	sink := func(_ context.Context, signal Signal) error {
		received = append(received, signal)
		return nil
	}
	handler, err := NewReplayHandler(strategy, sink)
	if err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 12, 17, 9, 30, 0, 0, time.FixedZone("IST", 5*60*60+30*60))
	candle := marketdata.Candle{Instrument: "NIFTY50", Interval: "15m", Timestamp: at, Open: 100, High: 103, Low: 99, Close: 102, Volume: 10}
	event := replay.Event{Sequence: 1, Timestamp: at, Candle: candle}
	if err := handler(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if strategy.calls != 1 {
		t.Fatalf("expected one strategy evaluation, got %d", strategy.calls)
	}
	if len(received) != 1 {
		t.Fatalf("expected one signal, got %d", len(received))
	}
	got := received[0]
	if got.StrategyName != "test-breakout" || got.SourceInstrument != "NIFTY50" || got.SourceInterval != "15m" || !got.SourceTimestamp.Equal(at) {
		t.Fatalf("unexpected signal provenance: %+v", got)
	}
	if got.ReferencePrice != 101.5 || !got.HasReferencePrice {
		t.Fatalf("unexpected reference price: %+v", got)
	}
}

func TestReplayHandlerPropagatesStrategyError(t *testing.T) {
	want := errors.New("calculation failed")
	s := &testStrategy{name: "broken", err: want}
	handler, err := NewReplayHandler(s, func(context.Context, Signal) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	err = handler(context.Background(), replay.Event{Candle: marketdata.Candle{Instrument: "X", Interval: "1m"}})
	if !errors.Is(err, want) {
		t.Fatalf("expected wrapped strategy error, got %v", err)
	}
}

func TestReplayHandlerRejectsInvalidCandidate(t *testing.T) {
	s := &testStrategy{name: "invalid", candidates: []Signal{{Kind: "buy_now", Bias: Bullish, Reason: "invalid kind"}}}
	called := false
	handler, err := NewReplayHandler(s, func(context.Context, Signal) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = handler(context.Background(), replay.Event{Candle: marketdata.Candle{Instrument: "X", Interval: "1m"}})
	if err == nil {
		t.Fatal("expected invalid candidate to be rejected")
	}
	if called {
		t.Fatal("sink must not receive an invalid candidate")
	}
}

func TestReplayHandlerHonoursCancelledContext(t *testing.T) {
	s := &testStrategy{name: "test"}
	handler, err := NewReplayHandler(s, func(context.Context, Signal) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = handler(ctx, replay.Event{Candle: marketdata.Candle{Instrument: "X", Interval: "1m"}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
	if s.calls != 0 {
		t.Fatalf("strategy should not run after cancellation; got %d calls", s.calls)
	}
}

type testBatchStrategy struct {
	name  string
	batch replay.EventBatch
	calls int
}

func (s *testBatchStrategy) Name() string { return s.name }

func (s *testBatchStrategy) EvaluateBatch(_ context.Context, batch replay.EventBatch) ([]Signal, error) {
	s.calls++
	s.batch = batch
	return []Signal{{Kind: EntryCandidate, Bias: Bullish, Reason: "batch test candidate"}}, nil
}

func TestNewBatchReplayHandlerPreservesWholeAvailabilityBatch(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 30, 0, 0, time.FixedZone("IST", 19800))
	start := at.Add(-time.Minute)
	batch := replay.EventBatch{Sequence: 1, AvailableAt: at, Events: []replay.Event{
		{Sequence: 1, Timestamp: start, AvailableAt: at, Candle: marketdata.Candle{Instrument: "OPTION_CE", Interval: "1m", Timestamp: start, Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 10}},
		{Sequence: 2, Timestamp: start.Add(-15 * time.Minute), AvailableAt: at, Candle: marketdata.Candle{Instrument: "NIFTY50", Interval: "15m", Timestamp: start.Add(-15 * time.Minute), Open: 100, High: 103, Low: 99, Close: 102, Volume: 100}},
	}}
	strategy := &testBatchStrategy{name: "multi-stream-test"}
	var got []Signal
	handler, err := NewBatchReplayHandler(strategy, func(_ context.Context, signal Signal) error {
		got = append(got, signal)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := handler(context.Background(), batch); err != nil {
		t.Fatal(err)
	}
	if strategy.calls != 1 || len(strategy.batch.Events) != 2 {
		t.Fatalf("strategy did not receive full batch: calls=%d events=%d", strategy.calls, len(strategy.batch.Events))
	}
	if len(got) != 1 {
		t.Fatalf("signals = %d, want 1", len(got))
	}
	if !got[0].EvaluationAvailableAt.Equal(at) || len(got[0].EvaluationEvents) != 2 {
		t.Fatalf("signal lacks batch evaluation provenance: %+v", got[0])
	}
	if got[0].SourceInstrument != "" {
		t.Fatalf("multi-event signal should not pretend to have one source instrument: %q", got[0].SourceInstrument)
	}
}

func TestNewBatchReplayHandlerRejectsMixedAvailabilityTimes(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 30, 0, 0, time.FixedZone("IST", 19800))
	strategy := &testBatchStrategy{name: "mixed-time-test"}
	handler, err := NewBatchReplayHandler(strategy, func(context.Context, Signal) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	batch := replay.EventBatch{AvailableAt: at, Events: []replay.Event{{AvailableAt: at}, {AvailableAt: at.Add(time.Minute)}}}
	if err := handler(context.Background(), batch); err == nil {
		t.Fatal("expected mixed availability batch to be rejected")
	}
}
