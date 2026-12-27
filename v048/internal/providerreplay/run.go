// Package providerreplay connects the provider-neutral historical-data
// contract to the deterministic replay engine. It contains no broker code.
package providerreplay

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

var (
	ErrNoCandles  = errors.New("historical provider returned no candles")
	ErrNilSource  = errors.New("historical candle source must not be nil")
	ErrNilHandler = errors.New("replay handler must not be nil")
)

// Result describes a provider-backed replay. ProviderName is populated when
// the source also implements Name() string; otherwise it remains "unknown".
type Result struct {
	ProviderName string                       `json:"provider_name"`
	Request      marketdata.HistoricalRequest `json:"request"`
	Summary      replay.Summary               `json:"summary"`
}

// Run fetches one instrument/interval/range from source, validates that the
// provider honoured the request, then replays the candles chronologically.
// The request range is half-open: From is inclusive and To is exclusive.
func Run(
	ctx context.Context,
	source marketdata.HistoricalCandleSource,
	request marketdata.HistoricalRequest,
	handler replay.Handler,
) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("context must not be nil")
	}
	if source == nil {
		return Result{}, ErrNilSource
	}
	if handler == nil {
		return Result{}, ErrNilHandler
	}
	if err := request.Validate(); err != nil {
		return Result{}, fmt.Errorf("invalid historical request: %w", err)
	}

	candles, err := source.GetHistoricalCandles(ctx, request)
	if err != nil {
		return Result{}, fmt.Errorf("get historical candles: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if len(candles) == 0 {
		return Result{}, ErrNoCandles
	}
	if err := validateProviderCandles(candles, request); err != nil {
		return Result{}, err
	}

	summary, err := replay.Run(ctx, candles, replay.Config{}, handler)
	if err != nil {
		return Result{ProviderName: providerName(source), Request: request, Summary: summary}, err
	}

	return Result{
		ProviderName: providerName(source),
		Request:      request,
		Summary:      summary,
	}, nil
}

func validateProviderCandles(candles []marketdata.Candle, request marketdata.HistoricalRequest) error {
	instrument := normalize(request.Instrument)
	interval := strings.ToLower(strings.TrimSpace(request.Interval))
	seen := make(map[string]struct{}, len(candles))

	for i, candle := range candles {
		if normalize(candle.Instrument) != instrument {
			return fmt.Errorf("provider contract violation at candle %d: requested instrument %q, received %q", i, request.Instrument, candle.Instrument)
		}
		if strings.ToLower(strings.TrimSpace(candle.Interval)) != interval {
			return fmt.Errorf("provider contract violation at candle %d: requested interval %q, received %q", i, request.Interval, candle.Interval)
		}
		if candle.Timestamp.Before(request.From) || !candle.Timestamp.Before(request.To) {
			return fmt.Errorf("provider contract violation at candle %d: timestamp %s is outside requested range [%s, %s)", i, candle.Timestamp.Format("2006-01-02T15:04:05.999999999Z07:00"), request.From.Format("2006-01-02T15:04:05.999999999Z07:00"), request.To.Format("2006-01-02T15:04:05.999999999Z07:00"))
		}
		if err := marketdata.ValidateCandle(candle); err != nil {
			return fmt.Errorf("invalid provider candle %d: %w", i, err)
		}
		key := instrument + "|" + interval + "|" + candle.Timestamp.UTC().Format("2006-01-02T15:04:05.999999999Z")
		if _, exists := seen[key]; exists {
			return fmt.Errorf("provider contract violation: duplicate candle at %s", candle.Timestamp.Format("2006-01-02T15:04:05.999999999Z07:00"))
		}
		seen[key] = struct{}{}
	}
	return nil
}

func providerName(source marketdata.HistoricalCandleSource) string {
	if named, ok := source.(interface{ Name() string }); ok {
		name := strings.TrimSpace(named.Name())
		if name != "" {
			return name
		}
	}
	return "unknown"
}

func normalize(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}
