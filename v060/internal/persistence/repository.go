package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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
	return r.SaveCandles(ctx, provider, []marketdata.Candle{candle}, final)
}

// SaveCandles persists a complete canonical historical batch in one database
// transaction. A duplicate identity or invalid row rolls back the entire batch.
func (r *Repository) SaveCandles(ctx context.Context, provider string, candles []marketdata.Candle, final bool) error {
	if r == nil || r.db == nil {
		return errors.New("repository is not initialized")
	}
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	records, err := buildCandleRecords(provider, candles, final)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return errors.New("at least one candle is required")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Chunk large CSV imports without weakening the all-or-nothing transaction.
		return tx.CreateInBatches(&records, 500).Error
	})
}

func buildCandleRecords(provider string, candles []marketdata.Candle, final bool) ([]Candle, error) {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return nil, errors.New("provider name is required")
	}
	if len(provider) > 32 {
		return nil, errors.New("provider name must be at most 32 characters")
	}
	if len(candles) == 0 {
		return nil, errors.New("at least one candle is required")
	}

	records := make([]Candle, 0, len(candles))
	seen := make(map[string]struct{}, len(candles))
	for index, candle := range candles {
		candle.Instrument = strings.ToUpper(strings.TrimSpace(candle.Instrument))
		candle.Interval = strings.ToLower(strings.TrimSpace(candle.Interval))
		if err := marketdata.ValidateCandle(candle); err != nil {
			return nil, fmt.Errorf("validate candle %d: %w", index, err)
		}
		key := candle.Instrument + "|" + candle.Interval + "|" + candle.Timestamp.UTC().Format(time.RFC3339Nano)
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate candle identity in batch at index %d", index)
		}
		seen[key] = struct{}{}
		records = append(records, Candle{
			Provider: provider, Instrument: candle.Instrument, Interval: candle.Interval,
			CandleStart: candle.Timestamp, Open: candle.Open, High: candle.High,
			Low: candle.Low, Close: candle.Close, Volume: candle.Volume, IsFinal: final,
			SourceKind: "HISTORICAL_CANDLE", VolumeStatus: "PROVIDED",
		})
	}
	return records, nil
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
