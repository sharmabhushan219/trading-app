package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketpipe"
)

type fakeRepository struct {
	quoteProvider  string
	quote          marketdata.Quote
	quoteCalls     int
	candleProvider string
	candle         marketdata.Candle
	candleFinal    bool
	candleCalls    int
	batchProvider  string
	batchCandles   []marketdata.Candle
	batchFinal     bool
	batchCalls     int
	err            error
}

func (f *fakeRepository) SaveQuoteEvent(_ context.Context, provider string, quote marketdata.Quote) error {
	f.quoteProvider, f.quote, f.quoteCalls = provider, quote, f.quoteCalls+1
	return f.err
}
func (f *fakeRepository) SaveCandle(_ context.Context, provider string, candle marketdata.Candle, final bool) error {
	f.candleProvider, f.candle, f.candleFinal, f.candleCalls = provider, candle, final, f.candleCalls+1
	return f.err
}
func (f *fakeRepository) SaveCandles(_ context.Context, provider string, candles []marketdata.Candle, final bool) error {
	f.batchProvider, f.batchCandles, f.batchFinal, f.batchCalls = provider, append([]marketdata.Candle(nil), candles...), final, f.batchCalls+1
	return f.err
}

func TestPublishRoutesQuoteEventsToQuoteRepository(t *testing.T) {
	repository := &fakeRepository{}
	sink, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	event, err := marketpipe.NewQuoteEvent("synthetic-stream", marketdata.Quote{
		Instrument: "infy", LastPrice: 1500, ExchangeTime: now, ReceivedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Publish(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if repository.quoteCalls != 1 || repository.quoteProvider != "synthetic-stream" || repository.quote.Instrument != "INFY" {
		t.Fatalf("quote was not routed correctly: %+v", repository)
	}
	if repository.candleCalls != 0 {
		t.Fatalf("unexpected candle writes: %d", repository.candleCalls)
	}
}

func TestPublishRoutesHistoricalCandlesAsFinal(t *testing.T) {
	repository := &fakeRepository{}
	sink, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	candle := marketdata.Candle{Instrument: "infy", Interval: "1m", Timestamp: now, Open: 1500, High: 1502, Low: 1499, Close: 1501, Volume: 100}
	event, err := marketpipe.NewHistoricalCandleEvent("fixture-history", candle, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Publish(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if repository.candleCalls != 1 || !repository.candleFinal || repository.candleProvider != "fixture-history" || repository.candle.Instrument != "INFY" {
		t.Fatalf("candle was not routed correctly: %+v", repository)
	}
	if repository.quoteCalls != 0 {
		t.Fatalf("unexpected quote writes: %d", repository.quoteCalls)
	}
}

func TestPublishRejectsInvalidEventAndPropagatesRepositoryError(t *testing.T) {
	repository := &fakeRepository{}
	sink, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Publish(context.Background(), marketpipe.Event{}); err == nil {
		t.Fatal("expected invalid event to be rejected")
	}
	want := errors.New("database unavailable")
	repository.err = want
	now := time.Now().UTC()
	event, err := marketpipe.NewQuoteEvent("synthetic-stream", marketdata.Quote{Instrument: "INFY", LastPrice: 1, ExchangeTime: now, ReceivedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Publish(context.Background(), event); !errors.Is(err, want) {
		t.Fatalf("error = %v, want repository error", err)
	}
}

func TestPublishBatchRoutesHistoricalEventsToAtomicRepositoryBatch(t *testing.T) {
	repository := &fakeRepository{}
	sink, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	first, err := marketpipe.NewHistoricalCandleEvent("offline-csv-fixture", marketdata.Candle{
		Instrument: "INFY", Interval: "1m", Timestamp: at,
		Open: 100, High: 102, Low: 99, Close: 101, Volume: 10,
	}, at.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	second, err := marketpipe.NewHistoricalCandleEvent("offline-csv-fixture", marketdata.Candle{
		Instrument: "INFY", Interval: "1m", Timestamp: at.Add(time.Minute),
		Open: 101, High: 103, Low: 100, Close: 102, Volume: 12,
	}, at.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.PublishBatch(context.Background(), []marketpipe.Event{first, second}); err != nil {
		t.Fatal(err)
	}
	if repository.batchCalls != 1 || repository.batchProvider != "offline-csv-fixture" || len(repository.batchCandles) != 2 || !repository.batchFinal {
		t.Fatalf("historical batch was not routed correctly: %+v", repository)
	}
	if repository.candleCalls != 0 || repository.quoteCalls != 0 {
		t.Fatalf("batch unexpectedly used single-event repository methods: %+v", repository)
	}
}

func TestPublishBatchRejectsMixedProviderAndQuoteEvents(t *testing.T) {
	repository := &fakeRepository{}
	sink, _ := New(repository)
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	candleEvent, _ := marketpipe.NewHistoricalCandleEvent("fixture-a", marketdata.Candle{
		Instrument: "INFY", Interval: "1m", Timestamp: at,
		Open: 100, High: 102, Low: 99, Close: 101, Volume: 10,
	}, at.Add(time.Second))
	otherProvider, _ := marketpipe.NewHistoricalCandleEvent("fixture-b", marketdata.Candle{
		Instrument: "INFY", Interval: "1m", Timestamp: at.Add(time.Minute),
		Open: 101, High: 103, Low: 100, Close: 102, Volume: 12,
	}, at.Add(time.Second))
	if err := sink.PublishBatch(context.Background(), []marketpipe.Event{candleEvent, otherProvider}); err == nil {
		t.Fatal("expected mixed providers to be rejected")
	}
	if repository.batchCalls != 0 {
		t.Fatal("invalid batch reached persistence")
	}
}
