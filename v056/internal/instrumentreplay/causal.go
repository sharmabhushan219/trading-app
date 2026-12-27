package instrumentreplay

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

// RunCausalBatches resolves candle symbols against the provider-scoped master,
// derives each candle's availability time, groups simultaneous completions,
// and delivers complete event-time batches. The default fixed-interval
// resolver supports intraday bars only; daily/weekly/monthly bars require a
// session-aware resolver.
type CausalSummary struct {
	Provider         string         `json:"provider"`
	EventCount       int            `json:"event_count"`
	BatchCount       int            `json:"batch_count"`
	CountsByType     map[string]int `json:"counts_by_type"`
	Instruments      []string       `json:"instruments"`
	Intervals        []string       `json:"intervals"`
	FirstAvailableAt *time.Time     `json:"first_available_at,omitempty"`
	LastAvailableAt  *time.Time     `json:"last_available_at,omitempty"`
}

func RunCausalBatches(
	ctx context.Context,
	master *instruments.Master,
	provider string,
	candles []marketdata.Candle,
	location *time.Location,
	resolver replay.AvailabilityResolver,
	handler replay.BatchHandler,
) (CausalSummary, error) {
	if ctx == nil {
		return CausalSummary{}, errors.New("context must not be nil")
	}
	if master == nil {
		return CausalSummary{}, ErrNilMaster
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return CausalSummary{}, ErrBadProvider
	}
	if location == nil {
		return CausalSummary{}, errors.New("exchange location must not be nil")
	}
	if resolver == nil {
		return CausalSummary{}, replay.ErrNilAvailabilityResolver
	}
	if handler == nil {
		return CausalSummary{}, replay.ErrNilBatchHandler
	}
	if len(candles) == 0 {
		return CausalSummary{}, ErrNoCandles
	}

	events := make([]Event, 0, len(candles))
	seen := make(map[string]struct{}, len(candles))
	for i, candle := range candles {
		if err := ctx.Err(); err != nil {
			return CausalSummary{}, err
		}
		if candle.Timestamp.IsZero() {
			return CausalSummary{}, fmt.Errorf("invalid candle %d (%s): timestamp must not be zero", i, candle.Instrument)
		}
		candle.Timestamp = candle.Timestamp.In(location)
		if err := marketdata.ValidateCandle(candle); err != nil {
			return CausalSummary{}, fmt.Errorf("invalid candle %d (%s): %w", i, candle.Instrument, err)
		}
		instrument, err := master.FindByProviderSymbol(provider, candle.Instrument)
		if err != nil {
			return CausalSummary{}, fmt.Errorf("resolve candle %d instrument %q for provider %q: %w", i, candle.Instrument, provider, err)
		}
		if instrument.Type == instruments.TypeOption {
			candleDate := dateInLocation(candle.Timestamp, location)
			expiryDate := dateInLocation(instrument.Expiry, location)
			if candleDate.After(expiryDate) {
				return CausalSummary{}, fmt.Errorf("option candle %d for %s is after contract expiry %s", i, instrument.TradingSymbol, expiryDate.Format("2006-01-02"))
			}
		}
		key := strings.Join([]string{
			instrument.Provider,
			instrument.Exchange,
			instrument.Segment,
			instrument.Token,
			strings.ToLower(strings.TrimSpace(candle.Interval)),
			candle.Timestamp.UTC().Format(time.RFC3339Nano),
		}, "|")
		if _, exists := seen[key]; exists {
			return CausalSummary{}, fmt.Errorf("duplicate candle for %s %s at %s", instrument.TradingSymbol, candle.Interval, candle.Timestamp.Format(time.RFC3339Nano))
		}
		seen[key] = struct{}{}
		availableAt, err := resolver.Resolve(candle, location)
		if err != nil {
			return CausalSummary{}, fmt.Errorf("resolve availability for %s %s: %w", instrument.TradingSymbol, candle.Interval, err)
		}
		instrumentCopy := instrument
		events = append(events, Event{
			Timestamp:   candle.Timestamp,
			AvailableAt: availableAt.In(location),
			Instrument:  &instrumentCopy,
			Candle:      candle,
		})
	}

	batches, err := replay.OrderIntoBatches(events)
	if err != nil {
		return CausalSummary{}, err
	}
	causalSummary, err := replay.DeliverBatches(ctx, batches, handler)
	result := CausalSummary{
		Provider:         provider,
		EventCount:       causalSummary.EventCount,
		BatchCount:       causalSummary.BatchCount,
		Instruments:      causalSummary.Instruments,
		Intervals:        causalSummary.Intervals,
		FirstAvailableAt: causalSummary.FirstAvailableAt,
		LastAvailableAt:  causalSummary.LastAvailableAt,
		CountsByType:     causalSummary.CountsByType,
	}
	return result, err
}
