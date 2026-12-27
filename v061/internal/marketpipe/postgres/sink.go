// Package postgres adapts the canonical marketpipe event contract to the
// existing PostgreSQL repository. Quote snapshots and historical candles keep
// their distinct durable tables and provenance semantics.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketpipe"
)

// Repository is the minimal persistence surface required by this adapter.
type Repository interface {
	SaveQuoteEvent(ctx context.Context, provider string, quote marketdata.Quote) error
	SaveCandle(ctx context.Context, provider string, candle marketdata.Candle, final bool) error
	SaveCandles(ctx context.Context, provider string, candles []marketdata.Candle, final bool) error
}

type Sink struct{ repository Repository }

func New(repository Repository) (*Sink, error) {
	if repository == nil {
		return nil, errors.New("PostgreSQL market repository must not be nil")
	}
	return &Sink{repository: repository}, nil
}

func (s *Sink) Publish(ctx context.Context, event marketpipe.Event) error {
	if s == nil || s.repository == nil {
		return errors.New("PostgreSQL market sink is not initialized")
	}
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := event.Validate(); err != nil {
		return fmt.Errorf("validate market event: %w", err)
	}
	switch event.Kind {
	case marketpipe.KindQuote:
		return s.repository.SaveQuoteEvent(ctx, event.Provider, *event.Quote)
	case marketpipe.KindHistoricalCandle:
		return s.repository.SaveCandle(ctx, event.Provider, *event.Candle, true)
	default:
		return fmt.Errorf("unsupported market event kind %q", event.Kind)
	}
}

// PublishBatch persists historical candles as one atomic batch. Quote events are
// intentionally excluded: streaming snapshots remain individually append-only.
func (s *Sink) PublishBatch(ctx context.Context, events []marketpipe.Event) error {
	if s == nil || s.repository == nil {
		return errors.New("PostgreSQL market sink is not initialized")
	}
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(events) == 0 {
		return errors.New("historical event batch must not be empty")
	}

	provider := events[0].Provider
	candles := make([]marketdata.Candle, 0, len(events))
	for index, event := range events {
		if err := event.Validate(); err != nil {
			return fmt.Errorf("validate event %d: %w", index, err)
		}
		if event.Kind != marketpipe.KindHistoricalCandle || event.Candle == nil {
			return fmt.Errorf("event %d is not a historical candle", index)
		}
		if event.Provider != provider {
			return fmt.Errorf("event %d provider %q does not match batch provider %q", index, event.Provider, provider)
		}
		candles = append(candles, *event.Candle)
	}
	if err := s.repository.SaveCandles(ctx, provider, candles, true); err != nil {
		return fmt.Errorf("persist historical candle batch: %w", err)
	}
	return nil
}
