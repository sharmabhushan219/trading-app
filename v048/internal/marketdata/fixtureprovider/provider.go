// Package fixtureprovider implements deterministic, offline market-data sources.
// It is intended for development and tests, not live trading.
package fixtureprovider

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"trading-gate-offline-data-proof/internal/marketdata"
)

var ErrNotFound = errors.New("fixture market data not found")

// Provider serves immutable in-memory fixtures through the production contracts.
type Provider struct {
	name    string
	quotes  map[string]marketdata.Quote
	candles []marketdata.Candle
}

func New(name string, quotes []marketdata.Quote, candles []marketdata.Candle) (*Provider, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("provider name must not be empty")
	}
	p := &Provider{name: name, quotes: make(map[string]marketdata.Quote, len(quotes)), candles: make([]marketdata.Candle, 0, len(candles))}
	for _, q := range quotes {
		if err := q.Validate(); err != nil {
			return nil, fmt.Errorf("invalid quote for %q: %w", q.Instrument, err)
		}
		key := normalize(q.Instrument)
		if _, exists := p.quotes[key]; exists {
			return nil, fmt.Errorf("duplicate quote fixture for %q", q.Instrument)
		}
		p.quotes[key] = cloneQuote(q)
	}
	for i, c := range candles {
		if strings.TrimSpace(c.Instrument) == "" || strings.TrimSpace(c.Interval) == "" || c.Timestamp.IsZero() {
			return nil, fmt.Errorf("invalid candle fixture at index %d: identity and timestamp are required", i)
		}
		if err := marketdata.ValidateCandle(c); err != nil {
			return nil, fmt.Errorf("invalid candle fixture at index %d: %w", i, err)
		}
		p.candles = append(p.candles, cloneCandle(c))
	}
	sort.Slice(p.candles, func(i, j int) bool {
		if p.candles[i].Instrument != p.candles[j].Instrument {
			return p.candles[i].Instrument < p.candles[j].Instrument
		}
		if p.candles[i].Interval != p.candles[j].Interval {
			return p.candles[i].Interval < p.candles[j].Interval
		}
		return p.candles[i].Timestamp.Before(p.candles[j].Timestamp)
	})
	return p, nil
}

func (p *Provider) Name() string { return p.name }

func (p *Provider) GetQuote(ctx context.Context, instrument string) (marketdata.Quote, error) {
	if err := ctx.Err(); err != nil {
		return marketdata.Quote{}, err
	}
	q, ok := p.quotes[normalize(instrument)]
	if !ok {
		return marketdata.Quote{}, fmt.Errorf("%w: quote for %s", ErrNotFound, instrument)
	}
	return cloneQuote(q), nil
}

func (p *Provider) GetHistoricalCandles(ctx context.Context, request marketdata.HistoricalRequest) ([]marketdata.Candle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	instrument, interval := normalize(request.Instrument), strings.ToLower(strings.TrimSpace(request.Interval))
	out := make([]marketdata.Candle, 0)
	for _, c := range p.candles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if normalize(c.Instrument) != instrument || strings.ToLower(c.Interval) != interval {
			continue
		}
		if c.Timestamp.Before(request.From) || !c.Timestamp.Before(request.To) {
			continue
		}
		out = append(out, cloneCandle(c))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: candles for %s %s", ErrNotFound, request.Instrument, request.Interval)
	}
	return out, nil
}

func normalize(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
func cloneQuote(q marketdata.Quote) marketdata.Quote {
	if q.Bid != nil {
		v := *q.Bid
		q.Bid = &v
	}
	if q.Ask != nil {
		v := *q.Ask
		q.Ask = &v
	}
	return q
}
func cloneCandle(c marketdata.Candle) marketdata.Candle {
	if c.Bid != nil {
		v := *c.Bid
		c.Bid = &v
	}
	if c.Ask != nil {
		v := *c.Ask
		c.Ask = &v
	}
	return c
}
