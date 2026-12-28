package marketdata

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
)

// Quote is a normalized read-only market snapshot. Bid and Ask are pointers
// because some provider endpoints or subscription modes may omit market depth.
type Quote struct {
	Instrument     string    `json:"instrument"`
	SourceSequence uint64    `json:"source_sequence,omitempty"`
	LastPrice      float64   `json:"last_price"`
	Bid            *float64  `json:"bid,omitempty"`
	Ask            *float64  `json:"ask,omitempty"`
	ExchangeTime   time.Time `json:"exchange_time"`
	ReceivedAt     time.Time `json:"received_at"`
}

// Validate checks the fields needed for safe downstream interpretation.
// It does not claim that a quote is fresh; callers must apply a freshness limit.
func isFinitePositive(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func (q Quote) Validate() error {
	if strings.TrimSpace(q.Instrument) == "" {
		return errors.New("quote instrument must not be empty")
	}
	if !isFinitePositive(q.LastPrice) {
		return errors.New("quote last price must be finite and positive")
	}
	if q.Bid != nil && !isFinitePositive(*q.Bid) {
		return errors.New("quote bid must be finite and positive")
	}
	if q.Ask != nil && !isFinitePositive(*q.Ask) {
		return errors.New("quote ask must be finite and positive")
	}
	if q.Bid != nil && q.Ask != nil && *q.Bid > *q.Ask {
		return errors.New("quote bid exceeds ask")
	}
	if q.ExchangeTime.IsZero() {
		return errors.New("quote exchange time must be supplied")
	}
	if q.ReceivedAt.IsZero() {
		return errors.New("quote received time must be supplied")
	}
	return nil
}

// IsFresh reports whether both the exchange timestamp and local receipt time
// are within maxAge of now. Future-dated timestamps are rejected. Checking both
// clocks prevents a recently received but stale exchange snapshot, or a quote
// carrying a future local receipt time, from being treated as fresh.
func (q Quote) IsFresh(now time.Time, maxAge time.Duration) bool {
	if maxAge <= 0 || q.ExchangeTime.IsZero() || q.ReceivedAt.IsZero() || now.IsZero() {
		return false
	}
	exchangeAge := now.Sub(q.ExchangeTime)
	receivedAge := now.Sub(q.ReceivedAt)
	return exchangeAge >= 0 && exchangeAge <= maxAge && receivedAge >= 0 && receivedAge <= maxAge
}

// HistoricalRequest describes a half-open candle query: From inclusive, To exclusive.
type HistoricalRequest struct {
	Instrument string
	Interval   string
	From       time.Time
	To         time.Time
}

func (r HistoricalRequest) Validate() error {
	if strings.TrimSpace(r.Instrument) == "" {
		return errors.New("historical request instrument must not be empty")
	}
	if strings.TrimSpace(r.Interval) == "" {
		return errors.New("historical request interval must not be empty")
	}
	if r.From.IsZero() || r.To.IsZero() || !r.From.Before(r.To) {
		return errors.New("historical request requires From before To")
	}
	return nil
}

// QuoteSource retrieves normalized read-only price snapshots.
type QuoteSource interface {
	GetQuote(ctx context.Context, instrument string) (Quote, error)
}

// HistoricalCandleSource retrieves normalized historical candles.
type HistoricalCandleSource interface {
	GetHistoricalCandles(ctx context.Context, request HistoricalRequest) ([]Candle, error)
}

// MarketDataSource groups read-only quote and historical-data capabilities.
// Broker adapters should implement these interfaces without exposing order APIs.
type MarketDataSource interface {
	Name() string
	QuoteSource
	HistoricalCandleSource
}
