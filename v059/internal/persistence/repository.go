package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"trading-gate-offline-data-proof/internal/marketdata"
)

type Repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) (*Repository, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	return &Repository{db: db}, nil
}

// SaveQuoteEvent persists one validated normalized quote. The unique event key
// is intentionally not guessed here; the database records every received event.
func (r *Repository) SaveQuoteEvent(ctx context.Context, provider string, quote marketdata.Quote) error {
	if r == nil || r.db == nil {
		return errors.New("repository is not initialized")
	}
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return errors.New("provider name is required")
	}
	quote.Instrument = strings.ToUpper(strings.TrimSpace(quote.Instrument))
	if err := quote.Validate(); err != nil {
		return fmt.Errorf("validate quote: %w", err)
	}
	payload, err := json.Marshal(quote)
	if err != nil {
		return fmt.Errorf("encode quote payload: %w", err)
	}
	event := MarketEvent{
		Provider: provider, Instrument: quote.Instrument, EventType: "QUOTE",
		ExchangeTime: quote.ExchangeTime, ReceivedAt: quote.ReceivedAt,
		LastPrice: quote.LastPrice, Bid: quote.Bid, Ask: quote.Ask,
		Payload: string(payload),
	}
	return r.db.WithContext(ctx).Create(&event).Error
}

// SaveCandle inserts one canonical candle without replacing existing history.
// Duplicate identities are returned as errors so corrections remain explicit.
func (r *Repository) SaveCandle(ctx context.Context, provider string, candle marketdata.Candle, final bool) error {
	if r == nil || r.db == nil {
		return errors.New("repository is not initialized")
	}
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return errors.New("provider name is required")
	}
	candle.Instrument = strings.ToUpper(strings.TrimSpace(candle.Instrument))
	candle.Interval = strings.ToLower(strings.TrimSpace(candle.Interval))
	if err := marketdata.ValidateCandle(candle); err != nil {
		return fmt.Errorf("validate candle: %w", err)
	}
	record := Candle{
		Provider: provider, Instrument: candle.Instrument, Interval: candle.Interval,
		CandleStart: candle.Timestamp, Open: candle.Open, High: candle.High,
		Low: candle.Low, Close: candle.Close, Volume: candle.Volume, IsFinal: final,
		SourceKind: "HISTORICAL_CANDLE", VolumeStatus: "PROVIDED",
	}
	return r.db.WithContext(ctx).Create(&record).Error
}

// RecentCandles reads the newest candles first for one instrument and interval. The source/provider is explicit so cross-provider data is not mixed.
func (r *Repository) RecentCandles(ctx context.Context, provider, instrument, interval string, limit int) ([]Candle, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository is not initialized")
	}
	if provider == "" || instrument == "" || interval == "" {
		return nil, errors.New("provider, instrument, and interval are required")
	}
	if limit <= 0 || limit > 10000 {
		limit = 500
	}
	var candles []Candle
	err := r.db.WithContext(ctx).Where("provider = ? AND instrument = ? AND interval = ?", provider, instrument, interval).
		Order("candle_start DESC, id DESC").Limit(limit).Find(&candles).Error
	return candles, err
}

func (r *Repository) RecentQuoteEvents(ctx context.Context, limit int) ([]MarketEvent, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository is not initialized")
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var events []MarketEvent
	err := r.db.WithContext(ctx).Where("event_type = ?", "QUOTE").Order("exchange_time DESC, id DESC").Limit(limit).Find(&events).Error
	return events, err
}
