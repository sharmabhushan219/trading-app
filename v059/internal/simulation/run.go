// Package simulation composes dataset auditing and instrument-aware historical
// replay into one offline, deterministic pipeline. It contains no broker
// connectivity, live-feed handling, or order functionality.
package simulation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instrumentreplay"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

var (
	ErrDatasetNotReady = errors.New("dataset did not pass integrity audit; replay was not started")
	ErrNilHandler      = errors.New("simulation replay handler must not be nil")
)

type Config struct {
	Provider     string
	Master       *instruments.Master
	Candles      []marketdata.Candle
	SourceReport marketdata.Report
	Audit        datasetaudit.Config
}

type Result struct {
	Status       string                          `json:"status"`
	Audit        datasetaudit.Report             `json:"audit"`
	Replay       *instrumentreplay.Summary       `json:"replay,omitempty"`
	CausalReplay *instrumentreplay.CausalSummary `json:"causal_replay,omitempty"`
}

type Handler = instrumentreplay.Handler

// Run audits the full dataset first. It only begins replay when the audit status
// is PASS; INCOMPLETE and FAIL datasets are never silently replayed.
func Run(ctx context.Context, cfg Config, handler Handler) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("simulation context must not be nil")
	}
	if handler == nil {
		return Result{}, ErrNilHandler
	}
	if cfg.Master == nil {
		return Result{}, errors.New("instrument master must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	// Normalize the timestamp's location representation while retaining the
	// canonical candle-start instant established at ingestion. This ensures
	// replay events carry exchange-local timestamps consistently.
	normalizedCandles, err := marketdata.NormalizeCandles(
		cfg.Candles,
		marketdata.TimestampAtStart,
		cfg.Audit.Location,
	)
	if err != nil {
		return Result{}, fmt.Errorf("normalize canonical candle timestamps: %w", err)
	}

	auditReport, err := datasetaudit.Audit(
		cfg.Master,
		cfg.Provider,
		normalizedCandles,
		cfg.SourceReport,
		cfg.Audit,
	)
	if err != nil {
		return Result{}, fmt.Errorf("audit dataset: %w", err)
	}
	result := Result{Status: auditReport.Status, Audit: auditReport}
	if auditReport.Status != "PASS" {
		return result, ErrDatasetNotReady
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}

	replaySummary, err := instrumentreplay.Run(
		ctx,
		cfg.Master,
		cfg.Provider,
		normalizedCandles,
		cfg.Audit.Location,
		handler,
	)
	result.Replay = &replaySummary
	if err != nil {
		result.Status = "REPLAY_FAILED"
		return result, fmt.Errorf("instrument-aware replay: %w", err)
	}
	return result, nil
}

// RunCausal audits the entire dataset and then replays it in event-time batches.
// A candle is delivered only at its computed availability time (for example,
// a 09:15 1-minute candle becomes available at 09:16). Calendar intervals need
// a session-aware AvailabilityResolver and are not accepted by the default
// fixed intraday resolver.
func RunCausal(ctx context.Context, cfg Config, resolver replay.AvailabilityResolver, handler replay.BatchHandler) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("simulation context must not be nil")
	}
	if handler == nil {
		return Result{}, replay.ErrNilBatchHandler
	}
	if resolver == nil {
		return Result{}, replay.ErrNilAvailabilityResolver
	}
	if cfg.Master == nil {
		return Result{}, errors.New("instrument master must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	location := cfg.Audit.Location
	if location == nil {
		var err error
		location, err = time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return Result{}, fmt.Errorf("load default exchange timezone: %w", err)
		}
		cfg.Audit.Location = location
	}
	normalizedCandles, err := marketdata.NormalizeCandles(cfg.Candles, marketdata.TimestampAtStart, location)
	if err != nil {
		return Result{}, fmt.Errorf("normalize canonical candle timestamps: %w", err)
	}
	// A causal run may use a multi-session dataset for provenance and approval,
	// but its session audit must inspect only the explicitly selected session
	// window. Historical context remains in the immutable dataset and strategy
	// history inputs; it is not misclassified as an out-of-session candle.
	replayCandles, err := candlesInAuditWindow(normalizedCandles, cfg.Audit)
	if err != nil {
		return Result{}, fmt.Errorf("resolve replay audit window: %w", err)
	}
	auditReport, err := datasetaudit.Audit(cfg.Master, cfg.Provider, replayCandles, cfg.SourceReport, cfg.Audit)
	if err != nil {
		return Result{}, fmt.Errorf("audit dataset: %w", err)
	}
	result := Result{Status: auditReport.Status, Audit: auditReport}
	if auditReport.Status != "PASS" {
		return result, ErrDatasetNotReady
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}

	causalSummary, err := instrumentreplay.RunCausalBatches(
		ctx, cfg.Master, cfg.Provider, replayCandles, cfg.Audit.Location, resolver, handler,
	)
	result.CausalReplay = &causalSummary
	if err != nil {
		result.Status = "REPLAY_FAILED"
		return result, fmt.Errorf("causal instrument-aware replay: %w", err)
	}
	return result, nil
}

// candlesInAuditWindow keeps replay bounded to the exact exchange session and
// half-open candle-start window that passed the integrity audit.
func candlesInAuditWindow(candles []marketdata.Candle, cfg datasetaudit.Config) ([]marketdata.Candle, error) {
	if cfg.Location == nil || cfg.SessionDate.IsZero() {
		return nil, errors.New("audit location and session date are required")
	}
	from, err := time.Parse("15:04", cfg.WindowStart)
	if err != nil {
		return nil, fmt.Errorf("parse audit window start: %w", err)
	}
	to, err := time.Parse("15:04", cfg.WindowEnd)
	if err != nil {
		return nil, fmt.Errorf("parse audit window end: %w", err)
	}
	y, m, d := cfg.SessionDate.In(cfg.Location).Date()
	start := time.Date(y, m, d, from.Hour(), from.Minute(), 0, 0, cfg.Location)
	end := time.Date(y, m, d, to.Hour(), to.Minute(), 0, 0, cfg.Location)
	if !end.After(start) {
		return nil, errors.New("audit window end must be after start")
	}
	out := make([]marketdata.Candle, 0, len(candles))
	for _, candle := range candles {
		ts := candle.Timestamp.In(cfg.Location)
		cy, cm, cd := ts.Date()
		if cy == y && cm == m && cd == d && !ts.Before(start) && ts.Before(end) {
			out = append(out, candle)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no candles fall inside the audited session window")
	}
	return out, nil
}
