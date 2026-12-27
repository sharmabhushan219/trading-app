// Package strategy defines the provider-neutral contract between market-data
// replay and strategy implementations. It deliberately does not execute orders.
package strategy

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/replay"
)

// SignalKind describes a candidate produced by a strategy. A candidate is not
// an order and must pass risk checks before it can be used by a paper simulator.
type SignalKind string

const (
	EntryCandidate SignalKind = "entry_candidate"
	ExitCandidate  SignalKind = "exit_candidate"
)

// Bias describes the underlying market direction associated with a candidate.
// It is deliberately separate from option position direction: buying a PE is
// still a long option position, even though its underlying bias is bearish.
type Bias string

const (
	Bullish Bias = "bullish"
	Bearish Bias = "bearish"
	Neutral Bias = "neutral"
)

// Signal is a rule candidate returned by a Strategy. The replay adapter fills
// the provenance fields from the event that caused this evaluation.
type EventReference struct {
	Sequence    int       `json:"sequence"`
	Instrument  string    `json:"instrument"`
	Interval    string    `json:"interval"`
	CandleStart time.Time `json:"candle_start"`
	AvailableAt time.Time `json:"available_at"`
}

type Signal struct {
	// TargetInstrument is the explicit cash-equity contract the candidate refers to.
	// It is required by the paper-trading adapter; source and target may differ.
	TargetInstrument      *instruments.Instrument `json:"target_instrument,omitempty"`
	StrategyName          string                  `json:"strategy_name"`
	Kind                  SignalKind              `json:"kind"`
	Bias                  Bias                    `json:"bias"`
	SourceInstrument      string                  `json:"source_instrument,omitempty"`
	SourceInterval        string                  `json:"source_interval,omitempty"`
	SourceTimestamp       time.Time               `json:"source_timestamp,omitempty"`
	EvaluationAvailableAt time.Time               `json:"evaluation_available_at,omitempty"`
	EvaluationEvents      []EventReference        `json:"evaluation_events,omitempty"`
	Reason                string                  `json:"reason"`
	ReferencePrice        float64                 `json:"reference_price,omitempty"`
	HasReferencePrice     bool                    `json:"has_reference_price"`
}

// Strategy evaluates one canonical market event and returns zero or more
// candidates. Instrument-aware replay supplies Event.Instrument; raw replay
// leaves it nil. Implementations may retain their own deterministic state, but
// must not submit, modify, or cancel broker orders.
type Strategy interface {
	Name() string
	Evaluate(context.Context, replay.Event) ([]Signal, error)
}

// SignalSink receives strategy candidates in replay order.
type SignalSink func(context.Context, Signal) error

// NewReplayHandler adapts a Strategy to the replay engine's event callback.
// Strategy metadata is attached by this adapter so a strategy cannot
// accidentally mislabel which candle caused its candidate.
func NewReplayHandler(s Strategy, sink SignalSink) (replay.Handler, error) {
	if s == nil {
		return nil, errors.New("strategy must not be nil")
	}
	name := strings.TrimSpace(s.Name())
	if name == "" {
		return nil, errors.New("strategy name must not be empty")
	}
	if sink == nil {
		return nil, errors.New("signal sink must not be nil")
	}

	return func(ctx context.Context, event replay.Event) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		candidates, err := s.Evaluate(ctx, event)
		if err != nil {
			return fmt.Errorf("strategy %q evaluation failed: %w", name, err)
		}
		for i := range candidates {
			candidate := candidates[i]
			if err := validateCandidate(candidate); err != nil {
				return fmt.Errorf("strategy %q returned invalid candidate %d: %w", name, i+1, err)
			}
			candidate.StrategyName = name
			candidate.SourceInstrument = event.Candle.Instrument
			candidate.SourceInterval = event.Candle.Interval
			candidate.SourceTimestamp = event.Timestamp
			if err := sink(ctx, candidate); err != nil {
				return fmt.Errorf("signal sink failed for strategy %q: %w", name, err)
			}
		}
		return nil
	}, nil
}

// BatchStrategy evaluates all market events that became available at the same
// instant. It is the preferred contract for multi-instrument strategies because
// it prevents a strategy from observing arbitrary partial ordering within a
// same-time group.
type BatchStrategy interface {
	Name() string
	EvaluateBatch(context.Context, replay.EventBatch) ([]Signal, error)
}

// NewBatchReplayHandler adapts a BatchStrategy to causal replay. Each candidate
// records the full set of events available at that instant as provenance.
func NewBatchReplayHandler(s BatchStrategy, sink SignalSink) (replay.BatchHandler, error) {
	if s == nil {
		return nil, errors.New("batch strategy must not be nil")
	}
	name := strings.TrimSpace(s.Name())
	if name == "" {
		return nil, errors.New("batch strategy name must not be empty")
	}
	if sink == nil {
		return nil, errors.New("signal sink must not be nil")
	}

	return func(ctx context.Context, batch replay.EventBatch) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if batch.AvailableAt.IsZero() || len(batch.Events) == 0 {
			return errors.New("batch must have an availability time and at least one event")
		}
		for i, event := range batch.Events {
			if !event.AvailableAt.Equal(batch.AvailableAt) {
				return fmt.Errorf("batch event %d has a different availability time", i)
			}
		}
		candidates, err := s.EvaluateBatch(ctx, batch)
		if err != nil {
			return fmt.Errorf("batch strategy %q evaluation failed: %w", name, err)
		}
		references := make([]EventReference, 0, len(batch.Events))
		for _, event := range batch.Events {
			references = append(references, EventReference{
				Sequence: event.Sequence, Instrument: event.Candle.Instrument,
				Interval: event.Candle.Interval, CandleStart: event.Timestamp,
				AvailableAt: event.AvailableAt,
			})
		}
		for i := range candidates {
			candidate := candidates[i]
			if err := validateCandidate(candidate); err != nil {
				return fmt.Errorf("batch strategy %q returned invalid candidate %d: %w", name, i+1, err)
			}
			candidate.StrategyName = name
			candidate.EvaluationAvailableAt = batch.AvailableAt
			candidate.EvaluationEvents = append([]EventReference(nil), references...)
			if len(batch.Events) == 1 {
				candidate.SourceInstrument = batch.Events[0].Candle.Instrument
				candidate.SourceInterval = batch.Events[0].Candle.Interval
				candidate.SourceTimestamp = batch.Events[0].Timestamp
			}
			if err := sink(ctx, candidate); err != nil {
				return fmt.Errorf("signal sink failed for batch strategy %q: %w", name, err)
			}
		}
		return nil
	}, nil
}

func validateCandidate(candidate Signal) error {
	switch candidate.Kind {
	case EntryCandidate, ExitCandidate:
	default:
		return fmt.Errorf("unsupported signal kind %q", candidate.Kind)
	}
	switch candidate.Bias {
	case Bullish, Bearish, Neutral:
	default:
		return fmt.Errorf("unsupported bias %q", candidate.Bias)
	}
	if strings.TrimSpace(candidate.Reason) == "" {
		return errors.New("reason must not be empty")
	}
	if candidate.HasReferencePrice {
		if candidate.ReferencePrice <= 0 || math.IsNaN(candidate.ReferencePrice) || math.IsInf(candidate.ReferencePrice, 0) {
			return errors.New("reference price must be a finite positive number")
		}
	}
	return nil
}
