package papertrading

import (
	"context"
	"errors"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/strategy"
)

func TestProcessCausalBatchFillsPriorOrdersBeforeEvaluation(t *testing.T) {
	loc := time.FixedZone("IST", 5*3600+30*60)
	start := time.Date(2026, 1, 2, 9, 15, 0, 0, loc)
	instrument := testInstrument()
	portfolio, err := NewPortfolio(Config{StartingCash: mustMoney(t, "10000")}, start)
	if err != nil {
		t.Fatal(err)
	}
	if err := portfolio.SubmitOrder(Order{ID: "first", Instrument: instrument, Side: Buy, Quantity: 2, Type: MarketNextOpen, CreatedAt: start, EligibleAfter: start.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}

	batch := replay.EventBatch{Sequence: 1, AvailableAt: start.Add(2 * time.Minute), Events: []replay.Event{{
		Sequence: 1, Timestamp: start.Add(time.Minute), AvailableAt: start.Add(2 * time.Minute),
		Instrument: &instrument,
		Candle:     marketdata.Candle{Instrument: "ABC", Interval: "1m", Timestamp: start.Add(time.Minute), Open: 100, High: 101, Low: 99, Close: 100.5, Volume: 10},
	}}}
	called := false
	fills, err := portfolio.ProcessCausalBatch(context.Background(), batch, func(context.Context) error {
		called = true
		if portfolio.Positions[InstrumentKey(instrument)].Quantity != 2 {
			t.Fatal("prior order was not filled before strategy evaluation")
		}
		if err := portfolio.SubmitOrder(Order{ID: "second", Instrument: instrument, Side: Buy, Quantity: 1, Type: MarketNextOpen, CreatedAt: batch.AvailableAt, EligibleAfter: batch.AvailableAt.Add(time.Nanosecond)}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("evaluation callback was not called")
	}
	if len(fills) != 1 || fills[0].OrderID != "first" {
		t.Fatalf("unexpected fills: %+v", fills)
	}
	if portfolio.Orders[1].Status != OrderPending {
		t.Fatal("order created during evaluation filled in its own batch")
	}
}

func TestProcessCausalBatchRejectsUnresolvedInstrument(t *testing.T) {
	at := time.Date(2026, 1, 2, 9, 15, 0, 0, time.UTC)
	p, err := NewPortfolio(Config{StartingCash: mustMoney(t, "1000")}, at)
	if err != nil {
		t.Fatal(err)
	}
	batch := replay.EventBatch{Sequence: 1, AvailableAt: at.Add(time.Minute), Events: []replay.Event{{Timestamp: at, AvailableAt: at.Add(time.Minute), Candle: marketdata.Candle{Instrument: "ABC", Interval: "1m", Timestamp: at, Open: 10, High: 11, Low: 9, Close: 10, Volume: 1}}}}
	if _, err := p.ProcessCausalBatch(context.Background(), batch, func(context.Context) error { return nil }); err == nil {
		t.Fatal("expected unresolved instrument error")
	}
}

func TestProcessCausalBatchRollsBackWhenEvaluationFails(t *testing.T) {
	start := time.Date(2026, 1, 2, 9, 15, 0, 0, time.UTC)
	portfolio, err := NewPortfolio(Config{StartingCash: mustMoney(t, "1000")}, start)
	if err != nil {
		t.Fatal(err)
	}
	instrument := testInstrument()
	if err := portfolio.SubmitOrder(Order{ID: "prior", Instrument: instrument, Side: Buy, Quantity: 1, Type: MarketNextOpen, CreatedAt: start, EligibleAfter: start}); err != nil {
		t.Fatal(err)
	}
	batch := testCausalBatch(instrument, start.Add(time.Minute))
	beforeCash, beforeOrders, beforeFills := portfolio.Cash, len(portfolio.Orders), len(portfolio.Fills)
	_, err = portfolio.ProcessCausalBatch(context.Background(), batch, func(context.Context) error { return errors.New("strategy failure") })
	if err == nil {
		t.Fatal("expected evaluator error")
	}
	if portfolio.Cash != beforeCash || len(portfolio.Orders) != beforeOrders || len(portfolio.Fills) != beforeFills || portfolio.Orders[0].Status != OrderPending {
		t.Fatalf("batch mutation was not rolled back: %+v", portfolio)
	}
}

func testCausalBatch(instrument instruments.Instrument, availableAt time.Time) replay.EventBatch {
	start := availableAt.Add(-time.Minute)
	candle := marketdata.Candle{Instrument: instrument.TradingSymbol, Interval: "1m", Timestamp: start, Open: 100, High: 101, Low: 99, Close: 100, Volume: 10}
	return replay.EventBatch{Sequence: 1, AvailableAt: availableAt, Events: []replay.Event{{Sequence: 1, Timestamp: start, AvailableAt: availableAt, Instrument: &instrument, Candle: candle}}}
}

type entryBatchStrategy struct{ instrument instruments.Instrument }

func (s entryBatchStrategy) Name() string { return "entry-fixture" }
func (s entryBatchStrategy) EvaluateBatch(context.Context, replay.EventBatch) ([]strategy.Signal, error) {
	in := s.instrument
	return []strategy.Signal{{Kind: strategy.EntryCandidate, Bias: strategy.Bullish, TargetInstrument: &in, Reason: "fixture entry"}}, nil
}

func TestBatchPaperTradingHandlerConnectsStrategyToNextOpenFills(t *testing.T) {
	instrument := testInstrument()
	start := time.Date(2026, 1, 2, 9, 15, 0, 0, time.UTC)
	portfolio, err := NewPortfolio(Config{StartingCash: mustMoney(t, "10000")}, start)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewBatchPaperTradingHandler(entryBatchStrategy{instrument: instrument}, portfolio, 2)
	if err != nil {
		t.Fatal(err)
	}
	first := testCausalBatch(instrument, start.Add(time.Minute))
	if err := handler(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if len(portfolio.Orders) != 1 || portfolio.Orders[0].Status != OrderPending || len(portfolio.Fills) != 0 {
		t.Fatalf("signal batch must only queue an order: orders=%+v fills=%+v", portfolio.Orders, portfolio.Fills)
	}
	second := testCausalBatch(instrument, start.Add(2*time.Minute))
	second.Events[0].Timestamp = start.Add(time.Minute)
	second.Events[0].Candle.Timestamp = start.Add(time.Minute)
	if err := handler(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	if len(portfolio.Fills) != 1 || portfolio.Fills[0].OrderID != "PAPER-000001" || portfolio.Fills[0].Quantity != 2 {
		t.Fatalf("expected first order to fill at next batch open: %+v", portfolio.Fills)
	}
}
