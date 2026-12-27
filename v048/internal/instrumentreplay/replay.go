// Package instrumentreplay resolves historical candle symbols against a
// normalized instrument master before replaying them. It is offline-only and
// contains no broker connectivity or order functionality.
package instrumentreplay

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

var (
	ErrNilMaster   = errors.New("instrument master must not be nil")
	ErrNilHandler  = errors.New("instrument replay handler must not be nil")
	ErrNoCandles   = errors.New("instrument replay requires at least one candle")
	ErrBadProvider = errors.New("provider must not be empty")
)

// Event and Handler are aliases to the canonical replay event contract.
// Instrument-aware replay always resolves and populates Event.Instrument.
type Event = replay.Event
type Handler = replay.Handler

// Summary describes only events successfully delivered to the handler.
type Summary struct {
	Provider       string         `json:"provider"`
	EventCount     int            `json:"event_count"`
	CountsByType   map[string]int `json:"counts_by_type"`
	Instruments    []string       `json:"instruments"`
	Intervals      []string       `json:"intervals"`
	FirstTimestamp *time.Time     `json:"first_timestamp,omitempty"`
	LastTimestamp  *time.Time     `json:"last_timestamp,omitempty"`
}

// Run resolves every candle against master for provider, validates option
// expiry dates, sorts events by candle-start timestamp, and invokes handler.
// It does not model candle availability times. For multi-timeframe or
// multi-instrument strategy simulation, use RunCausalBatches instead.
//
// Deprecated: use RunCausalBatches for strategy evaluation.
func Run(
	ctx context.Context,
	master *instruments.Master,
	provider string,
	candles []marketdata.Candle,
	exchangeLocation *time.Location,
	handler Handler,
) (Summary, error) {
	if ctx == nil {
		return Summary{}, errors.New("context must not be nil")
	}
	if master == nil {
		return Summary{}, ErrNilMaster
	}
	if strings.TrimSpace(provider) == "" {
		return Summary{}, ErrBadProvider
	}
	if exchangeLocation == nil {
		return Summary{}, errors.New("exchange location must not be nil")
	}
	if handler == nil {
		return Summary{}, ErrNilHandler
	}
	if len(candles) == 0 {
		return Summary{}, ErrNoCandles
	}

	resolved := make([]Event, 0, len(candles))
	seen := make(map[string]struct{}, len(candles))
	for i, candle := range candles {
		if candle.Timestamp.IsZero() {
			return Summary{}, fmt.Errorf("invalid candle %d (%s): timestamp must not be zero", i, candle.Instrument)
		}
		// The event contract represents all timestamps in the exchange location.
		candle.Timestamp = candle.Timestamp.In(exchangeLocation)
		if err := marketdata.ValidateCandle(candle); err != nil {
			return Summary{}, fmt.Errorf("invalid candle %d (%s): %w", i, candle.Instrument, err)
		}
		instrument, err := master.FindByProviderSymbol(provider, candle.Instrument)
		if err != nil {
			return Summary{}, fmt.Errorf("resolve candle %d instrument %q for provider %q: %w", i, candle.Instrument, provider, err)
		}
		if instrument.Type == instruments.TypeOption {
			candleDate := dateInLocation(candle.Timestamp, exchangeLocation)
			expiryDate := dateInLocation(instrument.Expiry, exchangeLocation)
			if candleDate.After(expiryDate) {
				return Summary{}, fmt.Errorf("option candle %d for %s is after contract expiry %s", i, instrument.TradingSymbol, expiryDate.Format("2006-01-02"))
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
			return Summary{}, fmt.Errorf("duplicate candle for %s %s at %s", instrument.TradingSymbol, candle.Interval, candle.Timestamp.Format(time.RFC3339Nano))
		}
		seen[key] = struct{}{}
		instrumentCopy := instrument
		resolved = append(resolved, Event{Timestamp: candle.Timestamp, Instrument: &instrumentCopy, Candle: candle})
	}

	sort.SliceStable(resolved, func(i, j int) bool {
		a, b := resolved[i], resolved[j]
		if !a.Timestamp.Equal(b.Timestamp) {
			return a.Timestamp.Before(b.Timestamp)
		}
		if a.Instrument.TradingSymbol != b.Instrument.TradingSymbol {
			return a.Instrument.TradingSymbol < b.Instrument.TradingSymbol
		}
		return strings.ToLower(a.Candle.Interval) < strings.ToLower(b.Candle.Interval)
	})

	summary := Summary{Provider: strings.ToLower(strings.TrimSpace(provider)), CountsByType: make(map[string]int)}
	instrumentSet := make(map[string]struct{})
	intervalSet := make(map[string]struct{})
	for i := range resolved {
		if err := ctx.Err(); err != nil {
			return finalize(summary, instrumentSet, intervalSet), err
		}
		event := resolved[i]
		event.Sequence = i + 1
		if err := handler(ctx, event); err != nil {
			return finalize(summary, instrumentSet, intervalSet), fmt.Errorf("handler failed at event %d (%s): %w", event.Sequence, event.Instrument.TradingSymbol, err)
		}
		summary.EventCount++
		summary.CountsByType[string(event.Instrument.Type)]++
		instrumentSet[event.Instrument.TradingSymbol] = struct{}{}
		intervalSet[strings.ToLower(event.Candle.Interval)] = struct{}{}
		if summary.FirstTimestamp == nil {
			ts := event.Timestamp
			summary.FirstTimestamp = &ts
		}
		ts := event.Timestamp
		summary.LastTimestamp = &ts
	}
	return finalize(summary, instrumentSet, intervalSet), nil
}

func finalize(summary Summary, instrumentSet, intervalSet map[string]struct{}) Summary {
	for value := range instrumentSet {
		summary.Instruments = append(summary.Instruments, value)
	}
	for value := range intervalSet {
		summary.Intervals = append(summary.Intervals, value)
	}
	sort.Strings(summary.Instruments)
	sort.Strings(summary.Intervals)
	return summary
}

func dateInLocation(value time.Time, location *time.Location) time.Time {
	local := value.In(location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
}
