// Package marketpipe normalizes historical candles and streamed quotes into
// one provider-neutral event contract before they reach downstream storage.
// It is deliberately read-only: no order or broker execution capabilities exist.
package marketpipe

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketstream"
)

type EventKind string

const (
	KindQuote            EventKind = "QUOTE"
	KindHistoricalCandle EventKind = "HISTORICAL_CANDLE"
)

var (
	ErrNilPipeline       = errors.New("market pipeline is not initialized")
	ErrNilSink           = errors.New("market event sink must not be nil")
	ErrNilStreamProvider = errors.New("quote stream provider must not be nil")
	ErrNilHistorySource  = errors.New("historical candle source must not be nil")
	ErrNoHistoricalData  = errors.New("historical source returned no candles")
)

// Event is the canonical envelope passed through the market-data pipeline.
// Exactly one payload is populated according to Kind. ExchangeTime always
// describes source market time; ReceivedAt records local ingestion time.
type Event struct {
	Provider     string             `json:"provider"`
	Kind         EventKind          `json:"kind"`
	Instrument   string             `json:"instrument"`
	ExchangeTime time.Time          `json:"exchange_time"`
	ReceivedAt   time.Time          `json:"received_at"`
	Quote        *marketdata.Quote  `json:"quote,omitempty"`
	Candle       *marketdata.Candle `json:"candle,omitempty"`
}

// NewQuoteEvent converts a provider quote into the canonical event envelope.
func NewQuoteEvent(provider string, quote marketdata.Quote) (Event, error) {
	provider = strings.TrimSpace(provider)
	quote.Instrument = normalizeInstrument(quote.Instrument)
	quote = cloneQuote(quote)
	if provider == "" {
		return Event{}, errors.New("provider name is required")
	}
	if err := quote.Validate(); err != nil {
		return Event{}, fmt.Errorf("validate quote: %w", err)
	}
	event := Event{
		Provider: provider, Kind: KindQuote, Instrument: quote.Instrument,
		ExchangeTime: quote.ExchangeTime, ReceivedAt: quote.ReceivedAt, Quote: &quote,
	}
	return event, event.Validate()
}

// NewHistoricalCandleEvent converts a normalized historical candle into the
// same event envelope. receivedAt is supplied by the pipeline's local clock.
func NewHistoricalCandleEvent(provider string, candle marketdata.Candle, receivedAt time.Time) (Event, error) {
	provider = strings.TrimSpace(provider)
	candle.Instrument = normalizeInstrument(candle.Instrument)
	candle.Interval = strings.ToLower(strings.TrimSpace(candle.Interval))
	candle = cloneCandle(candle)
	if provider == "" {
		return Event{}, errors.New("provider name is required")
	}
	if receivedAt.IsZero() {
		return Event{}, errors.New("received time is required")
	}
	if err := marketdata.ValidateCandle(candle); err != nil {
		return Event{}, fmt.Errorf("validate historical candle: %w", err)
	}
	event := Event{
		Provider: provider, Kind: KindHistoricalCandle, Instrument: candle.Instrument,
		ExchangeTime: candle.Timestamp, ReceivedAt: receivedAt, Candle: &candle,
	}
	return event, event.Validate()
}

// Validate rejects ambiguous event envelopes and checks payload/envelope
// identity so downstream sinks never have to guess which timestamps to use.
func (e Event) Validate() error {
	if strings.TrimSpace(e.Provider) == "" {
		return errors.New("event provider is required")
	}
	if strings.TrimSpace(e.Instrument) == "" {
		return errors.New("event instrument is required")
	}
	if e.ExchangeTime.IsZero() || e.ReceivedAt.IsZero() {
		return errors.New("event exchange and received timestamps are required")
	}
	switch e.Kind {
	case KindQuote:
		if e.Quote == nil || e.Candle != nil {
			return errors.New("QUOTE event must contain only a quote payload")
		}
		if err := e.Quote.Validate(); err != nil {
			return fmt.Errorf("invalid quote payload: %w", err)
		}
		if normalizeInstrument(e.Quote.Instrument) != normalizeInstrument(e.Instrument) {
			return errors.New("quote instrument does not match event instrument")
		}
		if !e.ExchangeTime.Equal(e.Quote.ExchangeTime) || !e.ReceivedAt.Equal(e.Quote.ReceivedAt) {
			return errors.New("quote timestamps do not match event envelope")
		}
	case KindHistoricalCandle:
		if e.Candle == nil || e.Quote != nil {
			return errors.New("HISTORICAL_CANDLE event must contain only a candle payload")
		}
		if err := marketdata.ValidateCandle(*e.Candle); err != nil {
			return fmt.Errorf("invalid candle payload: %w", err)
		}
		if normalizeInstrument(e.Candle.Instrument) != normalizeInstrument(e.Instrument) {
			return errors.New("candle instrument does not match event instrument")
		}
		if !e.ExchangeTime.Equal(e.Candle.Timestamp) {
			return errors.New("candle timestamp does not match event exchange time")
		}
	default:
		return fmt.Errorf("unsupported market event kind %q", e.Kind)
	}
	return nil
}

// Sink receives validated, normalized events. Implementations should honor
// ctx and must not mutate the event or its payload.
type Sink interface {
	Publish(ctx context.Context, event Event) error
}

// BatchSink publishes a validated historical batch as one unit. Implementations
// should either persist the complete batch or return an error without persisting
// any of it. Streamed quotes continue to use the single-event Sink method.
type BatchSink interface {
	PublishBatch(ctx context.Context, events []Event) error
}

type Config struct {
	// Clock is injectable for deterministic tests. It defaults to time.Now.
	Clock func() time.Time
}

type Pipeline struct {
	sink Sink
	now  func() time.Time
}

func New(sink Sink, config Config) (*Pipeline, error) {
	if sink == nil {
		return nil, ErrNilSink
	}
	clock := config.Clock
	if clock == nil {
		clock = time.Now
	}
	return &Pipeline{sink: sink, now: clock}, nil
}

// Result reports how many normalized events were accepted by the pipeline.
// FirstExchangeTime and LastExchangeTime are the minimum and maximum source
// timestamps, not local receipt timestamps.
type Result struct {
	Source            string     `json:"source"`
	Mode              string     `json:"mode"`
	EventsRead        int        `json:"events_read"`
	EventsPublished   int        `json:"events_published"`
	FirstExchangeTime *time.Time `json:"first_exchange_time,omitempty"`
	LastExchangeTime  *time.Time `json:"last_exchange_time,omitempty"`
}

// CaptureQuoteStream adapts a read-only stream into the canonical event path.
// Callback invocations are serialized before they reach the sink, even when a
// provider emits concurrently. A sink failure is returned to the provider and
// preserved if the provider does not propagate callback errors.
func (p *Pipeline) CaptureQuoteStream(ctx context.Context, provider marketstream.QuoteStreamProvider, instruments []string) (Result, error) {
	result := Result{Mode: "STREAM"}
	if p == nil || p.sink == nil {
		return result, ErrNilPipeline
	}
	if ctx == nil {
		return result, errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if provider == nil {
		return result, ErrNilStreamProvider
	}
	name := strings.TrimSpace(provider.Name())
	if name == "" {
		return result, errors.New("stream provider name is required")
	}
	result.Source = name
	symbols, err := normalizeInstruments(instruments)
	if err != nil {
		return result, err
	}
	requested := make(map[string]struct{}, len(symbols))
	for _, symbol := range symbols {
		requested[symbol] = struct{}{}
	}

	var mu sync.Mutex
	var callbackErr error
	streamErr := provider.Stream(ctx, symbols, func(quote marketdata.Quote) error {
		mu.Lock()
		defer mu.Unlock()
		if callbackErr != nil {
			return callbackErr
		}
		if err := ctx.Err(); err != nil {
			callbackErr = err
			return err
		}
		result.EventsRead++
		event, err := NewQuoteEvent(name, quote)
		if err != nil {
			callbackErr = fmt.Errorf("normalize streamed quote: %w", err)
			return callbackErr
		}
		if _, ok := requested[event.Instrument]; !ok {
			callbackErr = fmt.Errorf("stream provider contract violation: unrequested instrument %q", event.Instrument)
			return callbackErr
		}
		if err := p.sink.Publish(ctx, event); err != nil {
			callbackErr = fmt.Errorf("publish streamed quote: %w", err)
			return callbackErr
		}
		result.EventsPublished++
		result.recordExchangeTime(event.ExchangeTime)
		return nil
	})
	if streamErr != nil {
		return result, fmt.Errorf("stream quotes from %s: %w", name, streamErr)
	}
	if callbackErr != nil {
		return result, callbackErr
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

// CaptureHistoricalCandles adapts historical candles into the same event
// contract, validates the full response before publishing, and publishes in
// exchange-time order. The request range is From-inclusive and To-exclusive.
func (p *Pipeline) CaptureHistoricalCandles(ctx context.Context, source marketdata.HistoricalCandleSource, request marketdata.HistoricalRequest) (Result, error) {
	result := Result{Mode: "HISTORICAL"}
	if p == nil || p.sink == nil {
		return result, ErrNilPipeline
	}
	if ctx == nil {
		return result, errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if source == nil {
		return result, ErrNilHistorySource
	}
	if err := request.Validate(); err != nil {
		return result, fmt.Errorf("invalid historical request: %w", err)
	}
	result.Source = historySourceName(source)

	candles, err := source.GetHistoricalCandles(ctx, request)
	if err != nil {
		return result, fmt.Errorf("read historical candles from %s: %w", result.Source, err)
	}
	result.EventsRead = len(candles)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if len(candles) == 0 {
		return result, ErrNoHistoricalData
	}

	ordered := make([]marketdata.Candle, len(candles))
	copy(ordered, candles)
	instrument := normalizeInstrument(request.Instrument)
	interval := strings.ToLower(strings.TrimSpace(request.Interval))
	seen := make(map[string]struct{}, len(ordered))
	for i := range ordered {
		candle := &ordered[i]
		candle.Instrument = normalizeInstrument(candle.Instrument)
		candle.Interval = strings.ToLower(strings.TrimSpace(candle.Interval))
		if candle.Instrument != instrument {
			return result, fmt.Errorf("historical source contract violation at candle %d: requested instrument %q, received %q", i, request.Instrument, candle.Instrument)
		}
		if candle.Interval != interval {
			return result, fmt.Errorf("historical source contract violation at candle %d: requested interval %q, received %q", i, request.Interval, candle.Interval)
		}
		if candle.Timestamp.Before(request.From) || !candle.Timestamp.Before(request.To) {
			return result, fmt.Errorf("historical source contract violation at candle %d: timestamp is outside requested range [%s, %s)", i, request.From.Format(time.RFC3339Nano), request.To.Format(time.RFC3339Nano))
		}
		if err := marketdata.ValidateCandle(*candle); err != nil {
			return result, fmt.Errorf("invalid historical candle %d: %w", i, err)
		}
		key := candle.Timestamp.UTC().Format(time.RFC3339Nano)
		if _, exists := seen[key]; exists {
			return result, fmt.Errorf("historical source contract violation: duplicate candle timestamp %s", candle.Timestamp.Format(time.RFC3339Nano))
		}
		seen[key] = struct{}{}
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Timestamp.Before(ordered[j].Timestamp) })

	events := make([]Event, 0, len(ordered))
	for i, candle := range ordered {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		receivedAt := p.now().UTC()
		event, err := NewHistoricalCandleEvent(result.Source, candle, receivedAt)
		if err != nil {
			return result, fmt.Errorf("normalize historical candle %d: %w", i, err)
		}
		events = append(events, event)
	}

	if batchSink, ok := p.sink.(BatchSink); ok {
		if err := batchSink.PublishBatch(ctx, events); err != nil {
			return result, fmt.Errorf("publish historical candle batch: %w", err)
		}
		result.EventsPublished = len(events)
		for _, event := range events {
			result.recordExchangeTime(event.ExchangeTime)
		}
		return result, nil
	}

	for i, event := range events {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := p.sink.Publish(ctx, event); err != nil {
			return result, fmt.Errorf("publish historical candle %d: %w", i, err)
		}
		result.EventsPublished++
		result.recordExchangeTime(event.ExchangeTime)
	}
	return result, nil
}

func (r *Result) recordExchangeTime(value time.Time) {
	value = value.UTC()
	if r.FirstExchangeTime == nil || value.Before(*r.FirstExchangeTime) {
		first := value
		r.FirstExchangeTime = &first
	}
	if r.LastExchangeTime == nil || value.After(*r.LastExchangeTime) {
		last := value
		r.LastExchangeTime = &last
	}
}

func normalizeInstruments(instruments []string) ([]string, error) {
	if len(instruments) == 0 {
		return nil, errors.New("at least one instrument is required")
	}
	out := make([]string, 0, len(instruments))
	seen := make(map[string]struct{}, len(instruments))
	for _, raw := range instruments {
		symbol := normalizeInstrument(raw)
		if symbol == "" {
			return nil, errors.New("instrument symbols must not be empty")
		}
		if _, exists := seen[symbol]; exists {
			return nil, fmt.Errorf("duplicate instrument %q", symbol)
		}
		seen[symbol] = struct{}{}
		out = append(out, symbol)
	}
	return out, nil
}

func historySourceName(source marketdata.HistoricalCandleSource) string {
	if named, ok := source.(interface{ Name() string }); ok {
		if name := strings.TrimSpace(named.Name()); name != "" {
			return name
		}
	}
	return "historical-unknown"
}

func normalizeInstrument(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }

func cloneQuote(quote marketdata.Quote) marketdata.Quote {
	if quote.Bid != nil {
		value := *quote.Bid
		quote.Bid = &value
	}
	if quote.Ask != nil {
		value := *quote.Ask
		quote.Ask = &value
	}
	return quote
}

func cloneCandle(candle marketdata.Candle) marketdata.Candle {
	if candle.Bid != nil {
		value := *candle.Bid
		candle.Bid = &value
	}
	if candle.Ask != nil {
		value := *candle.Ask
		candle.Ask = &value
	}
	return candle
}
