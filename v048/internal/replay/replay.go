// Package replay provides deterministic, offline replay of validated market candles.
// It deliberately contains no broker connectivity, wall-clock delays, or order logic.
package replay

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

// Config selects which candles are passed to the replay handler.
// From is inclusive and To is exclusive. A zero time means no bound.
// Instrument matching is exact; interval matching is case-insensitive.
type Config struct {
	From        time.Time
	To          time.Time
	Instruments []string
	Intervals   []string
	Location    *time.Location // defaults to Asia/Kolkata; controls timestamp representation only
}

// Event is the canonical market event shared by raw replay, instrument-aware
// replay, and strategy evaluation. Sequence starts at 1 and is deterministic.
// Instrument is nil when the replay source has not resolved a normalized
// instrument master; instrument-aware replay always populates it. Candle
// timestamps are canonical candle-start timestamps.
type Event struct {
	Sequence    int                     `json:"sequence"`
	Timestamp   time.Time               `json:"timestamp"`              // canonical candle-start timestamp
	AvailableAt time.Time               `json:"available_at,omitempty"` // populated by causal replay
	Instrument  *instruments.Instrument `json:"instrument,omitempty"`
	Candle      marketdata.Candle       `json:"candle"`
}

// Summary describes the events actually delivered to the handler.
type Summary struct {
	EventCount     int        `json:"event_count"`
	Instruments    []string   `json:"instruments"`
	Intervals      []string   `json:"intervals"`
	FirstTimestamp *time.Time `json:"first_timestamp,omitempty"`
	LastTimestamp  *time.Time `json:"last_timestamp,omitempty"`
}

// Handler receives replay events in chronological order. Equal-timestamp
// events use a deterministic instrument/interval tie-break, not exchange
// arrival order. Consumers combining streams must treat equal timestamps as
// the same event-time group rather than infer a real-world arrival sequence.
// Instrument metadata is read-only by convention and must not be mutated.
type Handler func(context.Context, Event) error

// Run replays candles in candle-start timestamp order. It is retained for
// simple diagnostics and single-stream consumers. It does not model when a
// completed bar becomes available; multi-timeframe or multi-instrument strategy
// simulations must use RunCausalBatches instead.
//
// Deprecated: use RunCausalBatches for strategy evaluation.
func Run(ctx context.Context, candles []marketdata.Candle, cfg Config, handler Handler) (Summary, error) {
	if ctx == nil {
		return Summary{}, errors.New("replay context must not be nil")
	}
	if handler == nil {
		return Summary{}, errors.New("replay handler must not be nil")
	}
	if !cfg.From.IsZero() && !cfg.To.IsZero() && !cfg.From.Before(cfg.To) {
		return Summary{}, errors.New("replay from time must be earlier than to time; range is [from, to)")
	}
	location := cfg.Location
	if location == nil {
		var err error
		location, err = time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return Summary{}, fmt.Errorf("load default exchange timezone: %w", err)
		}
	}

	instrumentSet := makeStringSet(cfg.Instruments, false)
	intervalSet := makeStringSet(cfg.Intervals, true)
	selected := make([]marketdata.Candle, 0, len(candles))
	seenCandles := make(map[string]struct{}, len(candles))
	for i, candle := range candles {
		if candle.Timestamp.IsZero() {
			return Summary{}, fmt.Errorf("replay candle %d has a zero timestamp", i)
		}
		candle.Timestamp = candle.Timestamp.In(location)
		if err := marketdata.ValidateCandle(candle); err != nil {
			return Summary{}, fmt.Errorf("replay candle %d (%s): %w", i, candle.Instrument, err)
		}
		duplicateKey := candle.Instrument + "|" + strings.ToLower(strings.TrimSpace(candle.Interval)) + "|" + candle.Timestamp.UTC().Format(time.RFC3339Nano)
		if _, exists := seenCandles[duplicateKey]; exists {
			return Summary{}, fmt.Errorf("duplicate replay candle for %s %s at %s", candle.Instrument, candle.Interval, candle.Timestamp.Format(time.RFC3339Nano))
		}
		seenCandles[duplicateKey] = struct{}{}
		if len(instrumentSet) > 0 {
			if _, ok := instrumentSet[candle.Instrument]; !ok {
				continue
			}
		}
		if len(intervalSet) > 0 {
			if _, ok := intervalSet[strings.ToLower(candle.Interval)]; !ok {
				continue
			}
		}
		if !cfg.From.IsZero() && candle.Timestamp.Before(cfg.From) {
			continue
		}
		if !cfg.To.IsZero() && !candle.Timestamp.Before(cfg.To) {
			continue
		}
		selected = append(selected, candle)
	}

	sort.SliceStable(selected, func(i, j int) bool {
		a, b := selected[i], selected[j]
		if !a.Timestamp.Equal(b.Timestamp) {
			return a.Timestamp.Before(b.Timestamp)
		}
		if a.Instrument != b.Instrument {
			return a.Instrument < b.Instrument
		}
		return strings.ToLower(a.Interval) < strings.ToLower(b.Interval)
	})

	summary := Summary{}
	instrumentSeen := make(map[string]struct{})
	intervalSeen := make(map[string]struct{})
	for i, candle := range selected {
		if err := ctx.Err(); err != nil {
			return finalizeSummary(summary, instrumentSeen, intervalSeen), err
		}

		event := Event{
			Sequence:  i + 1,
			Timestamp: candle.Timestamp,
			Candle:    candle,
		}
		if err := handler(ctx, event); err != nil {
			return finalizeSummary(summary, instrumentSeen, intervalSeen), fmt.Errorf("replay handler failed at event %d (%s %s): %w", event.Sequence, candle.Instrument, candle.Interval, err)
		}

		summary.EventCount++
		instrumentSeen[candle.Instrument] = struct{}{}
		intervalSeen[strings.ToLower(candle.Interval)] = struct{}{}
		if summary.FirstTimestamp == nil {
			ts := candle.Timestamp
			summary.FirstTimestamp = &ts
		}
		ts := candle.Timestamp
		summary.LastTimestamp = &ts
	}

	return finalizeSummary(summary, instrumentSeen, intervalSeen), nil
}

func makeStringSet(values []string, lowercase bool) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if lowercase {
			value = strings.ToLower(value)
		}
		if value != "" {
			set[value] = struct{}{}
		}
	}
	return set
}

func finalizeSummary(summary Summary, instruments, intervals map[string]struct{}) Summary {
	for instrument := range instruments {
		summary.Instruments = append(summary.Instruments, instrument)
	}
	for interval := range intervals {
		summary.Intervals = append(summary.Intervals, interval)
	}
	sort.Strings(summary.Instruments)
	sort.Strings(summary.Intervals)
	return summary
}
