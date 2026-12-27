package papertrading

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/strategy"
)

// NewSignalOrderSink adapts strategy candidates into deterministic pending
// paper orders. Entry candidates buy the configured share quantity. Exit
// candidates sell the entire currently-held long position for the target.
// No broker or external execution API is involved.
func NewSignalOrderSink(portfolio *Portfolio, entryQuantity int64) (strategy.SignalSink, error) {
	if portfolio == nil {
		return nil, errors.New("portfolio must not be nil")
	}
	if entryQuantity <= 0 {
		return nil, errors.New("entry quantity must be positive")
	}
	var sequence uint64
	return func(ctx context.Context, signal strategy.Signal) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if signal.TargetInstrument == nil {
			return errors.New("strategy signal must specify target instrument")
		}
		instrument := *signal.TargetInstrument
		if err := validateCashEquity(instrument); err != nil {
			return fmt.Errorf("signal target: %w", err)
		}
		createdAt := signal.EvaluationAvailableAt
		if createdAt.IsZero() {
			return errors.New("signal evaluation availability time is required")
		}
		if strings.TrimSpace(signal.StrategyName) == "" {
			return errors.New("signal strategy name is required")
		}
		quantity := entryQuantity
		side := Buy
		switch signal.Kind {
		case strategy.EntryCandidate:
			side = Buy
		case strategy.ExitCandidate:
			side = Sell
			position := portfolio.Positions[InstrumentKey(instrument)]
			if position.Quantity <= 0 {
				// An exit emitted after an entry that was rejected by cash or
				// risk controls is an inert no-op, not a strategy-processing failure.
				return nil
			}
			quantity = position.Quantity
		default:
			return fmt.Errorf("unsupported strategy signal kind %q", signal.Kind)
		}
		sequence++
		order := Order{
			ID: fmt.Sprintf("PAPER-%06d", sequence), Instrument: instrument,
			Side: side, Quantity: quantity, Type: MarketNextOpen,
			CreatedAt: createdAt, EligibleAfter: createdAt,
		}
		if err := portfolio.SubmitOrder(order); err != nil {
			sequence--
			return fmt.Errorf("submit paper order for %s: %w", signal.Kind, err)
		}
		return nil
	}, nil
}

// NewBatchPaperTradingHandler wires a batch strategy to the causal portfolio
// processor. Prior orders are processed at current candle opens first; only
// then is the strategy evaluated and its new orders queued for a later batch.
func NewBatchPaperTradingHandler(s strategy.BatchStrategy, portfolio *Portfolio, entryQuantity int64) (replay.BatchHandler, error) {
	if portfolio == nil {
		return nil, errors.New("portfolio must not be nil")
	}
	sink, err := NewSignalOrderSink(portfolio, entryQuantity)
	if err != nil {
		return nil, err
	}
	evaluate, err := strategy.NewBatchReplayHandler(s, sink)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, batch replay.EventBatch) error {
		_, err := portfolio.ProcessCausalBatch(ctx, batch, func(ctx context.Context) error {
			return evaluate(ctx, batch)
		})
		return err
	}, nil
}
