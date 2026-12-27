package researchpipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/datasetprovenance"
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

type MultiSessionStockEvaluation struct {
	EvidenceSchemaVersion int                                `json:"evidence_schema_version"`
	CodeVersion           string                             `json:"code_version"`
	AttributionScope      string                             `json:"attribution_scope"`
	Mode                  string                             `json:"mode"`
	Strategy              string                             `json:"strategy"`
	StrategyConfigSHA256  string                             `json:"strategy_config_sha256"`
	InputFingerprints     InputFingerprints                  `json:"input_fingerprints"`
	Symbols               []string                           `json:"symbols"`
	SessionDates          []string                           `json:"session_dates"`
	SessionCount          int                                `json:"session_count"`
	CausalAvailability    string                             `json:"causal_availability"`
	FillPolicy            string                             `json:"fill_policy"`
	StatePolicy           string                             `json:"state_policy"`
	ValidationStatus      string                             `json:"validation_status"`
	Dataset               papersimulation.DatasetProvenance  `json:"dataset_provenance"`
	PaperSimulation       papersimulation.MultiSessionReport `json:"paper_simulation"`
}

// NewStockMultiSessionEvaluator creates one persistent stock strategy and
// portfolio across a strictly ordered set of independently audited sessions.
// It is invoked only after research approval and re-verifies the dataset before
// loading any intraday rows.
func NewStockMultiSessionEvaluator(cfg StockPaperConfig, sessionDates []time.Time) (Evaluator, error) {
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	if cfg.Provider == "" || len(sessionDates) == 0 {
		return nil, errors.New("provider and at least one session date are required")
	}
	if cfg.StartingCash <= 0 || cfg.EntryQuantity <= 0 {
		return nil, errors.New("positive starting paper cash and entry quantity are required")
	}
	if cfg.Risk.MaxOrderValue <= 0 || cfg.Risk.MaxPositionValue <= 0 || cfg.Risk.MaxGrossExposure <= 0 || cfg.Risk.MaxDailyLoss <= 0 {
		return nil, errors.New("all four positive paper risk limits are required")
	}
	paths := []string{cfg.InstrumentMasterPath, cfg.DailyHistoryPath, cfg.WeeklyHistoryPath, cfg.MonthlyHistoryPath}
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			return nil, errors.New("instrument master and daily/weekly/monthly history paths are required")
		}
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return nil, err
	}
	cfg.Symbols = normalizeSymbols(cfg.Symbols)
	if len(cfg.Symbols) == 0 {
		return nil, errors.New("at least one cash-equity symbol is required")
	}
	dates := make([]time.Time, len(sessionDates))
	for i, raw := range sessionDates {
		if raw.IsZero() {
			return nil, fmt.Errorf("session date %d is zero", i+1)
		}
		y, m, d := raw.In(loc).Date()
		dates[i] = time.Date(y, m, d, 0, 0, 0, 0, loc)
		if i > 0 && !dates[i].After(dates[i-1]) {
			return nil, errors.New("session dates must be unique and strictly chronological")
		}
	}
	if cfg.WindowStart == "" || cfg.WindowEnd == "" {
		return nil, errors.New("audit window start and end are required")
	}
	startClock, err := time.Parse("15:04", cfg.WindowStart)
	if err != nil {
		return nil, fmt.Errorf("invalid window start: %w", err)
	}
	endClock, err := time.Parse("15:04", cfg.WindowEnd)
	if err != nil {
		return nil, fmt.Errorf("invalid window end: %w", err)
	}
	if !endClock.After(startClock) {
		return nil, errors.New("window end must be after window start")
	}

	fingerprintValues := make([]string, len(paths))
	for i, p := range paths {
		fingerprintValues[i], err = sha256File(p)
		if err != nil {
			return nil, fmt.Errorf("fingerprint %s: %w", p, err)
		}
	}
	fingerprints := InputFingerprints{InstrumentMaster: fingerprintValues[0], DailyHistory: fingerprintValues[1], WeeklyHistory: fingerprintValues[2], MonthlyHistory: fingerprintValues[3]}
	master, err := instruments.LoadCSV(cfg.InstrumentMasterPath, loc)
	if err != nil {
		return nil, fmt.Errorf("load instrument master: %w", err)
	}
	loadHistory := func(path, interval string) (map[string][]marketdata.Candle, error) {
		rows, report, e := marketdata.ReadCSVWithOptions(path, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
		if e != nil {
			return nil, e
		}
		if len(report.Issues) > 0 || report.DuplicateCandles > 0 {
			return nil, fmt.Errorf("%s has issues or duplicate candles", path)
		}
		out := map[string][]marketdata.Candle{}
		for _, r := range rows {
			if !strings.EqualFold(r.Interval, interval) {
				return nil, fmt.Errorf("%s contains interval %q; expected %s", path, r.Interval, interval)
			}
			key := strings.ToUpper(strings.TrimSpace(r.Instrument))
			out[key] = append(out[key], r)
		}
		return out, nil
	}
	daily, err := loadHistory(cfg.DailyHistoryPath, "1d")
	if err != nil {
		return nil, fmt.Errorf("daily history: %w", err)
	}
	weekly, err := loadHistory(cfg.WeeklyHistoryPath, "1w")
	if err != nil {
		return nil, fmt.Errorf("weekly history: %w", err)
	}
	monthly, err := loadHistory(cfg.MonthlyHistoryPath, "1mo")
	if err != nil {
		return nil, fmt.Errorf("monthly history: %w", err)
	}
	history := make(map[string]stockstrategy.History, len(cfg.Symbols))
	for _, sym := range cfg.Symbols {
		in, e := master.FindByProviderSymbol(cfg.Provider, sym)
		if e != nil {
			return nil, e
		}
		if in.Type != instruments.TypeEquity {
			return nil, fmt.Errorf("configured target %s is not a cash equity", sym)
		}
		if len(daily[sym]) == 0 || len(weekly[sym]) == 0 || len(monthly[sym]) == 0 {
			return nil, fmt.Errorf("daily, weekly, and monthly history are all required for %s", sym)
		}
		history[sym] = stockstrategy.History{Daily: daily[sym], Weekly: weekly[sym], Monthly: monthly[sym]}
	}
	for i, p := range paths {
		now, e := sha256File(p)
		if e != nil {
			return nil, e
		}
		if now != fingerprintValues[i] {
			return nil, fmt.Errorf("strategy input %s changed while loading", p)
		}
	}
	dateStrings := make([]string, len(dates))
	for i, d := range dates {
		dateStrings[i] = d.Format("2006-01-02")
	}
	configMaterial := struct {
		Provider   string   `json:"provider"`
		Symbols    []string `json:"symbols"`
		Dates      []string `json:"session_dates"`
		Start, End string
		Cash       int64
		Qty        int64
		Risk       papertrading.RiskLimits
		Inputs     InputFingerprints
	}{cfg.Provider, cfg.Symbols, dateStrings, cfg.WindowStart, cfg.WindowEnd, int64(cfg.StartingCash), cfg.EntryQuantity, cfg.Risk, fingerprints}
	encoded, _ := json.Marshal(configMaterial)
	digest := sha256.Sum256(encoded)
	configHash := hex.EncodeToString(digest[:])

	return func(ctx context.Context, decision researchapproval.DatasetDecision) (json.RawMessage, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if decision.Status != researchapproval.StatusApproved {
			return nil, errors.New("multi-session evaluator refuses a dataset that is not approved")
		}
		verified, e := datasetprovenance.Verify(decision.DatasetPath, "")
		if e != nil {
			return nil, fmt.Errorf("re-verify approved dataset: %w", e)
		}
		if verified.Integrity != "PASS" || verified.DatasetID != decision.DatasetID || verified.DatasetSHA256 != decision.DatasetSHA256 {
			return nil, errors.New("dataset identity or integrity changed after approval; evaluation refused")
		}
		rows, source, e := marketdata.ReadCSVWithOptions(filepath.Join(decision.DatasetPath, "candles.csv"), marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
		if e != nil {
			return nil, e
		}
		if len(source.Issues) > 0 || source.DuplicateCandles > 0 || len(rows) == 0 {
			return nil, errors.New("approved intraday dataset has issues, duplicates, or no rows")
		}
		wanted := make(map[string]bool, len(dates))
		for _, d := range dates {
			wanted[d.Format("2006-01-02")] = true
		}
		byDate := make(map[string][]marketdata.Candle, len(dates))
		universe := make(map[string]bool)
		for _, r := range rows {
			if !strings.EqualFold(r.Interval, "1m") {
				continue
			}
			local := r.Timestamp.In(loc)
			key := local.Format("2006-01-02")
			if !wanted[key] {
				continue
			}
			clock := local.Hour()*60 + local.Minute()
			if clock < startClock.Hour()*60+startClock.Minute() || clock >= endClock.Hour()*60+endClock.Minute() {
				continue
			}
			in, findErr := master.FindByProviderSymbol(cfg.Provider, r.Instrument)
			if findErr != nil {
				return nil, findErr
			}
			if in.Type != instruments.TypeEquity {
				return nil, fmt.Errorf("multi-session research rejects non-cash-equity %s", r.Instrument)
			}
			byDate[key] = append(byDate[key], r)
			universe[in.TradingSymbol] = true
		}
		if len(universe) == 0 {
			return nil, errors.New("no configured-session 1-minute cash-equity candles found in requested window")
		}
		for _, sym := range cfg.Symbols {
			if !universe[sym] {
				return nil, fmt.Errorf("configured symbol %s has no selected-session candles", sym)
			}
		}
		expected := make([]datasetaudit.SeriesKey, 0, len(cfg.Symbols))
		for _, sym := range cfg.Symbols {
			expected = append(expected, datasetaudit.SeriesKey{Instrument: sym, Interval: "1m"})
		}
		sessions := make([]papersimulation.SessionConfig, 0, len(dates))
		for _, date := range dates {
			key := date.Format("2006-01-02")
			sessionRows := byDate[key]
			if len(sessionRows) == 0 {
				return nil, fmt.Errorf("no candles for configured session %s", key)
			}
			sort.Slice(sessionRows, func(i, j int) bool { return sessionRows[i].Timestamp.Before(sessionRows[j].Timestamp) })
			sessions = append(sessions, papersimulation.SessionConfig{Simulation: simulation.Config{Provider: cfg.Provider, Master: master, Candles: sessionRows, SourceReport: source, Audit: datasetaudit.Config{Provider: cfg.Provider, SessionDate: date, WindowStart: cfg.WindowStart, WindowEnd: cfg.WindowEnd, Location: loc, ExpectedSeries: expected}}, Resolver: replay.FixedIntradayAvailabilityResolver{}})
		}
		paperReport, runErr := papersimulation.RunSessionsWithFactory(ctx, sessions, papertrading.Config{StartingCash: cfg.StartingCash, Risk: cfg.Risk}, func(portfolio *papertrading.Portfolio) (strategy.BatchStrategy, error) {
			return stockstrategy.New(stockstrategy.Config{Master: master, Provider: cfg.Provider, Location: loc, HistoryBySymbol: history, IsPositionOpen: stockstrategy.PortfolioPositionLookup(portfolio)})
		}, cfg.EntryQuantity)
		if runErr != nil {
			return nil, fmt.Errorf("multi-session causal paper simulation: %w", runErr)
		}
		result := MultiSessionStockEvaluation{EvidenceSchemaVersion: 1, CodeVersion: "0.50", AttributionScope: "session-level candidate, order, fill, ledger, risk-event, cash and marked-equity evidence; metrics are descriptive and not predictive", Mode: "OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION", Strategy: "stock-ath-breakout-1510", StrategyConfigSHA256: configHash, InputFingerprints: fingerprints, Symbols: append([]string(nil), cfg.Symbols...), SessionDates: dateStrings, SessionCount: len(dates), CausalAvailability: "each 1-minute candle becomes visible only after its interval completes", FillPolicy: "next eligible candle open; never the signal candle", StatePolicy: "one strategy instance and paper portfolio persist across chronological sessions; daily risk baseline resets at each session boundary", ValidationStatus: "NOT_ESTABLISHED", Dataset: papersimulation.DatasetProvenance{DatasetID: verified.DatasetID, DatasetSHA256: verified.DatasetSHA256, DatasetPath: decision.DatasetPath}, PaperSimulation: paperReport}
		out, e := json.Marshal(result)
		return out, e
	}, nil
}
