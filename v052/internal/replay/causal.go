package replay

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

var (
	ErrNilAvailabilityResolver = errors.New("availability resolver must not be nil")
	ErrNilBatchHandler         = errors.New("causal replay batch handler must not be nil")
)

// AvailabilityResolver determines when a completed candle becomes available
// to a strategy. Candle.Timestamp always represents the candle start.
type AvailabilityResolver interface {
	Resolve(candle marketdata.Candle, location *time.Location) (time.Time, error)
}

// FixedIntradayAvailabilityResolver derives availability as candle start plus
// its fixed intraday interval. It intentionally rejects daily/calendar bars:
// those require an exchange-session calendar, not a 24-hour duration guess.
type FixedIntradayAvailabilityResolver struct{}

func (FixedIntradayAvailabilityResolver) Resolve(candle marketdata.Candle, location *time.Location) (time.Time, error) {
	if location == nil {
		return time.Time{}, errors.New("availability location must not be nil")
	}
	interval := strings.ToLower(strings.TrimSpace(candle.Interval))
	switch interval {
	case "1m", "minute", "3m", "3minute", "5m", "5minute", "15m", "15minute", "30m", "30minute", "1h", "60minute":
		// Supported fixed intraday intervals.
	default:
		return time.Time{}, fmt.Errorf("interval %q requires a session-aware availability resolver", candle.Interval)
	}
	duration, ok := marketdata.IntervalDuration(interval)
	if !ok {
		return time.Time{}, fmt.Errorf("unsupported intraday interval %q", candle.Interval)
	}
	start := candle.Timestamp.In(location)
	return start.Add(duration), nil
}

// CausalConfig filters events by the time at which candles become available.
// AvailableFrom is inclusive and AvailableTo is exclusive. Instrument and
// interval filters are applied before batching.
type CausalConfig struct {
	AvailableFrom time.Time
	AvailableTo   time.Time
	Instruments   []string
	Intervals     []string
	Location      *time.Location
}

// EventBatch contains every candle that becomes available at the same instant.
// Strategies receive the whole batch so they cannot accidentally depend on
// arbitrary alphabetical ordering between simultaneous market events.
type EventBatch struct {
	Sequence    int       `json:"sequence"`
	AvailableAt time.Time `json:"available_at"`
	Events      []Event   `json:"events"`
}

// CausalSummary describes events and same-time batches delivered to a handler.
type CausalSummary struct {
	EventCount       int            `json:"event_count"`
	BatchCount       int            `json:"batch_count"`
	Instruments      []string       `json:"instruments"`
	Intervals        []string       `json:"intervals"`
	CountsByType     map[string]int `json:"counts_by_type,omitempty"`
	FirstAvailableAt *time.Time     `json:"first_available_at,omitempty"`
	LastAvailableAt  *time.Time     `json:"last_available_at,omitempty"`
}

// BatchHandler receives one complete event-time batch. All events in a batch
// share AvailableAt. The handler must not assume an order among those events.
type BatchHandler func(context.Context, EventBatch) error

// RunCausalBatches prepares and replays raw candles according to their
// availability times. It is suitable for raw replay where instrument metadata
// is not resolved. Use instrumentreplay.RunCausalBatches for resolved events.
func RunCausalBatches(ctx context.Context, candles []marketdata.Candle, cfg CausalConfig, resolver AvailabilityResolver, handler BatchHandler) (CausalSummary, error) {
	if ctx == nil {
		return CausalSummary{}, errors.New("causal replay context must not be nil")
	}
	if handler == nil {
		return CausalSummary{}, ErrNilBatchHandler
	}
	if resolver == nil {
		return CausalSummary{}, ErrNilAvailabilityResolver
	}
	location, err := resolveLocation(cfg.Location)
	if err != nil {
		return CausalSummary{}, err
	}
	if !cfg.AvailableFrom.IsZero() && !cfg.AvailableTo.IsZero() && !cfg.AvailableFrom.Before(cfg.AvailableTo) {
		return CausalSummary{}, errors.New("available-from must be earlier than available-to; range is [from, to)")
	}

	instrumentFilter := makeStringSet(cfg.Instruments, false)
	intervalFilter := makeStringSet(cfg.Intervals, true)
	events := make([]Event, 0, len(candles))
	seen := make(map[string]struct{}, len(candles))
	for i, candle := range candles {
		if err := ctx.Err(); err != nil {
			return CausalSummary{}, err
		}
		if candle.Timestamp.IsZero() {
			return CausalSummary{}, fmt.Errorf("causal replay candle %d has a zero timestamp", i)
		}
		candle.Timestamp = candle.Timestamp.In(location)
		if err := marketdata.ValidateCandle(candle); err != nil {
			return CausalSummary{}, fmt.Errorf("causal replay candle %d (%s): %w", i, candle.Instrument, err)
		}
		key := candle.Instrument + "|" + strings.ToLower(strings.TrimSpace(candle.Interval)) + "|" + candle.Timestamp.UTC().Format(time.RFC3339Nano)
		if _, exists := seen[key]; exists {
			return CausalSummary{}, fmt.Errorf("duplicate causal replay candle for %s %s at %s", candle.Instrument, candle.Interval, candle.Timestamp.Format(time.RFC3339Nano))
		}
		seen[key] = struct{}{}
		if len(instrumentFilter) > 0 {
			if _, ok := instrumentFilter[candle.Instrument]; !ok {
				continue
			}
		}
		if len(intervalFilter) > 0 {
			if _, ok := intervalFilter[strings.ToLower(candle.Interval)]; !ok {
				continue
			}
		}
		availableAt, err := resolver.Resolve(candle, location)
		if err != nil {
			return CausalSummary{}, fmt.Errorf("resolve availability for candle %d (%s %s): %w", i, candle.Instrument, candle.Interval, err)
		}
		availableAt = availableAt.In(location)
		if !availableAt.After(candle.Timestamp) {
			return CausalSummary{}, fmt.Errorf("availability time %s must be after candle start %s", availableAt.Format(time.RFC3339Nano), candle.Timestamp.Format(time.RFC3339Nano))
		}
		if !cfg.AvailableFrom.IsZero() && availableAt.Before(cfg.AvailableFrom) {
			continue
		}
		if !cfg.AvailableTo.IsZero() && !availableAt.Before(cfg.AvailableTo) {
			continue
		}
		events = append(events, Event{Timestamp: candle.Timestamp, AvailableAt: availableAt, Candle: candle})
	}
	batches, err := OrderIntoBatches(events)
	if err != nil {
		return CausalSummary{}, err
	}
	return DeliverBatches(ctx, batches, handler)
}

// OrderIntoBatches validates and orders already-resolved events. All events
// with equal AvailableAt are placed in one batch. It assigns deterministic
// event and batch sequence numbers, but the order within a batch is not a
// claim about exchange or network arrival order.
func OrderIntoBatches(events []Event) ([]EventBatch, error) {
	prepared := make([]Event, len(events))
	copy(prepared, events)
	seen := make(map[string]struct{}, len(prepared))
	for i := range prepared {
		event := &prepared[i]
		if event.Timestamp.IsZero() {
			event.Timestamp = event.Candle.Timestamp
		}
		if event.Timestamp.IsZero() || event.Candle.Timestamp.IsZero() {
			return nil, fmt.Errorf("event %d has a zero candle-start timestamp", i)
		}
		if !event.Timestamp.Equal(event.Candle.Timestamp) {
			return nil, fmt.Errorf("event %d timestamp does not match candle start", i)
		}
		if event.AvailableAt.IsZero() {
			return nil, fmt.Errorf("event %d has no availability timestamp", i)
		}
		if !event.AvailableAt.After(event.Timestamp) {
			return nil, fmt.Errorf("event %d availability must be after candle start", i)
		}
		if err := marketdata.ValidateCandle(event.Candle); err != nil {
			return nil, fmt.Errorf("event %d candle: %w", i, err)
		}
		key := event.Candle.Instrument + "|" + strings.ToLower(strings.TrimSpace(event.Candle.Interval)) + "|" + event.Timestamp.UTC().Format(time.RFC3339Nano)
		if event.Instrument != nil {
			key = strings.Join([]string{event.Instrument.Provider, event.Instrument.Exchange, event.Instrument.Segment, event.Instrument.Token, strings.ToLower(strings.TrimSpace(event.Candle.Interval)), event.Timestamp.UTC().Format(time.RFC3339Nano)}, "|")
		}
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate event for %s %s at %s", event.Candle.Instrument, event.Candle.Interval, event.Timestamp.Format(time.RFC3339Nano))
		}
		seen[key] = struct{}{}
	}

	sort.SliceStable(prepared, func(i, j int) bool {
		a, b := prepared[i], prepared[j]
		if !a.AvailableAt.Equal(b.AvailableAt) {
			return a.AvailableAt.Before(b.AvailableAt)
		}
		aKey, bKey := eventInstrumentSortKey(a), eventInstrumentSortKey(b)
		if aKey != bKey {
			return aKey < bKey
		}
		if !strings.EqualFold(a.Candle.Interval, b.Candle.Interval) {
			return strings.ToLower(strings.TrimSpace(a.Candle.Interval)) < strings.ToLower(strings.TrimSpace(b.Candle.Interval))
		}
		return a.Timestamp.Before(b.Timestamp)
	})

	batches := make([]EventBatch, 0)
	for i := range prepared {
		event := prepared[i]
		event.Sequence = i + 1
		if len(batches) == 0 || !batches[len(batches)-1].AvailableAt.Equal(event.AvailableAt) {
			batches = append(batches, EventBatch{Sequence: len(batches) + 1, AvailableAt: event.AvailableAt, Events: []Event{event}})
		} else {
			last := len(batches) - 1
			batches[last].Events = append(batches[last].Events, event)
		}
	}
	return batches, nil
}

// DeliverBatches invokes the handler once per availability instant and returns
// a summary of successfully delivered events. It does not sleep or use the
// machine wall clock; replay remains deterministic and offline.
func DeliverBatches(ctx context.Context, batches []EventBatch, handler BatchHandler) (CausalSummary, error) {
	if ctx == nil {
		return CausalSummary{}, errors.New("causal replay context must not be nil")
	}
	if handler == nil {
		return CausalSummary{}, ErrNilBatchHandler
	}
	summary := CausalSummary{CountsByType: make(map[string]int)}
	instruments := make(map[string]struct{})
	intervals := make(map[string]struct{})
	var previousAvailableAt time.Time
	for i, batch := range batches {
		if err := ctx.Err(); err != nil {
			return finalizeCausalSummary(summary, instruments, intervals), err
		}
		if len(batch.Events) == 0 {
			return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("batch %d is empty", i+1)
		}
		if batch.AvailableAt.IsZero() {
			return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("batch %d has zero availability time", i+1)
		}
		if i > 0 && !batch.AvailableAt.After(previousAvailableAt) {
			return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("batch %d is not strictly later than the previous availability batch", i+1)
		}
		for eventIndex, event := range batch.Events {
			if !event.AvailableAt.Equal(batch.AvailableAt) {
				return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("batch %d event %d has a different availability time", i+1, eventIndex+1)
			}
			if event.Timestamp.IsZero() || !event.Timestamp.Equal(event.Candle.Timestamp) {
				return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("batch %d event %d has inconsistent candle-start timestamps", i+1, eventIndex+1)
			}
			if !event.AvailableAt.After(event.Timestamp) {
				return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("batch %d event %d is available before its candle is complete", i+1, eventIndex+1)
			}
			if err := marketdata.ValidateCandle(event.Candle); err != nil {
				return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("batch %d event %d contains an invalid candle: %w", i+1, eventIndex+1, err)
			}
		}
		if err := handler(ctx, batch); err != nil {
			return finalizeCausalSummary(summary, instruments, intervals), fmt.Errorf("causal replay handler failed at batch %d (%s): %w", i+1, batch.AvailableAt.Format(time.RFC3339Nano), err)
		}
		previousAvailableAt = batch.AvailableAt
		summary.BatchCount++
		summary.EventCount += len(batch.Events)
		if summary.FirstAvailableAt == nil {
			ts := batch.AvailableAt
			summary.FirstAvailableAt = &ts
		}
		ts := batch.AvailableAt
		summary.LastAvailableAt = &ts
		for _, event := range batch.Events {
			instruments[event.Candle.Instrument] = struct{}{}
			intervals[strings.ToLower(strings.TrimSpace(event.Candle.Interval))] = struct{}{}
			if event.Instrument != nil {
				summary.CountsByType[string(event.Instrument.Type)]++
			}
		}
	}
	return finalizeCausalSummary(summary, instruments, intervals), nil
}

func eventInstrumentSortKey(event Event) string {
	if event.Instrument == nil {
		return strings.ToUpper(strings.TrimSpace(event.Candle.Instrument))
	}
	return strings.Join([]string{event.Instrument.Provider, event.Instrument.Exchange, event.Instrument.Segment, event.Instrument.Token}, "|")
}

func finalizeCausalSummary(summary CausalSummary, instrumentSet, intervalSet map[string]struct{}) CausalSummary {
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

func resolveLocation(location *time.Location) (*time.Location, error) {
	if location != nil {
		return location, nil
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return nil, fmt.Errorf("load default exchange timezone: %w", err)
	}
	return loc, nil
}
