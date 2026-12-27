// Package webapp exposes Trading Gate's offline research and paper-simulation
// capabilities through a local HTTP API and an embedded React/TypeScript browser UI.
package webapp

import (
	"context"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papersimulation"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/simulation"
	"trading-gate-offline-data-proof/internal/stockath"
	"trading-gate-offline-data-proof/internal/stockdecision"
	"trading-gate-offline-data-proof/internal/strategy"
)

//go:embed web/*
var webFiles embed.FS

type Server struct {
	root string
	mux  *http.ServeMux
}

type ConfigResponse struct {
	Mode                  string                   `json:"mode"`
	Datasets              []string                 `json:"datasets"`
	IntradayDatasets      []string                 `json:"intraday_datasets"`
	StockSnapshotDatasets []string                 `json:"stock_snapshot_datasets"`
	Instruments           []instruments.Instrument `json:"instruments"`
	Strategies            []string                 `json:"strategies"`
	Defaults              SimulationRequest        `json:"defaults"`
	StockDecisionDefaults StockDecisionRequest     `json:"stock_decision_defaults"`
}

type SimulationRequest struct {
	Dataset          string `json:"dataset"`
	Provider         string `json:"provider"`
	Symbol           string `json:"symbol"`
	Interval         string `json:"interval"`
	Date             string `json:"date"`
	From             string `json:"from"`
	To               string `json:"to"`
	Cash             string `json:"cash"`
	Quantity         int64  `json:"quantity"`
	MaxOrder         string `json:"max_order_value"`
	MaxPosition      string `json:"max_position_value"`
	MaxGrossExposure string `json:"max_gross_exposure"`
	MaxDailyLoss     string `json:"max_daily_loss"`
}

type SimulationResponse struct {
	Report papersimulation.Report `json:"report"`
	Error  string                 `json:"error,omitempty"`
}

type StockDecisionRequest struct {
	Provider        string  `json:"provider"`
	Exchange        string  `json:"exchange"`
	Segment         string  `json:"segment"`
	Instrument      string  `json:"instrument"`
	ObservedAt      string  `json:"observed_at"`
	CurrentPrice    float64 `json:"current_price"`
	PreviousDayHigh float64 `json:"previous_day_high"`
	PreviousDayLow  float64 `json:"previous_day_low"`
	PositionOpen    bool    `json:"position_open"`
	DailyDataset    string  `json:"daily_dataset"`
	WeeklyDataset   string  `json:"weekly_dataset"`
	MonthlyDataset  string  `json:"monthly_dataset"`
}

type StockDecisionResponse struct {
	Decision stockdecision.Decision `json:"decision"`
	ATH      *stockath.Result       `json:"ath,omitempty"`
	Note     string                 `json:"note"`
	Error    string                 `json:"error,omitempty"`
}

func New(projectRoot string) (*Server, error) {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve project root: %w", err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return nil, fmt.Errorf("project root must contain go.mod: %w", err)
	}
	s := &Server{root: root, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/config", s.config)
	s.mux.HandleFunc("GET /api/import/catalog", s.importCatalog)
	s.mux.HandleFunc("POST /api/import/candles/preview", s.previewCandleImport)
	s.mux.HandleFunc("POST /api/import/candles/publish", s.publishCandleImport)
	s.mux.HandleFunc("POST /api/import/instruments/preview", s.previewInstrumentImport)
	s.mux.HandleFunc("POST /api/import/instruments/publish", s.publishInstrumentImport)
	s.mux.HandleFunc("GET /api/quality/catalog", s.qualityCatalog)
	s.mux.HandleFunc("POST /api/quality/certify", s.certifyDatasetQuality)
	s.mux.HandleFunc("POST /api/simulate", s.simulate)
	s.mux.HandleFunc("POST /api/stock-decision", s.evaluateStockDecision)
	s.mux.HandleFunc("POST /api/stock-screener", s.stockScreener)
	s.mux.HandleFunc("POST /api/stock-backtest", s.stockBacktest)
	static, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, err
	}
	s.mux.Handle("/", http.FileServer(http.FS(static)))
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return withSecurityHeaders(s.mux)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodOptions {
			w.Header().Set("Allow", "GET, POST, OPTIONS")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/") && !sameLocalOrigin(r) {
			writeError(w, http.StatusForbidden, errors.New("cross-origin API requests are not allowed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameLocalOrigin rejects browser POSTs whose Origin does not match the
// request host. Requests without Origin remain supported for local CLI tools
// and tests; the server itself is separately restricted to loopback addresses.
func sameLocalOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User != nil || parsed.Scheme != "http" || parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

// decodeJSONRequest accepts exactly one JSON value and rejects unknown fields
// and trailing data. This prevents ambiguous request bodies from being
// partially accepted by API handlers.
func decodeJSONRequest(r *http.Request, destination any) error {
	if r == nil || r.Body == nil {
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request body must contain exactly one JSON value")
		}
		return fmt.Errorf("invalid trailing data after JSON value: %w", err)
	}
	return nil
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "mode": "OFFLINE_PAPER_ONLY",
		"broker_connected": false, "live_data": false,
		"broker_order_api_exposed": false,
	})
}

func (s *Server) config(w http.ResponseWriter, _ *http.Request) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	master, err := instruments.LoadCSV(filepath.Join(s.root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	all := master.Instruments()
	equities := make([]instruments.Instrument, 0, len(all))
	for _, in := range all {
		if in.Type == instruments.TypeEquity {
			equities = append(equities, in)
		}
	}
	files, err := filepath.Glob(filepath.Join(s.root, "testdata", "*.csv"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	datasets := make([]string, 0, len(files))
	intradayDatasets := make([]string, 0, len(files))
	for _, file := range files {
		// Expose only files that the candle CSV reader recognises. This keeps
		// the instrument master and unrelated CSV exports out of the selector.
		candles, source, readErr := marketdata.ReadCSVWithOptions(file, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
		if readErr == nil && source.RowsRead > 0 {
			name := filepath.Base(file)
			datasets = append(datasets, name)
			for _, candle := range candles {
				if strings.EqualFold(candle.Interval, "1m") {
					intradayDatasets = append(intradayDatasets, name)
					break
				}
			}
		}
	}
	snapshotFiles, _ := filepath.Glob(filepath.Join(s.root, "testdata", "stock_scan_*.csv"))
	snapshotDatasets := make([]string, 0, len(snapshotFiles))
	for _, file := range snapshotFiles {
		snapshotDatasets = append(snapshotDatasets, filepath.Base(file))
	}
	writeJSON(w, http.StatusOK, ConfigResponse{
		Mode: "OFFLINE_PAPER_ONLY", Datasets: datasets, IntradayDatasets: intradayDatasets, StockSnapshotDatasets: snapshotDatasets, Instruments: equities,
		Strategies: []string{"close-momentum-demo", "stock-ath-breakout-1510"},
		Defaults:   SimulationRequest{Dataset: "paper_equity_fixture.csv", Provider: "fixture", Symbol: "RELIANCE", Interval: "1m", Date: "2026-12-18", From: "09:15", To: "09:20", Cash: "100000", Quantity: 1, MaxOrder: "0", MaxPosition: "0", MaxGrossExposure: "0", MaxDailyLoss: "0"},
		StockDecisionDefaults: StockDecisionRequest{Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", Instrument: "RELIANCE", ObservedAt: "2026-12-18T15:10:05+05:30", CurrentPrice: 106, PreviousDayHigh: 105, PreviousDayLow: 99,
			DailyDataset: "stock_ath_daily.csv", WeeklyDataset: "stock_ath_weekly.csv", MonthlyDataset: "stock_ath_monthly.csv"},
	})
}

func (s *Server) simulate(w http.ResponseWriter, r *http.Request) {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, errors.New("request body is required"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req SimulationRequest
	if err := decodeJSONRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request: %w", err))
		return
	}
	report, err := s.runPaperSimulation(r.Context(), req)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if report.Status == "" {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, SimulationResponse{Report: report, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, SimulationResponse{Report: report})
}

// StockScreenerRequest points to a local CSV of timestamped decision snapshots.
// Each row is evaluated independently against the same completed-period history files.
type StockScreenerRequest struct {
	SnapshotDataset string `json:"snapshot_dataset"`
	DailyDataset    string `json:"daily_dataset"`
	WeeklyDataset   string `json:"weekly_dataset"`
	MonthlyDataset  string `json:"monthly_dataset"`
}
type StockScreenerRow struct {
	Instrument   string   `json:"instrument"`
	Action       string   `json:"action"`
	CurrentPrice float64  `json:"current_price,omitempty"`
	DecisionKey  string   `json:"decision_key,omitempty"`
	Reasons      []string `json:"reasons,omitempty"`
	Error        string   `json:"error,omitempty"`
}
type StockScreenerResponse struct {
	SnapshotDataset string             `json:"snapshot_dataset"`
	Rows            []StockScreenerRow `json:"rows"`
	Scanned         int                `json:"scanned"`
	EntryCandidates int                `json:"entry_candidates"`
	ExitCandidates  int                `json:"exit_candidates"`
	Rejected        int                `json:"rejected"`
	Note            string             `json:"note"`
}

func (s *Server) stockScreener(w http.ResponseWriter, r *http.Request) {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, errors.New("request body is required"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req StockScreenerRequest
	if err := decodeJSONRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request: %w", err))
		return
	}
	if !safeCSVName(req.SnapshotDataset) {
		writeError(w, http.StatusBadRequest, errors.New("snapshot_dataset must be a CSV filename in testdata"))
		return
	}
	snapshotPath, err := resolveTestdataCSV(s.root, req.SnapshotDataset)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	file, err := os.Open(snapshotPath)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("open snapshot dataset: %w", err))
		return
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("read snapshot header: %w", err))
		return
	}
	indexes := make(map[string]int, len(header))
	for i, name := range header {
		indexes[strings.ToLower(strings.TrimSpace(name))] = i
	}
	required := []string{"provider", "exchange", "segment", "instrument", "observed_at", "current_price", "previous_day_high", "previous_day_low", "position_open"}
	for _, name := range required {
		if _, ok := indexes[name]; !ok {
			writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("snapshot CSV missing required column %q", name))
			return
		}
	}
	result := StockScreenerResponse{SnapshotDataset: req.SnapshotDataset, Rows: make([]StockScreenerRow, 0), Note: "Historical snapshot screener only. Each row is independently validated; candidates are diagnostics, not orders. Input prices and timestamps must be supplied from a trustworthy, causally available dataset."}
	seenDecisionKeys := make(map[string]int)
	for line := 2; ; line++ {
		if result.Scanned >= 10000 {
			writeError(w, http.StatusUnprocessableEntity, errors.New("snapshot dataset exceeds the 10000-row safety limit"))
			return
		}
		record, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("snapshot CSV row %d: %w", line, readErr))
			return
		}
		get := func(key string) string {
			i := indexes[key]
			if i >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[i])
		}
		row := StockScreenerRow{Instrument: get("instrument")}
		result.Scanned++
		current, e1 := strconv.ParseFloat(get("current_price"), 64)
		high, e2 := strconv.ParseFloat(get("previous_day_high"), 64)
		low, e3 := strconv.ParseFloat(get("previous_day_low"), 64)
		if e1 != nil || e2 != nil || e3 != nil {
			row.Error = "current_price, previous_day_high and previous_day_low must be numeric"
			result.Rejected++
			result.Rows = append(result.Rows, row)
			continue
		}
		position, parseErr := strconv.ParseBool(get("position_open"))
		if parseErr != nil {
			row.Error = "position_open must be true or false"
			result.Rejected++
			result.Rows = append(result.Rows, row)
			continue
		}
		decisionReq := StockDecisionRequest{Provider: get("provider"), Exchange: get("exchange"), Segment: get("segment"), Instrument: get("instrument"), ObservedAt: get("observed_at"), CurrentPrice: current, PreviousDayHigh: high, PreviousDayLow: low, PositionOpen: position, DailyDataset: req.DailyDataset, WeeklyDataset: req.WeeklyDataset, MonthlyDataset: req.MonthlyDataset}
		response, evalErr := s.runStockDecision(decisionReq)
		if evalErr != nil {
			row.Error = evalErr.Error()
			result.Rejected++
		} else {
			row.Action = string(response.Decision.Action)
			if priorLine, exists := seenDecisionKeys[response.Decision.DecisionKey]; exists {
				row.Action = ""
				row.Error = fmt.Sprintf("duplicate decision snapshot; first seen on CSV row %d", priorLine)
				result.Rejected++
				result.Rows = append(result.Rows, row)
				continue
			}
			seenDecisionKeys[response.Decision.DecisionKey] = line
			row.CurrentPrice = current
			row.DecisionKey = response.Decision.DecisionKey
			row.Reasons = response.Decision.Reasons
			if row.Action == string(stockdecision.ActionEntryCandidate) {
				result.EntryCandidates++
			}
			if row.Action == string(stockdecision.ActionExitCandidate) {
				result.ExitCandidates++
			}
		}
		result.Rows = append(result.Rows, row)
	}
	writeJSON(w, http.StatusOK, result)
}

func safeCSVName(name string) bool {
	return filepath.Base(name) == name && strings.EqualFold(filepath.Ext(name), ".csv") && name != "." && name != ""
}

// resolveTestdataCSV rejects traversal and symlink escapes, not just ../ strings.
func resolveTestdataCSV(projectRoot, name string) (string, error) {
	if !safeCSVName(name) {
		return "", errors.New("dataset must be a CSV filename in the project's testdata directory")
	}
	base, err := filepath.EvalSymlinks(filepath.Join(projectRoot, "testdata"))
	if err != nil {
		return "", fmt.Errorf("resolve testdata directory: %w", err)
	}
	candidate, err := filepath.EvalSymlinks(filepath.Join(base, name))
	if err != nil {
		return "", fmt.Errorf("resolve dataset: %w", err)
	}
	rel, err := filepath.Rel(base, candidate)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("dataset path resolves outside the testdata directory")
	}
	info, err := os.Stat(candidate)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("dataset must be a regular file")
	}
	return candidate, nil
}

func (s *Server) evaluateStockDecision(w http.ResponseWriter, r *http.Request) {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, errors.New("request body is required"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req StockDecisionRequest
	if err := decodeJSONRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request: %w", err))
		return
	}
	response, err := s.runStockDecision(req)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if response.Decision.DecisionKey == "" {
			status = http.StatusBadRequest
		}
		response.Error = err.Error()
		writeJSON(w, status, response)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) runStockDecision(req StockDecisionRequest) (StockDecisionResponse, error) {
	instrument := strings.TrimSpace(req.Instrument)
	if instrument == "" || strings.TrimSpace(req.Provider) == "" || strings.TrimSpace(req.Exchange) == "" || strings.TrimSpace(req.Segment) == "" {
		return StockDecisionResponse{}, errors.New("provider, exchange, segment and instrument are required")
	}
	loc, err := time.LoadLocation(stockdecision.MarketTimezone)
	if err != nil {
		return StockDecisionResponse{}, err
	}
	master, err := instruments.LoadCSV(filepath.Join(s.root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		return StockDecisionResponse{}, fmt.Errorf("load instrument master: %w", err)
	}
	target, err := master.Find(req.Provider, req.Exchange, req.Segment, instrument)
	if err != nil {
		return StockDecisionResponse{}, err
	}
	if target.Type != instruments.TypeEquity {
		return StockDecisionResponse{}, errors.New("stock decision evaluator accepts cash-equity instruments only")
	}
	observedAt, err := time.Parse(time.RFC3339, req.ObservedAt)
	if err != nil {
		return StockDecisionResponse{}, fmt.Errorf("observed_at must be RFC3339: %w", err)
	}
	snapshot := stockdecision.Snapshot{ObservedAt: observedAt, Instrument: instrument, CurrentPrice: req.CurrentPrice,
		PreviousDayHigh: req.PreviousDayHigh, PreviousDayLow: req.PreviousDayLow, PositionOpen: req.PositionOpen}
	var history stockath.History
	if !req.PositionOpen {
		daily, err := s.readStockHistory(req.DailyDataset, instrument, "1d", loc)
		if err != nil {
			return StockDecisionResponse{}, fmt.Errorf("daily history: %w", err)
		}
		weekly, err := s.readStockHistory(req.WeeklyDataset, instrument, "1w", loc)
		if err != nil {
			return StockDecisionResponse{}, fmt.Errorf("weekly history: %w", err)
		}
		monthly, err := s.readStockHistory(req.MonthlyDataset, instrument, "1mo", loc)
		if err != nil {
			return StockDecisionResponse{}, fmt.Errorf("monthly history: %w", err)
		}
		history = stockath.History{Instrument: instrument, AsOf: observedAt, Location: loc, Daily: daily, Weekly: weekly, Monthly: monthly}
		snapshot.ATHHistory = history
	}
	decision, err := stockdecision.Evaluate(snapshot)
	if err != nil {
		return StockDecisionResponse{}, err
	}
	response := StockDecisionResponse{Decision: decision,
		Note: "Diagnostic candidate only. This endpoint does not create paper orders, connect to a broker, or execute trades."}
	if !req.PositionOpen {
		ath, err := stockath.Evaluate(req.CurrentPrice, history)
		if err != nil {
			return StockDecisionResponse{}, fmt.Errorf("ATH detail: %w", err)
		}
		response.ATH = &ath
	}
	return response, nil
}

func (s *Server) readStockHistory(filename, instrument, interval string, loc *time.Location) ([]marketdata.Candle, error) {
	if filepath.Base(filename) != filename || !strings.HasSuffix(strings.ToLower(filename), ".csv") {
		return nil, errors.New("history must be a CSV filename in the project's testdata directory")
	}
	path, err := resolveTestdataCSV(s.root, filename)
	if err != nil {
		return nil, err
	}
	rows, report, err := marketdata.ReadCSVWithOptions(path, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return nil, err
	}
	if len(report.Issues) > 0 {
		return nil, fmt.Errorf("file contains %d CSV data-quality issue(s)", len(report.Issues))
	}
	if len(rows) == 0 {
		return nil, errors.New("history file is empty")
	}
	filtered := make([]marketdata.Candle, 0, len(rows))
	for i, row := range rows {
		if !strings.EqualFold(strings.TrimSpace(row.Instrument), instrument) {
			continue // Shared history files may contain many symbols; isolate this stock.
		}
		if strings.ToLower(strings.TrimSpace(row.Interval)) != interval {
			return nil, fmt.Errorf("row %d contains interval %q; expected %q", i+1, row.Interval, interval)
		}
		filtered = append(filtered, row)
	}
	if len(filtered) == 0 {
		return nil, fmt.Errorf("history file contains no rows for instrument %q", instrument)
	}
	return filtered, nil
}

func (s *Server) runPaperSimulation(ctx context.Context, req SimulationRequest) (papersimulation.Report, error) {
	if filepath.Base(req.Dataset) != req.Dataset || !strings.HasSuffix(strings.ToLower(req.Dataset), ".csv") {
		return papersimulation.Report{}, errors.New("dataset must be a CSV file in the project's testdata directory")
	}
	if strings.TrimSpace(req.Provider) == "" || strings.TrimSpace(req.Symbol) == "" || strings.TrimSpace(req.Interval) == "" {
		return papersimulation.Report{}, errors.New("provider, symbol, and interval are required")
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return papersimulation.Report{}, err
	}
	date, err := time.ParseInLocation("2006-01-02", req.Date, loc)
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("date must use YYYY-MM-DD: %w", err)
	}
	master, err := instruments.LoadCSV(filepath.Join(s.root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("load instrument master: %w", err)
	}
	target, err := master.FindByProviderSymbol(req.Provider, req.Symbol)
	if err != nil {
		return papersimulation.Report{}, err
	}
	if target.Type != instruments.TypeEquity {
		return papersimulation.Report{}, errors.New("only cash-equity instruments are supported")
	}
	input, err := resolveTestdataCSV(s.root, req.Dataset)
	if err != nil {
		return papersimulation.Report{}, err
	}
	candles, source, err := marketdata.ReadCSVWithOptions(input, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("read historical CSV: %w", err)
	}
	cash, err := papertrading.ParseMoney(defaultString(req.Cash, "100000"))
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("starting cash: %w", err)
	}
	maxOrder, err := papertrading.ParseMoney(defaultString(req.MaxOrder, "0"))
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("maximum order value: %w", err)
	}
	maxPosition, err := papertrading.ParseMoney(defaultString(req.MaxPosition, "0"))
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("maximum position value: %w", err)
	}
	maxGrossExposure, err := papertrading.ParseMoney(defaultString(req.MaxGrossExposure, "0"))
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("maximum gross exposure: %w", err)
	}
	maxDailyLoss, err := papertrading.ParseMoney(defaultString(req.MaxDailyLoss, "0"))
	if err != nil {
		return papersimulation.Report{}, fmt.Errorf("maximum daily loss: %w", err)
	}
	if req.Quantity <= 0 {
		return papersimulation.Report{}, errors.New("quantity must be positive")
	}
	if req.From == "" {
		req.From = "09:15"
	}
	if req.To == "" {
		req.To = "15:30"
	}
	report, runErr := papersimulation.Run(ctx, papersimulation.Config{
		Simulation: simulation.Config{Provider: req.Provider, Master: master, Candles: candles, SourceReport: source,
			Audit: datasetaudit.Config{Provider: req.Provider, SessionDate: date, WindowStart: req.From, WindowEnd: req.To, Location: loc,
				ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: target.TradingSymbol, Interval: req.Interval}}}},
		Resolver: replay.FixedIntradayAvailabilityResolver{},
		Portfolio: papertrading.Config{StartingCash: cash, Risk: papertrading.RiskLimits{
			MaxOrderValue: maxOrder, MaxPositionValue: maxPosition,
			MaxGrossExposure: maxGrossExposure, MaxDailyLoss: maxDailyLoss,
		}},
		Strategy: &momentum{target: target}, EntryQuantity: req.Quantity,
	})
	if report.Portfolio != nil {
		if _, err := papersimulation.SaveReport(filepath.Join(s.root, "output", "paper-runs"), report); err != nil {
			return report, fmt.Errorf("persist simulation report: %w", err)
		}
	}
	return report, runErr
}

type momentum struct {
	target     instruments.Instrument
	previous   float64
	seen       bool
	inPosition bool
}

func (m *momentum) Name() string { return "close-momentum-demo" }
func (m *momentum) EvaluateBatch(_ context.Context, batch replay.EventBatch) ([]strategy.Signal, error) {
	for _, event := range batch.Events {
		if !strings.EqualFold(event.Candle.Instrument, m.target.TradingSymbol) {
			continue
		}
		close := event.Candle.Close
		if !m.seen {
			m.previous, m.seen = close, true
			return nil, nil
		}
		var kind strategy.SignalKind
		if !m.inPosition && close > m.previous {
			kind, m.inPosition = strategy.EntryCandidate, true
		} else if m.inPosition && close < m.previous {
			kind, m.inPosition = strategy.ExitCandidate, false
		}
		m.previous = close
		if kind == "" {
			return nil, nil
		}
		target := m.target
		return []strategy.Signal{{Kind: kind, Bias: strategy.Bullish, TargetInstrument: &target, Reason: "demo close-to-close direction change"}}, nil
	}
	return nil, nil
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
