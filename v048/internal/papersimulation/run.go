// Package papersimulation composes audited causal replay with the offline
// long-only cash-equity paper portfolio. It has no broker or live-feed code.
package papersimulation

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/paperanalytics"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/simulation"
	"trading-gate-offline-data-proof/internal/strategy"
)

type DatasetProvenance struct {
	DatasetID     string `json:"dataset_id"`
	DatasetSHA256 string `json:"dataset_sha256"`
	DatasetPath   string `json:"dataset_path"`
}

type Config struct {
	Dataset         *DatasetProvenance
	Simulation      simulation.Config
	Resolver        replay.AvailabilityResolver
	Portfolio       papertrading.Config
	Strategy        strategy.BatchStrategy
	StrategyFactory func(*papertrading.Portfolio) (strategy.BatchStrategy, error)
	EntryQuantity   int64
}

type Report struct {
	Dataset           *DatasetProvenance            `json:"dataset,omitempty"`
	Status            string                        `json:"status"`
	Pipeline          simulation.Result             `json:"pipeline"`
	Portfolio         *papertrading.Portfolio       `json:"portfolio,omitempty"`
	EndingMarketValue papertrading.Money            `json:"ending_market_value_paise"`
	EndingEquity      papertrading.Money            `json:"ending_equity_paise"`
	UnrealisedPnL     papertrading.Money            `json:"unrealised_pnl_paise"`
	OpenPositions     int                           `json:"open_positions"`
	PendingOrders     int                           `json:"pending_orders"`
	RejectedOrders    int                           `json:"rejected_orders"`
	Marks             map[string]papertrading.Money `json:"closing_marks_paise"`
	Analytics         paperanalytics.Report         `json:"analytics"`
	EmergencyStopped  bool                          `json:"emergency_stopped"`
}

// Run performs the dataset integrity gate, causal replay, next-open simulated
// fills, and end-of-data mark-to-market. Only cash equities and long positions
// are supported. It never submits external orders.
func Run(ctx context.Context, cfg Config) (Report, error) {
	if ctx == nil {
		return Report{}, errors.New("context must not be nil")
	}
	if cfg.Strategy == nil && cfg.StrategyFactory == nil {
		return Report{}, errors.New("batch strategy or strategy factory must not be nil")
	}
	if cfg.Strategy != nil && cfg.StrategyFactory != nil {
		return Report{}, errors.New("provide either a batch strategy or a strategy factory, not both")
	}
	if cfg.Resolver == nil {
		return Report{}, errors.New("availability resolver must not be nil")
	}
	if cfg.Simulation.Master == nil {
		return Report{}, errors.New("instrument master must not be nil")
	}
	if cfg.EntryQuantity <= 0 {
		return Report{}, errors.New("entry quantity must be positive")
	}
	if len(cfg.Simulation.Candles) == 0 {
		return Report{}, errors.New("historical candles are required")
	}
	if cfg.Simulation.Audit.Location == nil {
		location, err := time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return Report{}, fmt.Errorf("load exchange timezone: %w", err)
		}
		cfg.Simulation.Audit.Location = location
	}
	start := cfg.Simulation.Audit.SessionDate
	if start.IsZero() {
		return Report{}, errors.New("audit session date is required to initialise portfolio")
	}
	portfolio, err := papertrading.NewPortfolio(cfg.Portfolio, start)
	if err != nil {
		return Report{}, fmt.Errorf("create paper portfolio: %w", err)
	}

	activeStrategy := cfg.Strategy
	if cfg.StrategyFactory != nil {
		activeStrategy, err = cfg.StrategyFactory(portfolio)
		if err != nil {
			return Report{}, fmt.Errorf("create portfolio-aware strategy: %w", err)
		}
		if activeStrategy == nil {
			return Report{}, errors.New("strategy factory returned nil strategy")
		}
	}
	handler, err := papertrading.NewBatchPaperTradingHandler(activeStrategy, portfolio, cfg.EntryQuantity)
	if err != nil {
		return Report{}, fmt.Errorf("create paper-trading handler: %w", err)
	}
	points := make([]paperanalytics.EquityPoint, 0)
	latestMarks := make(map[string]papertrading.Money)
	trackingHandler := func(ctx context.Context, batch replay.EventBatch) error {
		if err := handler(ctx, batch); err != nil {
			return err
		}
		for _, event := range batch.Events {
			if event.Instrument == nil {
				continue
			}
			key := papertrading.InstrumentKey(*event.Instrument)
			mark, err := papertrading.ParseMoney(fmt.Sprintf("%.2f", event.Candle.Close))
			if err != nil {
				return fmt.Errorf("convert equity mark for %s: %w", event.Instrument.TradingSymbol, err)
			}
			latestMarks[key] = mark
		}
		marketValue := papertrading.Money(0)
		for key, position := range portfolio.Positions {
			if price, ok := latestMarks[key]; ok {
				value, calcErr := multiplyForReport(price, position.Quantity)
				if calcErr != nil {
					return calcErr
				}
				marketValue, calcErr = addForReport(marketValue, value)
				if calcErr != nil {
					return calcErr
				}
			}
		}
		equity, calcErr := addForReport(portfolio.Cash, marketValue)
		if calcErr != nil {
			return calcErr
		}
		points = append(points, paperanalytics.EquityPoint{
			Timestamp: batch.AvailableAt, EquityPaise: int64(equity), CashPaise: int64(portfolio.Cash),
		})
		if err := portfolio.CheckRisk(latestMarks); err != nil {
			portfolio.StopEmergency()
			return fmt.Errorf("centralized risk stop: %w", err)
		}
		return nil
	}
	pipeline, runErr := simulation.RunCausal(ctx, cfg.Simulation, cfg.Resolver, trackingHandler)
	report := Report{Dataset: cfg.Dataset, Status: pipeline.Status, Pipeline: pipeline, Portfolio: portfolio,
		Marks: map[string]papertrading.Money{}, EmergencyStopped: portfolio.EmergencyStopped}
	if runErr != nil {
		if portfolio.EmergencyStopped {
			report.Status = "RISK_STOPPED"
		}
		for key, position := range portfolio.Positions {
			if mark, ok := latestMarks[key]; ok {
				value, calcErr := multiplyForReport(mark, position.Quantity)
				if calcErr != nil {
					return report, calcErr
				}
				report.Marks[key] = mark
				report.EndingMarketValue, calcErr = addForReport(report.EndingMarketValue, value)
				if calcErr != nil {
					return report, calcErr
				}
				report.OpenPositions++
			}
		}
		report.UnrealisedPnL, err = portfolio.UnrealisedPnL(report.Marks)
		if err != nil {
			return report, err
		}
		report.EndingEquity, err = addForReport(portfolio.Cash, report.EndingMarketValue)
		if err != nil {
			return report, err
		}
		report.Analytics = paperanalytics.Calculate(int64(cfg.Portfolio.StartingCash), int64(report.EndingEquity), completedTradeCount(portfolio.Fills), points)
		for _, order := range portfolio.Orders {
			switch order.Status {
			case papertrading.OrderPending:
				report.PendingOrders++
			case papertrading.OrderRejected:
				report.RejectedOrders++
			}
		}
		return report, runErr
	}

	// Use the last observed close per resolved equity as a conservative
	// end-of-data mark. Instruments without an observed close are not marked.
	normalized, err := marketdata.NormalizeCandles(cfg.Simulation.Candles, marketdata.TimestampAtStart, cfg.Simulation.Audit.Location)
	if err != nil {
		return report, fmt.Errorf("normalise candles for valuation: %w", err)
	}
	latest := make(map[string]marketdata.Candle, len(normalized))
	for _, candle := range normalized {
		in, findErr := cfg.Simulation.Master.FindByProviderSymbol(cfg.Simulation.Provider, candle.Instrument)
		if findErr != nil {
			return report, findErr
		}
		if in.Type != instruments.TypeEquity {
			continue
		}
		key := papertrading.InstrumentKey(in)
		prior, ok := latest[key]
		if !ok || candle.Timestamp.After(prior.Timestamp) {
			latest[key] = candle
		}
	}
	for key, pos := range portfolio.Positions {
		candle, ok := latest[key]
		if !ok {
			continue
		}
		mark, parseErr := papertrading.ParseMoney(fmt.Sprintf("%.2f", candle.Close))
		if parseErr != nil {
			return report, fmt.Errorf("convert closing mark for %s: %w", pos.Instrument.TradingSymbol, parseErr)
		}
		report.Marks[key] = mark
		value, calcErr := multiplyForReport(mark, pos.Quantity)
		if calcErr != nil {
			return report, calcErr
		}
		report.EndingMarketValue, calcErr = addForReport(report.EndingMarketValue, value)
		if calcErr != nil {
			return report, calcErr
		}
		report.OpenPositions++
	}
	report.UnrealisedPnL, err = portfolio.UnrealisedPnL(report.Marks)
	if err != nil {
		return report, fmt.Errorf("calculate unrealised P&L: %w", err)
	}
	report.EndingEquity, err = addForReport(portfolio.Cash, report.EndingMarketValue)
	if err != nil {
		return report, fmt.Errorf("calculate ending equity: %w", err)
	}
	report.EmergencyStopped = portfolio.EmergencyStopped
	report.Analytics = paperanalytics.Calculate(
		int64(cfg.Portfolio.StartingCash),
		int64(report.EndingEquity),
		len(portfolio.Fills),
		points,
	)
	for _, order := range portfolio.Orders {
		switch order.Status {
		case papertrading.OrderPending:
			report.PendingOrders++
		case papertrading.OrderRejected:
			report.RejectedOrders++
		}
	}
	report.Status = "COMPLETED"
	return report, nil
}

func completedTradeCount(fills []papertrading.Fill) int {
	count := 0
	for _, fill := range fills {
		if fill.Side == papertrading.Sell {
			count++
		}
	}
	return count
}

func multiplyForReport(value papertrading.Money, quantity int64) (papertrading.Money, error) {
	v := new(big.Int).Mul(big.NewInt(int64(value)), big.NewInt(quantity))
	if !v.IsInt64() {
		return 0, errors.New("portfolio valuation overflows money representation")
	}
	return papertrading.Money(v.Int64()), nil
}

func addForReport(a, b papertrading.Money) (papertrading.Money, error) {
	if (b > 0 && a > papertrading.Money(math.MaxInt64)-b) ||
		(b < 0 && a < papertrading.Money(math.MinInt64)-b) {
		return 0, errors.New("portfolio valuation overflows money representation")
	}
	return a + b, nil
}
