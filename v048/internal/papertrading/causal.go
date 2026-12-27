package papertrading

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"trading-gate-offline-data-proof/internal/marketdata"

	"trading-gate-offline-data-proof/internal/replay"
)

// ProcessCausalBatch applies eligible fills from every candle in a complete
// event-time batch before invoking evaluate. This ordering is intentional:
// orders created by evaluate cannot fill against candles in the same batch.
// The callback is where a strategy adapter may evaluate the batch and submit
// new pending orders. Callers must provide instrument-resolved replay events.
func (p *Portfolio) ProcessCausalBatch(ctx context.Context, batch replay.EventBatch, evaluate func(context.Context) error) ([]Fill, error) {
	if p == nil {
		return nil, errors.New("portfolio must not be nil")
	}
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}
	if batch.Sequence < 1 || batch.AvailableAt.IsZero() || len(batch.Events) == 0 {
		return nil, errors.New("causal batch requires sequence, availability time and events")
	}
	if evaluate == nil {
		return nil, errors.New("batch evaluator must not be nil")
	}
	// Work on a deep snapshot so a malformed later event or strategy failure
	// cannot leave a half-applied batch in the portfolio.
	snapshot := clonePortfolio(p)
	committed := false
	defer func() {
		if !committed {
			*p = *snapshot
		}
	}()
	fills := make([]Fill, 0)
	for i, event := range batch.Events {
		if err := ctx.Err(); err != nil {
			return fills, err
		}
		if event.Instrument == nil {
			return fills, fmt.Errorf("batch event %d has no resolved instrument", i)
		}
		if !event.AvailableAt.Equal(batch.AvailableAt) {
			return fills, fmt.Errorf("batch event %d availability does not match batch", i)
		}
		if event.Timestamp.IsZero() || !event.Timestamp.Equal(event.Candle.Timestamp) || !event.AvailableAt.After(event.Timestamp) {
			return fills, fmt.Errorf("batch event %d has invalid candle timing", i)
		}
		if err := validateCashEquity(*event.Instrument); err != nil {
			return fills, fmt.Errorf("batch event %d instrument: %w", i, err)
		}
		if !sameSymbol(event.Candle.Instrument, event.Instrument.TradingSymbol) {
			return fills, fmt.Errorf("batch event %d candle symbol %q does not match resolved instrument %q", i, event.Candle.Instrument, event.Instrument.TradingSymbol)
		}
		if err := validateEventCandle(event.Candle); err != nil {
			return fills, fmt.Errorf("batch event %d candle: %w", i, err)
		}
		newFills, err := p.ProcessCandle(*event.Instrument, event.Timestamp, event.Candle.Open)
		if err != nil {
			return fills, fmt.Errorf("process batch event %d: %w", i, err)
		}
		fills = append(fills, newFills...)
	}
	if err := ctx.Err(); err != nil {
		return fills, err
	}
	if err := evaluate(ctx); err != nil {
		return nil, fmt.Errorf("evaluate causal batch %d: %w", batch.Sequence, err)
	}
	committed = true
	return fills, nil
}

func sameSymbol(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func validateEventCandle(c marketdata.Candle) error {
	return marketdata.ValidateCandle(c)
}

// clonePortfolio copies all mutable portfolio state used during a causal batch.
func clonePortfolio(p *Portfolio) *Portfolio {
	clone := *p
	clone.Positions = make(map[string]Position, len(p.Positions))
	for key, value := range p.Positions {
		clone.Positions[key] = value
	}
	clone.Orders = append([]Order(nil), p.Orders...)
	for i := range clone.Orders {
		if p.Orders[i].FilledAt != nil {
			t := *p.Orders[i].FilledAt
			clone.Orders[i].FilledAt = &t
		}
		if p.Orders[i].RejectedAt != nil {
			t := *p.Orders[i].RejectedAt
			clone.Orders[i].RejectedAt = &t
		}
	}
	clone.Fills = append([]Fill(nil), p.Fills...)
	clone.Ledger = append([]CashLedgerEntry(nil), p.Ledger...)
	return &clone
}
