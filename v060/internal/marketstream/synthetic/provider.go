// Package synthetic provides deterministic, offline quote events for testing
// the same persistence and processing path used by future authorised sources.
package synthetic

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

type Config struct {
	Ticks      int
	Interval   time.Duration
	BasePrices map[string]float64
	PriceStep  float64
	Clock      func() time.Time
}

type Provider struct{ config Config }

func New(config Config) (*Provider, error) {
	if config.Ticks <= 0 || config.Ticks > 10000 {
		return nil, errors.New("ticks must be between 1 and 10000")
	}
	if config.Interval < 0 {
		return nil, errors.New("interval must not be negative")
	}
	if config.PriceStep < 0 || math.IsNaN(config.PriceStep) || math.IsInf(config.PriceStep, 0) {
		return nil, errors.New("price step must be finite and must not be negative")
	}
	if config.Clock == nil {
		config.Clock = time.Now
	}
	if len(config.BasePrices) == 0 {
		return nil, errors.New("at least one synthetic instrument price is required")
	}
	normalizedPrices := make(map[string]float64, len(config.BasePrices))
	for symbol, price := range config.BasePrices {
		key := strings.ToUpper(strings.TrimSpace(symbol))
		if key == "" || price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
			return nil, fmt.Errorf("invalid synthetic base price for %q", symbol)
		}
		if _, exists := normalizedPrices[key]; exists {
			return nil, fmt.Errorf("duplicate synthetic instrument after normalization: %s", key)
		}
		normalizedPrices[key] = price
	}
	config.BasePrices = normalizedPrices
	return &Provider{config: config}, nil
}

func (p *Provider) Name() string { return "synthetic-stream" }

func (p *Provider) Stream(ctx context.Context, symbols []string, emit func(marketdata.Quote) error) error {
	if p == nil {
		return errors.New("synthetic provider is nil")
	}
	if emit == nil {
		return errors.New("quote callback is required")
	}
	if ctx == nil {
		return errors.New("context is required")
	}
	if len(symbols) == 0 {
		return errors.New("at least one instrument is required")
	}
	normalizedSymbols := make([]string, 0, len(symbols))
	seenSymbols := make(map[string]struct{}, len(symbols))
	for _, symbol := range symbols {
		key := strings.ToUpper(strings.TrimSpace(symbol))
		if key == "" {
			return errors.New("instrument symbols must not be empty")
		}
		if _, exists := seenSymbols[key]; exists {
			return fmt.Errorf("duplicate instrument symbol %q", key)
		}
		if _, exists := p.config.BasePrices[key]; !exists {
			return fmt.Errorf("no synthetic base price configured for %q", key)
		}
		seenSymbols[key] = struct{}{}
		normalizedSymbols = append(normalizedSymbols, key)
	}
	for tick := 0; tick < p.config.Ticks; tick++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if tick > 0 && p.config.Interval > 0 {
			timer := time.NewTimer(p.config.Interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		for _, symbol := range normalizedSymbols {
			base := p.config.BasePrices[symbol]
			now := p.config.Clock().UTC()
			price := base + float64(tick)*p.config.PriceStep
			if math.IsNaN(price) || math.IsInf(price, 0) {
				return fmt.Errorf("synthetic price overflow for %s", symbol)
			}
			quote := marketdata.Quote{Instrument: symbol, LastPrice: price, ExchangeTime: now, ReceivedAt: now}
			if err := quote.Validate(); err != nil {
				return fmt.Errorf("validate synthetic quote: %w", err)
			}
			if err := emit(quote); err != nil {
				return fmt.Errorf("emit synthetic quote: %w", err)
			}
		}
	}
	return nil
}
