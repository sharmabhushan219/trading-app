package researchpipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papersimulation"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/researchapproval"
	"trading-gate-offline-data-proof/internal/simulation"
	"trading-gate-offline-data-proof/internal/stockstrategy"
	"trading-gate-offline-data-proof/internal/strategy"
)

// StockPaperConfig is an explicit, file-backed configuration for the
// historical cash-equity strategy. All paths are local read-only inputs.
type StockPaperConfig struct {
	Provider             string
	InstrumentMasterPath string
	DailyHistoryPath     string
	WeeklyHistoryPath    string
	MonthlyHistoryPath   string
	Symbols              []string
	SessionDate          time.Time
	WindowStart          string
	WindowEnd            string
	StartingCash         papertrading.Money
	Risk                 papertrading.RiskLimits
	EntryQuantity        int64
}

type InputFingerprints struct {
	InstrumentMaster string `json:"instrument_master_sha256"`
	DailyHistory     string `json:"daily_history_sha256"`
	WeeklyHistory    string `json:"weekly_history_sha256"`
	MonthlyHistory   string `json:"monthly_history_sha256"`
}

type StockPaperEvaluation struct {
	Mode                 string                 `json:"mode"`
	Strategy             string                 `json:"strategy"`
	StrategyConfigSHA256 string                 `json:"strategy_config_sha256"`
	InputFingerprints    InputFingerprints      `json:"input_fingerprints"`
	Symbols              []string               `json:"symbols"`
	SessionDate          string                 `json:"session_date"`
	WindowStart          string                 `json:"window_start_inclusive"`
	WindowEnd            string                 `json:"window_end_exclusive"`
	CausalAvailability   string                 `json:"causal_availability"`
	FillPolicy           string                 `json:"fill_policy"`
	ValidationStatus     string                 `json:"validation_status"`
	PaperSimulation      papersimulation.Report `json:"paper_simulation"`
}

// NewStockPaperEvaluator builds the real stockstrategy -> causal replay ->
// paper portfolio path. Its inputs are fingerprinted and loaded before the
// evaluator is exposed; the approved dataset itself is still re-verified by
// NewPaperEvaluator immediately before any candle read.
func NewStockPaperEvaluator(cfg StockPaperConfig) (Evaluator, error) {
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	if cfg.Provider == "" {
		return nil, errors.New("provider is required")
	}
	if cfg.SessionDate.IsZero() {
		return nil, errors.New("session date is required")
	}
	if cfg.WindowStart == "" || cfg.WindowEnd == "" {
		return nil, errors.New("audit window start and end are required")
	}
	if cfg.StartingCash <= 0 {
		return nil, errors.New("starting paper cash must be positive")
	}
	if cfg.Risk.MaxOrderValue <= 0 || cfg.Risk.MaxPositionValue <= 0 || cfg.Risk.MaxGrossExposure <= 0 || cfg.Risk.MaxDailyLoss <= 0 {
		return nil, errors.New("all four positive paper risk limits are required")
	}
	if cfg.EntryQuantity <= 0 {
		return nil, errors.New("entry quantity must be positive")
	}
	if len(cfg.Symbols) == 0 {
		return nil, errors.New("at least one cash-equity symbol is required")
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return nil, fmt.Errorf("load exchange timezone: %w", err)
	}
	cfg.SessionDate = cfg.SessionDate.In(loc)
	cfg.Symbols = normalizeSymbols(cfg.Symbols)
	if len(cfg.Symbols) == 0 {
		return nil, errors.New("symbols must not be empty")
	}

	paths := []string{cfg.InstrumentMasterPath, cfg.DailyHistoryPath, cfg.WeeklyHistoryPath, cfg.MonthlyHistoryPath}
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			return nil, errors.New("instrument master and daily/weekly/monthly history paths are required")
		}
	}
	fingerprints := InputFingerprints{}
	values := make([]string, len(paths))
	for i, path := range paths {
		values[i], err = sha256File(path)
		if err != nil {
			return nil, fmt.Errorf("fingerprint strategy input %q: %w", path, err)
		}
	}
	fingerprints = InputFingerprints{InstrumentMaster: values[0], DailyHistory: values[1], WeeklyHistory: values[2], MonthlyHistory: values[3]}

	master, err := instruments.LoadCSV(cfg.InstrumentMasterPath, loc)
	if err != nil {
		return nil, fmt.Errorf("load instrument master: %w", err)
	}
	history := make(map[string]stockstrategy.History, len(cfg.Symbols))
	loadHistory := func(path, interval string) (map[string][]marketdata.Candle, error) {
		rows, report, readErr := marketdata.ReadCSVWithOptions(path, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
		if readErr != nil {
			return nil, readErr
		}
		if len(report.Issues) != 0 || report.DuplicateCandles != 0 {
			return nil, fmt.Errorf("history file %s contains issues or duplicate candles", path)
		}
		out := make(map[string][]marketdata.Candle)
		for _, row := range rows {
			if !strings.EqualFold(row.Interval, interval) {
				return nil, fmt.Errorf("history file %s contains interval %q; expected %s", path, row.Interval, interval)
			}
			symbol := strings.ToUpper(strings.TrimSpace(row.Instrument))
			out[symbol] = append(out[symbol], row)
		}
		return out, nil
	}
	daily, err := loadHistory(cfg.DailyHistoryPath, "1d")
	if err != nil {
		return nil, fmt.Errorf("load daily history: %w", err)
	}
	weekly, err := loadHistory(cfg.WeeklyHistoryPath, "1w")
	if err != nil {
		return nil, fmt.Errorf("load weekly history: %w", err)
	}
	monthly, err := loadHistory(cfg.MonthlyHistoryPath, "1mo")
	if err != nil {
		return nil, fmt.Errorf("load monthly history: %w", err)
	}
	for i, path := range paths {
		current, hashErr := sha256File(path)
		if hashErr != nil {
			return nil, fmt.Errorf("recheck strategy input %q: %w", path, hashErr)
		}
		if current != values[i] {
			return nil, fmt.Errorf("strategy input %q changed while configuration was loading", path)
		}
	}
	for _, symbol := range cfg.Symbols {
		instrument, findErr := master.FindByProviderSymbol(cfg.Provider, symbol)
		if findErr != nil {
			return nil, fmt.Errorf("resolve configured symbol %s: %w", symbol, findErr)
		}
		if instrument.Type != instruments.TypeEquity {
			return nil, fmt.Errorf("configured target %s is not a cash equity", symbol)
		}
		if len(daily[symbol]) == 0 || len(weekly[symbol]) == 0 || len(monthly[symbol]) == 0 {
			return nil, fmt.Errorf("daily, weekly, and monthly history are all required for %s", symbol)
		}
		history[symbol] = stockstrategy.History{Daily: daily[symbol], Weekly: weekly[symbol], Monthly: monthly[symbol]}
	}

	configMaterial := struct {
		Provider      string                  `json:"provider"`
		Symbols       []string                `json:"symbols"`
		SessionDate   string                  `json:"session_date"`
		WindowStart   string                  `json:"window_start"`
		WindowEnd     string                  `json:"window_end"`
		StartingCash  int64                   `json:"starting_cash_paise"`
		EntryQuantity int64                   `json:"entry_quantity"`
		RiskLimits    papertrading.RiskLimits `json:"risk_limits_paise"`
		Inputs        InputFingerprints       `json:"inputs"`
	}{cfg.Provider, cfg.Symbols, cfg.SessionDate.Format("2006-01-02"), cfg.WindowStart, cfg.WindowEnd, int64(cfg.StartingCash), cfg.EntryQuantity, cfg.Risk, fingerprints}
	encoded, err := json.Marshal(configMaterial)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(encoded)
	configHash := hex.EncodeToString(digest[:])

	baseEvaluator, err := NewPaperEvaluator(func(decision researchapproval.DatasetDecision, candles []marketdata.Candle, source marketdata.Report) (papersimulation.Config, error) {
		return buildStockPaperConfig(cfg, master, history, loc, decision, candles, source)
	})
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, decision researchapproval.DatasetDecision) (json.RawMessage, error) {
		raw, evalErr := baseEvaluator(ctx, decision)
		if evalErr != nil {
			return nil, evalErr
		}
		var paperReport papersimulation.Report
		if err := json.Unmarshal(raw, &paperReport); err != nil {
			return nil, fmt.Errorf("decode paper simulation report: %w", err)
		}
		result := StockPaperEvaluation{Mode: "OFFLINE_HISTORICAL_PAPER_SIMULATION", Strategy: "stock-ath-breakout-1510", StrategyConfigSHA256: configHash,
			InputFingerprints: fingerprints, Symbols: append([]string(nil), cfg.Symbols...), SessionDate: cfg.SessionDate.Format("2006-01-02"),
			WindowStart: cfg.WindowStart, WindowEnd: cfg.WindowEnd,
			CausalAvailability: "1-minute candles become visible only at candle start + 1 minute", FillPolicy: "next eligible candle open; never the signal candle",
			ValidationStatus: "NOT_ESTABLISHED", PaperSimulation: paperReport}
		encoded, err := json.Marshal(result)
		return encoded, err
	}, nil
}

func buildStockPaperConfig(cfg StockPaperConfig, master *instruments.Master, history map[string]stockstrategy.History, loc *time.Location, decision researchapproval.DatasetDecision, candles []marketdata.Candle, source marketdata.Report) (papersimulation.Config, error) {
	expected := make([]datasetaudit.SeriesKey, 0, len(cfg.Symbols))
	for _, symbol := range cfg.Symbols {
		expected = append(expected, datasetaudit.SeriesKey{Instrument: symbol, Interval: "1m"})
	}
	return papersimulation.Config{
		Simulation: simulation.Config{Provider: cfg.Provider, Master: master, Candles: candles, SourceReport: source,
			Audit: datasetaudit.Config{Provider: cfg.Provider, SessionDate: cfg.SessionDate, WindowStart: cfg.WindowStart, WindowEnd: cfg.WindowEnd, Location: loc, ExpectedSeries: expected}},
		Resolver:  replay.FixedIntradayAvailabilityResolver{},
		Portfolio: papertrading.Config{StartingCash: cfg.StartingCash, Risk: cfg.Risk}, EntryQuantity: cfg.EntryQuantity,
		StrategyFactory: func(portfolio *papertrading.Portfolio) (strategy.BatchStrategy, error) {
			return stockstrategy.New(stockstrategy.Config{Master: master, Provider: cfg.Provider, Location: loc, HistoryBySymbol: history, IsPositionOpen: stockstrategy.PortfolioPositionLookup(portfolio)})
		},
		Dataset: &papersimulation.DatasetProvenance{DatasetID: decision.DatasetID, DatasetSHA256: decision.DatasetSHA256, DatasetPath: decision.DatasetPath},
	}, nil
}

func normalizeSymbols(symbols []string) []string {
	set := make(map[string]struct{}, len(symbols))
	for _, symbol := range symbols {
		symbol = strings.ToUpper(strings.TrimSpace(symbol))
		if symbol != "" {
			set[symbol] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for symbol := range set {
		out = append(out, symbol)
	}
	sort.Strings(out)
	return out
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
