// Package stockstrategy adapts the confirmed 15:10 IST cash-equity rules to
// causal replay. It reads only a completed 1-minute candle (15:09-15:10),
// completed prior daily/weekly/monthly bars, and the paper portfolio position.
package stockstrategy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/stockath"
	"trading-gate-offline-data-proof/internal/stockdecision"
	"trading-gate-offline-data-proof/internal/strategy"
)

type History struct {
	Daily   []marketdata.Candle
	Weekly  []marketdata.Candle
	Monthly []marketdata.Candle
}

type PositionLookup func(instruments.Instrument) bool

type Config struct {
	Master          *instruments.Master
	Provider        string
	Location        *time.Location
	HistoryBySymbol map[string]History
	IsPositionOpen  PositionLookup
}

type Strategy struct {
	master       *instruments.Master
	provider     string
	location     *time.Location
	history      map[string]History
	positionOpen PositionLookup
}

func New(cfg Config) (*Strategy, error) {
	if cfg.Master == nil {
		return nil, errors.New("instrument master is required")
	}
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	if cfg.Provider == "" {
		return nil, errors.New("provider is required")
	}
	if cfg.Location == nil {
		loc, err := time.LoadLocation(stockdecision.MarketTimezone)
		if err != nil {
			return nil, fmt.Errorf("load exchange timezone: %w", err)
		}
		cfg.Location = loc
	}
	if len(cfg.HistoryBySymbol) == 0 {
		return nil, errors.New("completed-period history is required")
	}
	if cfg.IsPositionOpen == nil {
		return nil, errors.New("paper portfolio position lookup is required")
	}
	copied := make(map[string]History, len(cfg.HistoryBySymbol))
	for symbol, h := range cfg.HistoryBySymbol {
		key := strings.ToUpper(strings.TrimSpace(symbol))
		if key == "" {
			return nil, errors.New("history contains an empty symbol")
		}
		if _, exists := copied[key]; exists {
			return nil, fmt.Errorf("duplicate normalized history symbol %q", key)
		}
		if err := validateHistory(key, h); err != nil {
			return nil, err
		}
		copied[key] = History{Daily: append([]marketdata.Candle(nil), h.Daily...), Weekly: append([]marketdata.Candle(nil), h.Weekly...), Monthly: append([]marketdata.Candle(nil), h.Monthly...)}
	}
	return &Strategy{master: cfg.Master, provider: cfg.Provider, location: cfg.Location, history: copied, positionOpen: cfg.IsPositionOpen}, nil
}

func (s *Strategy) Name() string { return "stock-ath-breakout-1510" }

// EvaluateBatch emits at most one decision per symbol per exchange session.
// The required 15:10 snapshot is the close of the 1m candle starting at 15:09.
func (s *Strategy) EvaluateBatch(ctx context.Context, batch replay.EventBatch) ([]strategy.Signal, error) {
	if s == nil {
		return nil, errors.New("stock strategy is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if batch.AvailableAt.IsZero() || len(batch.Events) == 0 {
		return nil, errors.New("causal batch is empty or has no availability time")
	}
	at := batch.AvailableAt.In(s.location)
	if at.Hour() != stockdecision.DecisionHour || at.Minute() != stockdecision.DecisionMinute || at.Second() != 0 || at.Nanosecond() != 0 {
		return nil, nil
	}
	signals := make([]strategy.Signal, 0)
	seen := make(map[string]struct{})
	for _, event := range batch.Events {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !strings.EqualFold(strings.TrimSpace(event.Candle.Interval), "1m") {
			continue
		}
		if !event.AvailableAt.Equal(batch.AvailableAt) {
			return nil, errors.New("event availability does not match batch")
		}
		localStart := event.Timestamp.In(s.location)
		if !localStart.Add(time.Minute).Equal(at) {
			return nil, fmt.Errorf("15:10 decision requires a 1-minute candle ending exactly at 15:10; got %s", localStart.Format(time.RFC3339))
		}
		symbol := strings.ToUpper(strings.TrimSpace(event.Candle.Instrument))
		if _, duplicate := seen[symbol]; duplicate {
			return nil, fmt.Errorf("batch contains duplicate 1-minute decision event for %s", symbol)
		}
		seen[symbol] = struct{}{}
		instrument, err := s.master.FindByProviderSymbol(s.provider, symbol)
		if err != nil {
			return nil, fmt.Errorf("resolve target %s: %w", symbol, err)
		}
		if instrument.Type != instruments.TypeEquity {
			return nil, fmt.Errorf("stock strategy rejects non-cash-equity target %s", symbol)
		}
		history, ok := s.history[symbol]
		if !ok {
			return nil, fmt.Errorf("completed-period history missing for %s", symbol)
		}
		daily := completedBefore(history.Daily, "1d", at, s.location)
		weekly := completedBefore(history.Weekly, "1w", at, s.location)
		monthly := completedBefore(history.Monthly, "1mo", at, s.location)
		previous, ok := latestDaily(daily, at, s.location)
		if !ok {
			return nil, fmt.Errorf("previous completed daily bar missing for %s", symbol)
		}
		positionOpen := false
		if s.positionOpen != nil {
			positionOpen = s.positionOpen(instrument)
		}
		snapshot := stockdecision.Snapshot{
			ObservedAt: at, Instrument: symbol, CurrentPrice: event.Candle.Close,
			PreviousDayHigh: previous.High, PreviousDayLow: previous.Low,
			PositionOpen: positionOpen,
			ATHHistory:   stockath.History{Instrument: symbol, AsOf: at, Location: s.location, Daily: daily, Weekly: weekly, Monthly: monthly},
		}
		decision, err := stockdecision.Evaluate(snapshot)
		if err != nil {
			return nil, fmt.Errorf("evaluate %s at %s: %w", symbol, at.Format(time.RFC3339), err)
		}
		var kind strategy.SignalKind
		bias := strategy.Bullish
		switch decision.Action {
		case stockdecision.ActionEntryCandidate:
			kind = strategy.EntryCandidate
		case stockdecision.ActionExitCandidate:
			kind = strategy.ExitCandidate
			bias = strategy.Bearish
		default:
			continue
		}
		signals = append(signals, strategy.Signal{
			TargetInstrument: &instrument, Kind: kind, Bias: bias,
			Reason:         strings.Join(decision.Reasons, "; "),
			ReferencePrice: event.Candle.Close, HasReferencePrice: true,
		})
	}
	return signals, nil
}

func completedBefore(bars []marketdata.Candle, interval string, asOf time.Time, loc *time.Location) []marketdata.Candle {
	out := make([]marketdata.Candle, 0, len(bars))
	for _, bar := range bars {
		ts := bar.Timestamp.In(loc)
		include := false
		switch interval {
		case "1d":
			include = dateKey(ts) < dateKey(asOf)
		case "1w":
			y1, w1 := ts.ISOWeek()
			y2, w2 := asOf.ISOWeek()
			include = y1 < y2 || (y1 == y2 && w1 < w2)
		case "1mo":
			y1, m1, _ := ts.Date()
			y2, m2, _ := asOf.Date()
			include = y1 < y2 || (y1 == y2 && m1 < m2)
		}
		if include {
			out = append(out, bar)
		}
	}
	return out
}

func latestDaily(bars []marketdata.Candle, asOf time.Time, loc *time.Location) (marketdata.Candle, bool) {
	var latest marketdata.Candle
	found := false
	for _, bar := range bars {
		if !bar.Timestamp.In(loc).Before(asOf) {
			continue
		}
		if !found || bar.Timestamp.After(latest.Timestamp) {
			latest, found = bar, true
		}
	}
	return latest, found
}

func dateKey(t time.Time) string { return t.In(t.Location()).Format("2006-01-02") }

// PortfolioPositionLookup adapts the paper portfolio's current long holdings.
func PortfolioPositionLookup(portfolio *papertrading.Portfolio) PositionLookup {
	return func(in instruments.Instrument) bool {
		if portfolio == nil {
			return false
		}
		return portfolio.Positions[papertrading.InstrumentKey(in)].Quantity > 0
	}
}

func validateHistory(symbol string, history History) error {
	for _, group := range []struct {
		name, interval string
		bars           []marketdata.Candle
	}{
		{name: "daily", interval: "1d", bars: history.Daily},
		{name: "weekly", interval: "1w", bars: history.Weekly},
		{name: "monthly", interval: "1mo", bars: history.Monthly},
	} {
		var previous time.Time
		for i, bar := range group.bars {
			if !strings.EqualFold(strings.TrimSpace(bar.Instrument), symbol) {
				return fmt.Errorf("%s history row %d instrument %q does not match %s", group.name, i+1, bar.Instrument, symbol)
			}
			if !strings.EqualFold(strings.TrimSpace(bar.Interval), group.interval) {
				return fmt.Errorf("%s history row %d interval %q; expected %s", group.name, i+1, bar.Interval, group.interval)
			}
			if err := marketdata.ValidateCandle(bar); err != nil {
				return fmt.Errorf("%s history row %d: %w", group.name, i+1, err)
			}
			if !previous.IsZero() && !bar.Timestamp.After(previous) {
				return fmt.Errorf("%s history for %s must be strictly chronological", group.name, symbol)
			}
			previous = bar.Timestamp
		}
	}
	return nil
}
