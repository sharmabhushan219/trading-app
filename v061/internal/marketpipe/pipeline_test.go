package marketpipe

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

type fakeStreamProvider struct {
	name       string
	quotes     []marketdata.Quote
	ignoreEmit bool
}

func (f fakeStreamProvider) Name() string { return f.name }
func (f fakeStreamProvider) Stream(ctx context.Context, instruments []string, emit func(marketdata.Quote) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(instruments) == 0 {
		return errors.New("no instruments received")
	}
	for _, quote := range f.quotes {
		if err := emit(quote); err != nil && !f.ignoreEmit {
			return err
		}
	}
	return nil
}

type concurrentStreamProvider struct {
	quotes []marketdata.Quote
}

func (concurrentStreamProvider) Name() string { return "concurrent-fixture" }
func (f concurrentStreamProvider) Stream(ctx context.Context, instruments []string, emit func(marketdata.Quote) error) error {
	var wg sync.WaitGroup
	errCh := make(chan error, len(f.quotes))
	for _, quote := range f.quotes {
		quote := quote
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := emit(quote); err != nil {
				errCh <- err
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}

type fakeHistorySource struct {
	name    string
	candles []marketdata.Candle
	err     error
}

func (f fakeHistorySource) Name() string { return f.name }
func (f fakeHistorySource) GetHistoricalCandles(ctx context.Context, _ marketdata.HistoricalRequest) ([]marketdata.Candle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.candles, f.err
}

type recordingSink struct {
	mu     sync.Mutex
	events []Event
	failAt int
	err    error
}

func (s *recordingSink) Publish(_ context.Context, event Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failAt > 0 && len(s.events)+1 == s.failAt {
		return s.err
	}
	s.events = append(s.events, event)
	return nil
}
func (s *recordingSink) snapshot() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Event(nil), s.events...)
	return out
}

func fixedTime() time.Time { return time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC) }
func validQuote(symbol string, price float64, at time.Time) marketdata.Quote {
	return marketdata.Quote{Instrument: symbol, LastPrice: price, ExchangeTime: at, ReceivedAt: at}
}
func validCandle(symbol string, at time.Time, close float64) marketdata.Candle {
	return marketdata.Candle{Instrument: symbol, Interval: "1m", Timestamp: at, Open: close - 1, High: close + 1, Low: close - 2, Close: close, Volume: 100}
}

func TestNewQuoteEventNormalizesAndValidatesPayload(t *testing.T) {
	at := fixedTime()
	event, err := NewQuoteEvent(" synthetic-stream ", validQuote(" infy ", 1500, at))
	if err != nil {
		t.Fatal(err)
	}
	if event.Provider != "synthetic-stream" || event.Instrument != "INFY" || event.Kind != KindQuote {
		t.Fatalf("unexpected event envelope: %+v", event)
	}
	if event.Quote == nil || event.Candle != nil {
		t.Fatalf("unexpected payload shape: %+v", event)
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("event failed validation: %v", err)
	}
}

func TestEventRejectsAmbiguousPayload(t *testing.T) {
	at := fixedTime()
	event, err := NewQuoteEvent("synthetic-stream", validQuote("INFY", 1500, at))
	if err != nil {
		t.Fatal(err)
	}
	candle := validCandle("INFY", at, 1500)
	event.Candle = &candle
	if err := event.Validate(); err == nil || !strings.Contains(err.Error(), "only a quote payload") {
		t.Fatalf("expected ambiguous payload error, got %v", err)
	}
}

func TestCaptureQuoteStreamUsesCanonicalEventPath(t *testing.T) {
	at := fixedTime()
	sink := &recordingSink{}
	pipeline, err := New(sink, Config{})
	if err != nil {
		t.Fatal(err)
	}
	provider := fakeStreamProvider{name: "synthetic-stream", quotes: []marketdata.Quote{
		validQuote("infy", 1500, at), validQuote("TCS", 4000, at.Add(time.Second)),
	}}
	result, err := pipeline.CaptureQuoteStream(context.Background(), provider, []string{" infy ", "tcs"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Mode != "STREAM" || result.EventsRead != 2 || result.EventsPublished != 2 {
		t.Fatalf("unexpected stream result: %+v", result)
	}
	events := sink.snapshot()
	if len(events) != 2 || events[0].Kind != KindQuote || events[0].Instrument != "INFY" || events[1].Instrument != "TCS" {
		t.Fatalf("unexpected normalized stream events: %+v", events)
	}
	if result.FirstExchangeTime == nil || !result.FirstExchangeTime.Equal(at) || result.LastExchangeTime == nil || !result.LastExchangeTime.Equal(at.Add(time.Second)) {
		t.Fatalf("unexpected exchange-time bounds: %+v", result)
	}
}

func TestCaptureQuoteStreamSerializesConcurrentCallbacks(t *testing.T) {
	at := fixedTime()
	quotes := make([]marketdata.Quote, 20)
	for i := range quotes {
		quotes[i] = validQuote("INFY", float64(100+i), at.Add(time.Duration(i)*time.Second))
	}
	sink := &recordingSink{}
	pipeline, _ := New(sink, Config{})
	result, err := pipeline.CaptureQuoteStream(context.Background(), concurrentStreamProvider{quotes: quotes}, []string{"INFY"})
	if err != nil {
		t.Fatal(err)
	}
	if result.EventsRead != len(quotes) || result.EventsPublished != len(quotes) || len(sink.snapshot()) != len(quotes) {
		t.Fatalf("concurrent stream counts were lost: result=%+v persisted=%d", result, len(sink.snapshot()))
	}
}

func TestCaptureQuoteStreamPreservesSinkFailureEvenIfProviderIgnoresIt(t *testing.T) {
	want := errors.New("sink unavailable")
	sink := &recordingSink{failAt: 1, err: want}
	pipeline, _ := New(sink, Config{})
	provider := fakeStreamProvider{name: "synthetic-stream", quotes: []marketdata.Quote{validQuote("INFY", 1, fixedTime())}, ignoreEmit: true}
	_, err := pipeline.CaptureQuoteStream(context.Background(), provider, []string{"INFY"})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want sink error", err)
	}
}

func TestCaptureQuoteStreamRejectsDuplicateInstruments(t *testing.T) {
	pipeline, _ := New(&recordingSink{}, Config{})
	provider := fakeStreamProvider{name: "synthetic", quotes: []marketdata.Quote{}}
	_, err := pipeline.CaptureQuoteStream(context.Background(), provider, []string{"INFY", " infy "})
	if err == nil || !strings.Contains(err.Error(), "duplicate instrument") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestCaptureQuoteStreamRejectsUnrequestedInstrument(t *testing.T) {
	sink := &recordingSink{}
	pipeline, _ := New(sink, Config{})
	provider := fakeStreamProvider{name: "synthetic-stream", quotes: []marketdata.Quote{validQuote("TCS", 4000, fixedTime())}}
	_, err := pipeline.CaptureQuoteStream(context.Background(), provider, []string{"INFY"})
	if err == nil || !strings.Contains(err.Error(), "unrequested instrument") {
		t.Fatalf("expected unrequested instrument contract error, got %v", err)
	}
	if len(sink.snapshot()) != 0 {
		t.Fatal("unrequested quote was published")
	}
}

func TestCaptureHistoricalCandlesSortsAndUsesSameEnvelope(t *testing.T) {
	base := fixedTime()
	sink := &recordingSink{}
	pipeline, err := New(sink, Config{Clock: func() time.Time { return base.Add(5 * time.Minute) }})
	if err != nil {
		t.Fatal(err)
	}
	request := marketdata.HistoricalRequest{Instrument: "infy", Interval: "1M", From: base, To: base.Add(3 * time.Minute)}
	source := fakeHistorySource{name: "fixture-history", candles: []marketdata.Candle{
		validCandle("INFY", base.Add(2*time.Minute), 103), validCandle("INFY", base, 101), validCandle("INFY", base.Add(time.Minute), 102),
	}}
	result, err := pipeline.CaptureHistoricalCandles(context.Background(), source, request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Mode != "HISTORICAL" || result.EventsRead != 3 || result.EventsPublished != 3 {
		t.Fatalf("unexpected historical result: %+v", result)
	}
	events := sink.snapshot()
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3", len(events))
	}
	for i, event := range events {
		if event.Kind != KindHistoricalCandle || event.Instrument != "INFY" || event.Candle.Interval != "1m" {
			t.Fatalf("unexpected event at %d: %+v", i, event)
		}
		if !event.ExchangeTime.Equal(base.Add(time.Duration(i) * time.Minute)) {
			t.Fatalf("events not sorted at %d: %s", i, event.ExchangeTime)
		}
		if !event.ReceivedAt.Equal(base.Add(5 * time.Minute)) {
			t.Fatalf("received_at = %s", event.ReceivedAt)
		}
	}
}

func TestCaptureHistoricalValidatesEntireBatchBeforePublishing(t *testing.T) {
	base := fixedTime()
	sink := &recordingSink{}
	pipeline, _ := New(sink, Config{Clock: func() time.Time { return base }})
	request := marketdata.HistoricalRequest{Instrument: "INFY", Interval: "1m", From: base, To: base.Add(time.Minute)}
	bad := validCandle("TCS", base, 10)
	_, err := pipeline.CaptureHistoricalCandles(context.Background(), fakeHistorySource{name: "fixture", candles: []marketdata.Candle{validCandle("INFY", base, 10), bad}}, request)
	if err == nil || !strings.Contains(err.Error(), "requested instrument") {
		t.Fatalf("expected instrument contract error, got %v", err)
	}
	if len(sink.snapshot()) != 0 {
		t.Fatal("invalid historical batch was partially published")
	}
}

func TestCaptureHistoricalRejectsDuplicateCandleTimes(t *testing.T) {
	base := fixedTime()
	sink := &recordingSink{}
	pipeline, _ := New(sink, Config{})
	request := marketdata.HistoricalRequest{Instrument: "INFY", Interval: "1m", From: base, To: base.Add(2 * time.Minute)}
	candle := validCandle("INFY", base, 10)
	_, err := pipeline.CaptureHistoricalCandles(context.Background(), fakeHistorySource{name: "fixture", candles: []marketdata.Candle{candle, candle}}, request)
	if err == nil || !strings.Contains(err.Error(), "duplicate candle") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
	if len(sink.snapshot()) != 0 {
		t.Fatal("duplicate historical batch was partially published")
	}
}

func TestCaptureHistoricalHonoursExclusiveEnd(t *testing.T) {
	base := fixedTime()
	sink := &recordingSink{}
	pipeline, _ := New(sink, Config{})
	request := marketdata.HistoricalRequest{Instrument: "INFY", Interval: "1m", From: base, To: base.Add(time.Minute)}
	_, err := pipeline.CaptureHistoricalCandles(context.Background(), fakeHistorySource{name: "fixture", candles: []marketdata.Candle{validCandle("INFY", request.To, 10)}}, request)
	if err == nil || !strings.Contains(err.Error(), "outside requested range") {
		t.Fatalf("expected out-of-range error, got %v", err)
	}
}

func TestCaptureHistoricalPropagatesPartialSinkFailure(t *testing.T) {
	base := fixedTime()
	want := errors.New("write failed")
	sink := &recordingSink{failAt: 2, err: want}
	pipeline, _ := New(sink, Config{Clock: func() time.Time { return base }})
	request := marketdata.HistoricalRequest{Instrument: "INFY", Interval: "1m", From: base, To: base.Add(3 * time.Minute)}
	source := fakeHistorySource{name: "fixture", candles: []marketdata.Candle{validCandle("INFY", base, 10), validCandle("INFY", base.Add(time.Minute), 11), validCandle("INFY", base.Add(2*time.Minute), 12)}}
	result, err := pipeline.CaptureHistoricalCandles(context.Background(), source, request)
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want sink failure", err)
	}
	if result.EventsRead != 3 || result.EventsPublished != 1 {
		t.Fatalf("unexpected partial result: %+v", result)
	}
}

func TestCaptureHistoricalPropagatesSourceError(t *testing.T) {
	want := errors.New("source unavailable")
	base := fixedTime()
	pipeline, _ := New(&recordingSink{}, Config{})
	request := marketdata.HistoricalRequest{Instrument: "INFY", Interval: "1m", From: base, To: base.Add(time.Minute)}
	_, err := pipeline.CaptureHistoricalCandles(context.Background(), fakeHistorySource{name: "fixture", err: want}, request)
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want source error", err)
	}
}

func TestNewRejectsNilSinkAndCancelledContext(t *testing.T) {
	if _, err := New(nil, Config{}); !errors.Is(err, ErrNilSink) {
		t.Fatalf("error = %v, want ErrNilSink", err)
	}
	pipeline, _ := New(&recordingSink{}, Config{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := pipeline.CaptureQuoteStream(ctx, fakeStreamProvider{name: "fixture"}, []string{"INFY"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

type atomicRecordingSink struct {
	mu     sync.Mutex
	events []Event
	calls  int
	err    error
}

func (s *atomicRecordingSink) Publish(_ context.Context, event Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
	return nil
}

func (s *atomicRecordingSink) PublishBatch(_ context.Context, events []Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.err != nil {
		return s.err
	}
	s.events = append(s.events, events...)
	return nil
}

func TestCaptureHistoricalUsesBatchSinkAtomically(t *testing.T) {
	base := fixedTime()
	want := errors.New("transaction rolled back")
	sink := &atomicRecordingSink{err: want}
	pipeline, _ := New(sink, Config{Clock: func() time.Time { return base }})
	request := marketdata.HistoricalRequest{Instrument: "INFY", Interval: "1m", From: base, To: base.Add(2 * time.Minute)}
	source := fakeHistorySource{name: "offline-csv-fixture", candles: []marketdata.Candle{
		validCandle("INFY", base, 101), validCandle("INFY", base.Add(time.Minute), 102),
	}}
	result, err := pipeline.CaptureHistoricalCandles(context.Background(), source, request)
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want transaction error", err)
	}
	if sink.calls != 1 || len(sink.events) != 0 {
		t.Fatalf("batch failure left partial events: calls=%d events=%d", sink.calls, len(sink.events))
	}
	if result.EventsRead != 2 || result.EventsPublished != 0 {
		t.Fatalf("unexpected result after failed atomic batch: %+v", result)
	}
}
