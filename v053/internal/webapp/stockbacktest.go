package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papersimulation"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/simulation"
	"trading-gate-offline-data-proof/internal/stockstrategy"
	"trading-gate-offline-data-proof/internal/strategy"
)

type StockBacktestRequest struct {
	Dataset          string   `json:"dataset"`
	Provider         string   `json:"provider"`
	Dates            []string `json:"dates"`
	DailyDataset     string   `json:"daily_dataset"`
	WeeklyDataset    string   `json:"weekly_dataset"`
	MonthlyDataset   string   `json:"monthly_dataset"`
	From             string   `json:"from"`
	To               string   `json:"to"`
	Cash             string   `json:"cash"`
	Quantity         int64    `json:"quantity"`
	MaxOrder         string   `json:"max_order_value"`
	MaxPosition      string   `json:"max_position_value"`
	MaxGrossExposure string   `json:"max_gross_exposure"`
	MaxDailyLoss     string   `json:"max_daily_loss"`
}

type StockBacktestResponse struct {
	Report papersimulation.MultiSessionReport `json:"report"`
	Error  string                             `json:"error,omitempty"`
	Note   string                             `json:"note"`
}

func (s *Server) stockBacktest(w http.ResponseWriter, r *http.Request) {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, errors.New("request body is required"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req StockBacktestRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request: %w", err))
		return
	}
	report, err := s.runStockBacktest(r.Context(), req)
	response := StockBacktestResponse{Report: report, Note: "Causal 15:10 IST stock rules, cash equities only, long-only paper accounting. The 15:10 snapshot is the completed 15:09-15:10 one-minute candle; entries/exits fill at a later eligible candle open. Results are historical simulation, not a performance guarantee."}
	if err != nil {
		response.Error = err.Error()
		status := http.StatusUnprocessableEntity
		if report.Status == "" {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, response)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) runStockBacktest(ctx context.Context, req StockBacktestRequest) (papersimulation.MultiSessionReport, error) {
	if !safeCSVName(req.Dataset) || !safeCSVName(req.DailyDataset) || !safeCSVName(req.WeeklyDataset) || !safeCSVName(req.MonthlyDataset) {
		return papersimulation.MultiSessionReport{}, errors.New("all datasets must be CSV filenames inside testdata")
	}
	if strings.TrimSpace(req.Provider) == "" {
		return papersimulation.MultiSessionReport{}, errors.New("provider is required")
	}
	if len(req.Dates) == 0 || len(req.Dates) > 100 {
		return papersimulation.MultiSessionReport{}, errors.New("provide between 1 and 100 session dates")
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return papersimulation.MultiSessionReport{}, err
	}
	master, err := instruments.LoadCSV(filepath.Join(s.root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		return papersimulation.MultiSessionReport{}, err
	}

	load := func(name string) ([]marketdata.Candle, marketdata.Report, error) {
		path, err := resolveTestdataCSV(s.root, name)
		if err != nil {
			return nil, marketdata.Report{}, err
		}
		return marketdata.ReadCSVWithOptions(path, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	}
	candles, source, err := load(req.Dataset)
	if err != nil {
		return papersimulation.MultiSessionReport{}, fmt.Errorf("read intraday dataset: %w", err)
	}
	daily, _, err := load(req.DailyDataset)
	if err != nil {
		return papersimulation.MultiSessionReport{}, fmt.Errorf("read daily history: %w", err)
	}
	weekly, _, err := load(req.WeeklyDataset)
	if err != nil {
		return papersimulation.MultiSessionReport{}, fmt.Errorf("read weekly history: %w", err)
	}
	monthly, _, err := load(req.MonthlyDataset)
	if err != nil {
		return papersimulation.MultiSessionReport{}, fmt.Errorf("read monthly history: %w", err)
	}

	history := make(map[string]stockstrategy.History)
	for _, bar := range daily {
		h := history[strings.ToUpper(bar.Instrument)]
		h.Daily = append(h.Daily, bar)
		history[strings.ToUpper(bar.Instrument)] = h
	}
	for _, bar := range weekly {
		h := history[strings.ToUpper(bar.Instrument)]
		h.Weekly = append(h.Weekly, bar)
		history[strings.ToUpper(bar.Instrument)] = h
	}
	for _, bar := range monthly {
		h := history[strings.ToUpper(bar.Instrument)]
		h.Monthly = append(h.Monthly, bar)
		history[strings.ToUpper(bar.Instrument)] = h
	}

	dates := make([]time.Time, 0, len(req.Dates))
	seenDates := make(map[string]bool)
	for _, raw := range req.Dates {
		date, err := time.ParseInLocation("2006-01-02", raw, loc)
		if err != nil {
			return papersimulation.MultiSessionReport{}, fmt.Errorf("invalid session date %q: %w", raw, err)
		}
		key := date.Format("2006-01-02")
		if seenDates[key] {
			return papersimulation.MultiSessionReport{}, fmt.Errorf("duplicate session date %s", key)
		}
		seenDates[key] = true
		dates = append(dates, date)
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })
	from, to := defaultString(req.From, "09:15"), defaultString(req.To, "15:30")
	fromClock, err := time.Parse("15:04", from)
	if err != nil {
		return papersimulation.MultiSessionReport{}, fmt.Errorf("invalid window start: %w", err)
	}
	toClock, err := time.Parse("15:04", to)
	if err != nil {
		return papersimulation.MultiSessionReport{}, fmt.Errorf("invalid window end: %w", err)
	}
	if !toClock.After(fromClock) {
		return papersimulation.MultiSessionReport{}, errors.New("window end must be after window start")
	}
	selectedDates := make(map[string]bool, len(dates))
	for _, date := range dates {
		selectedDates[date.Format("2006-01-02")] = true
	}
	universe := make(map[string]bool)
	for _, candle := range candles {
		local := candle.Timestamp.In(loc)
		key := local.Format("2006-01-02")
		if !selectedDates[key] || !strings.EqualFold(candle.Interval, "1m") {
			continue
		}
		clock := local.Hour()*60 + local.Minute()
		if clock < fromClock.Hour()*60+fromClock.Minute() || clock >= toClock.Hour()*60+toClock.Minute() {
			continue
		}
		instrument, resolveErr := master.FindByProviderSymbol(req.Provider, candle.Instrument)
		if resolveErr != nil {
			return papersimulation.MultiSessionReport{}, resolveErr
		}
		if instrument.Type != instruments.TypeEquity {
			return papersimulation.MultiSessionReport{}, fmt.Errorf("stock backtest rejects non-cash-equity instrument %s", candle.Instrument)
		}
		universe[instrument.TradingSymbol] = true
	}
	if len(universe) == 0 {
		return papersimulation.MultiSessionReport{}, errors.New("no selected-date 1-minute cash-equity candles in the requested window")
	}
	expected := make([]datasetaudit.SeriesKey, 0, len(universe))
	for symbol := range universe {
		expected = append(expected, datasetaudit.SeriesKey{Instrument: symbol, Interval: "1m"})
	}
	sort.Slice(expected, func(i, j int) bool { return expected[i].Instrument < expected[j].Instrument })
	sessions := make([]papersimulation.SessionConfig, 0, len(dates))
	for _, date := range dates {
		rows := make([]marketdata.Candle, 0)
		for _, candle := range candles {
			local := candle.Timestamp.In(loc)
			y, m, d := local.Date()
			yy, mm, dd := date.Date()
			clock := local.Hour()*60 + local.Minute()
			if y != yy || m != mm || d != dd || !strings.EqualFold(candle.Interval, "1m") || clock < fromClock.Hour()*60+fromClock.Minute() || clock >= toClock.Hour()*60+toClock.Minute() {
				continue
			}
			rows = append(rows, candle)
		}
		if len(rows) == 0 {
			return papersimulation.MultiSessionReport{}, fmt.Errorf("no 1-minute cash-equity candles found for %s", date.Format("2006-01-02"))
		}
		sessions = append(sessions, papersimulation.SessionConfig{Simulation: simulation.Config{Provider: req.Provider, Master: master, Candles: rows, SourceReport: source,
			Audit: datasetaudit.Config{Provider: req.Provider, SessionDate: date, WindowStart: from, WindowEnd: to, Location: loc, ExpectedSeries: expected}}, Resolver: replay.FixedIntradayAvailabilityResolver{}})
	}
	cash, err := papertrading.ParseMoney(defaultString(req.Cash, "100000"))
	if err != nil {
		return papersimulation.MultiSessionReport{}, fmt.Errorf("starting cash: %w", err)
	}
	parseLimit := func(v string) (papertrading.Money, error) { return papertrading.ParseMoney(defaultString(v, "0")) }
	maxOrder, err := parseLimit(req.MaxOrder)
	if err != nil {
		return papersimulation.MultiSessionReport{}, err
	}
	maxPosition, err := parseLimit(req.MaxPosition)
	if err != nil {
		return papersimulation.MultiSessionReport{}, err
	}
	maxGross, err := parseLimit(req.MaxGrossExposure)
	if err != nil {
		return papersimulation.MultiSessionReport{}, err
	}
	maxDaily, err := parseLimit(req.MaxDailyLoss)
	if err != nil {
		return papersimulation.MultiSessionReport{}, err
	}
	if req.Quantity <= 0 {
		return papersimulation.MultiSessionReport{}, errors.New("entry quantity must be positive")
	}

	report, runErr := papersimulation.RunSessionsWithFactory(ctx, sessions, papertrading.Config{StartingCash: cash, Risk: papertrading.RiskLimits{MaxOrderValue: maxOrder, MaxPositionValue: maxPosition, MaxGrossExposure: maxGross, MaxDailyLoss: maxDaily}}, func(portfolio *papertrading.Portfolio) (strategy.BatchStrategy, error) {
		return stockstrategy.New(stockstrategy.Config{Master: master, Provider: req.Provider, Location: loc, HistoryBySymbol: history, IsPositionOpen: stockstrategy.PortfolioPositionLookup(portfolio)})
	}, req.Quantity)
	if report.Portfolio != nil {
		if saveErr := papersimulation.SaveMultiSessionReportAt(filepath.Join(s.root, "output", "paper-runs", fmt.Sprintf("stock-backtest-%s.json", time.Now().In(loc).Format("20060102-150405"))), report); saveErr != nil {
			return report, fmt.Errorf("persist stock backtest report: %w", saveErr)
		}
	}
	return report, runErr
}
