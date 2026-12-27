package papersimulation

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/simulation"
	"trading-gate-offline-data-proof/internal/stockstrategy"
	"trading-gate-offline-data-proof/internal/strategy"
)

type fixtureStrategy struct {
	target instruments.Instrument
	n      int
	in     bool
}

func (s *fixtureStrategy) Name() string { return "papersimulation-test" }
func (s *fixtureStrategy) EvaluateBatch(_ context.Context, b replay.EventBatch) ([]strategy.Signal, error) {
	s.n++
	var kind strategy.SignalKind
	if s.n == 2 && !s.in {
		kind, s.in = strategy.EntryCandidate, true
	}
	if s.n == 4 && s.in {
		kind, s.in = strategy.ExitCandidate, false
	}
	if kind == "" {
		return nil, nil
	}
	target := s.target
	return []strategy.Signal{{Kind: kind, Bias: strategy.Bullish, TargetInstrument: &target, Reason: "fixture"}}, nil
}

func TestRunEndToEndCausalPaperSimulation(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..")
	master, err := instruments.LoadCSV(filepath.Join(root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	target, err := master.FindByProviderSymbol("fixture", "RELIANCE")
	if err != nil {
		t.Fatal(err)
	}
	candles, source, err := marketdata.ReadCSVWithOptions(filepath.Join(root, "testdata", "paper_equity_fixture.csv"), marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	date, _ := time.ParseInLocation("2006-01-02", "2026-12-18", loc)
	report, err := Run(context.Background(), Config{
		Dataset: &DatasetProvenance{DatasetID: "sha256:fixture", DatasetSHA256: "fixture", DatasetPath: "fixture-dataset"},
		Simulation: simulation.Config{Provider: "fixture", Master: master, Candles: candles, SourceReport: source,
			Audit: datasetaudit.Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:20", Location: loc, ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: "RELIANCE", Interval: "1m"}}}},
		Resolver: replay.FixedIntradayAvailabilityResolver{}, Portfolio: papertrading.Config{StartingCash: mustMoney(t, "100000")},
		Strategy: &fixtureStrategy{target: target}, EntryQuantity: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "COMPLETED" || report.Pipeline.Audit.Status != "PASS" {
		t.Fatalf("unexpected status: %+v", report)
	}
	if report.Dataset == nil || report.Dataset.DatasetID != "sha256:fixture" {
		t.Fatalf("dataset provenance missing from report: %+v", report.Dataset)
	}
	if len(report.Portfolio.Orders) != 2 || len(report.Portfolio.Fills) != 2 {
		t.Fatalf("expected one entry and exit, got orders=%d fills=%d", len(report.Portfolio.Orders), len(report.Portfolio.Fills))
	}
	if !report.Portfolio.Fills[0].Timestamp.Equal(time.Date(2026, 12, 18, 9, 17, 0, 0, loc)) {
		t.Fatalf("entry did not fill at next candle open: %s", report.Portfolio.Fills[0].Timestamp)
	}
	if !report.Portfolio.Fills[1].Timestamp.Equal(time.Date(2026, 12, 18, 9, 19, 0, 0, loc)) {
		t.Fatalf("exit did not fill at next candle open: %s", report.Portfolio.Fills[1].Timestamp)
	}
	if report.OpenPositions != 0 || report.Portfolio.Cash != report.Portfolio.StartingCash {
		t.Fatalf("expected flat portfolio: %+v", report)
	}
}

func mustMoney(t *testing.T, value string) papertrading.Money {
	t.Helper()
	m, err := papertrading.ParseMoney(value)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

type multiSessionFixtureStrategy struct {
	target instruments.Instrument
	batch  int
}

func (s *multiSessionFixtureStrategy) Name() string { return "multi-session-test" }
func (s *multiSessionFixtureStrategy) EvaluateBatch(_ context.Context, _ replay.EventBatch) ([]strategy.Signal, error) {
	s.batch++
	var kind strategy.SignalKind
	if s.batch == 2 {
		kind = strategy.EntryCandidate
	}
	if s.batch == 7 {
		kind = strategy.ExitCandidate
	}
	if kind == "" {
		return nil, nil
	}
	target := s.target
	return []strategy.Signal{{Kind: kind, Bias: strategy.Bullish, TargetInstrument: &target, Reason: "multi-session fixture"}}, nil
}

func TestRunSessionsPreservesPortfolioAndFillsAcrossSessions(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..")
	master, err := instruments.LoadCSV(filepath.Join(root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	target, err := master.FindByProviderSymbol("fixture", "RELIANCE")
	if err != nil {
		t.Fatal(err)
	}
	candles, source, err := marketdata.ReadCSVWithOptions(filepath.Join(root, "testdata", "paper_equity_fixture.csv"), marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	date1 := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	date2 := time.Date(2026, 12, 21, 0, 0, 0, 0, loc)
	second := append([]marketdata.Candle(nil), candles...)
	for i := range second {
		second[i].Timestamp = second[i].Timestamp.AddDate(0, 0, 3)
	}
	makeSession := func(date time.Time, rows []marketdata.Candle) SessionConfig {
		return SessionConfig{Simulation: simulation.Config{Provider: "fixture", Master: master, Candles: rows, SourceReport: source,
			Audit: datasetaudit.Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:20", Location: loc,
				ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: "RELIANCE", Interval: "1m"}}}}, Resolver: replay.FixedIntradayAvailabilityResolver{}}
	}
	report, err := RunSessions(context.Background(), []SessionConfig{makeSession(date1, candles), makeSession(date2, second)},
		papertrading.Config{StartingCash: mustMoney(t, "100000")}, &multiSessionFixtureStrategy{target: target}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "COMPLETED" || len(report.Sessions) != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if len(report.Portfolio.Orders) != 2 || len(report.Portfolio.Fills) != 2 {
		t.Fatalf("orders/fills=%d/%d", len(report.Portfolio.Orders), len(report.Portfolio.Fills))
	}
	if report.OpenPositions != 0 || report.Portfolio.Cash != mustMoney(t, "100000") {
		t.Fatalf("portfolio did not persist/close as expected: %+v", report.Portfolio)
	}
	if len(report.SessionEvidence) != 2 {
		t.Fatalf("expected evidence for both sessions, got %d", len(report.SessionEvidence))
	}
	if len(report.SessionEvidence[0].Decisions) != 1 || len(report.SessionEvidence[1].Decisions) != 1 {
		t.Fatalf("decision candidates were not attributed to their sessions: %+v", report.SessionEvidence)
	}
	firstDecision := report.SessionEvidence[0].Decisions[0]
	if firstDecision.Outcome != "CANDIDATE_EMITTED" || firstDecision.Signal.Kind != strategy.EntryCandidate || firstDecision.Signal.Reason != "multi-session fixture" || len(firstDecision.Signal.EvaluationEvents) == 0 {
		t.Fatalf("candidate evidence lacks reason/kind/causal event references: %+v", firstDecision)
	}
	if firstDecision.AvailableAt.IsZero() || !firstDecision.Signal.EvaluationAvailableAt.Equal(firstDecision.AvailableAt) {
		t.Fatalf("candidate evidence lost causal availability timestamp: %+v", firstDecision)
	}
	if len(report.SessionEvidence[0].Fills) != 1 || len(report.SessionEvidence[1].Fills) != 1 {
		t.Fatalf("fills were not attributed by fill timestamp: %+v", report.SessionEvidence)
	}
	if report.Attribution.SessionCount != 2 || report.Attribution.DecisionCandidateCount != 2 || report.Attribution.FillCount != 2 || report.Attribution.OrderCount != 2 {
		t.Fatalf("unexpected performance attribution: %+v", report.Attribution)
	}
	if report.Attribution.MetricBasis == "" {
		t.Fatal("attribution must state its metric basis and limitations")
	}
}

func TestRunSessionsRejectsUnorderedOrDuplicateDates(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	cfg := SessionConfig{Simulation: simulation.Config{Master: &instruments.Master{}, Audit: datasetaudit.Config{SessionDate: date}}, Resolver: replay.FixedIntradayAvailabilityResolver{}}
	_, err := RunSessions(context.Background(), []SessionConfig{cfg, cfg}, papertrading.Config{StartingCash: mustMoney(t, "1000")}, &fixtureStrategy{}, 1)
	if err == nil {
		t.Fatal("expected duplicate date rejection")
	}
}

func TestStockATHStrategyRunsAcrossSessionsWithNextOpenFills(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	root := filepath.Join("..", "..")
	master, err := instruments.LoadCSV(filepath.Join(root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	at := func(date string, hour, minute int) time.Time {
		ymd, parseErr := time.ParseInLocation("2006-01-02", date, loc)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		return time.Date(ymd.Year(), ymd.Month(), ymd.Day(), hour, minute, 0, 0, loc)
	}
	bar := func(date string, minute int, open, high, low, close float64) marketdata.Candle {
		return marketdata.Candle{Instrument: "RELIANCE", Interval: "1m", Timestamp: at(date, 15, minute), Open: open, High: high, Low: low, Close: close, Volume: 1000}
	}
	day1 := []marketdata.Candle{bar("2026-12-18", 9, 105, 106, 104, 106), bar("2026-12-18", 10, 106, 107, 105, 106)}
	day2 := []marketdata.Candle{bar("2026-12-21", 9, 99, 100, 98, 99), bar("2026-12-21", 10, 98, 99, 97, 98)}
	daily := []marketdata.Candle{
		{Instrument: "RELIANCE", Interval: "1d", Timestamp: at("2026-12-14", 9, 15), Open: 98, High: 100, Low: 97, Close: 99, Volume: 1000},
		{Instrument: "RELIANCE", Interval: "1d", Timestamp: at("2026-12-15", 9, 15), Open: 101, High: 105, Low: 100, Close: 104, Volume: 1000},
		{Instrument: "RELIANCE", Interval: "1d", Timestamp: at("2026-12-18", 9, 15), Open: 106, High: 110, Low: 100, Close: 108, Volume: 1000},
	}
	weekly := []marketdata.Candle{
		{Instrument: "RELIANCE", Interval: "1w", Timestamp: at("2026-11-30", 9, 15), Open: 96, High: 103, Low: 95, Close: 102, Volume: 1000},
		{Instrument: "RELIANCE", Interval: "1w", Timestamp: at("2026-12-07", 9, 15), Open: 102, High: 105, Low: 99, Close: 104, Volume: 1000},
	}
	monthly := []marketdata.Candle{
		{Instrument: "RELIANCE", Interval: "1mo", Timestamp: at("2026-10-01", 9, 15), Open: 90, High: 102, Low: 89, Close: 100, Volume: 1000},
		{Instrument: "RELIANCE", Interval: "1mo", Timestamp: at("2026-11-02", 9, 15), Open: 100, High: 105, Low: 98, Close: 104, Volume: 1000},
	}
	source := marketdata.Report{RowsRead: 2, ValidRows: 2, SourceTimestampConvention: marketdata.TimestampAtStart, CanonicalTimestampConvention: marketdata.TimestampAtStart}
	makeSession := func(date string, rows []marketdata.Candle) SessionConfig {
		return SessionConfig{Simulation: simulation.Config{Provider: "fixture", Master: master, Candles: rows, SourceReport: source, Audit: datasetaudit.Config{Provider: "fixture", SessionDate: at(date, 0, 0), WindowStart: "15:09", WindowEnd: "15:11", Location: loc, ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: "RELIANCE", Interval: "1m"}}}}, Resolver: replay.FixedIntradayAvailabilityResolver{}}
	}
	report, err := RunSessionsWithFactory(context.Background(), []SessionConfig{makeSession("2026-12-18", day1), makeSession("2026-12-21", day2)}, papertrading.Config{StartingCash: mustMoney(t, "100000")}, func(p *papertrading.Portfolio) (strategy.BatchStrategy, error) {
		return stockstrategy.New(stockstrategy.Config{Master: master, Provider: "fixture", Location: loc, HistoryBySymbol: map[string]stockstrategy.History{"RELIANCE": {Daily: daily, Weekly: weekly, Monthly: monthly}}, IsPositionOpen: stockstrategy.PortfolioPositionLookup(p)})
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "COMPLETED" || len(report.Sessions) != 2 {
		t.Fatalf("unexpected multi-session result: %+v", report)
	}
	if len(report.Portfolio.Orders) != 2 || len(report.Portfolio.Fills) != 2 {
		t.Fatalf("orders/fills=%d/%d", len(report.Portfolio.Orders), len(report.Portfolio.Fills))
	}
	if report.Portfolio.Fills[0].Side != papertrading.Buy || report.Portfolio.Fills[1].Side != papertrading.Sell {
		t.Fatalf("unexpected fills: %+v", report.Portfolio.Fills)
	}
	if !report.Portfolio.Fills[0].Timestamp.Equal(at("2026-12-18", 15, 10)) || !report.Portfolio.Fills[1].Timestamp.Equal(at("2026-12-21", 15, 10)) {
		t.Fatalf("fills were not at next-session candle opens: %+v", report.Portfolio.Fills)
	}
	if report.OpenPositions != 0 {
		t.Fatalf("expected flat portfolio, got %d open positions", report.OpenPositions)
	}
}

type lastBatchEntryStrategy struct {
	target instruments.Instrument
	batch  int
}

func (s *lastBatchEntryStrategy) Name() string { return "last-batch-entry-test" }
func (s *lastBatchEntryStrategy) EvaluateBatch(_ context.Context, _ replay.EventBatch) ([]strategy.Signal, error) {
	s.batch++
	if s.batch != 5 {
		return nil, nil
	}
	target := s.target
	return []strategy.Signal{{Kind: strategy.EntryCandidate, Bias: strategy.Bullish, TargetInstrument: &target, Reason: "deferred order rejection fixture"}}, nil
}

func TestRunSessionsAttributesDeferredOrderRejectionToRejectionSession(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..")
	master, err := instruments.LoadCSV(filepath.Join(root, "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	target, err := master.FindByProviderSymbol("fixture", "RELIANCE")
	if err != nil {
		t.Fatal(err)
	}
	candles, source, err := marketdata.ReadCSVWithOptions(filepath.Join(root, "testdata", "paper_equity_fixture.csv"), marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	date1 := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	date2 := time.Date(2026, 12, 21, 0, 0, 0, 0, loc)
	second := append([]marketdata.Candle(nil), candles...)
	for i := range second {
		second[i].Timestamp = second[i].Timestamp.AddDate(0, 0, 3)
	}
	makeSession := func(date time.Time, rows []marketdata.Candle) SessionConfig {
		return SessionConfig{Simulation: simulation.Config{Provider: "fixture", Master: master, Candles: rows, SourceReport: source,
			Audit: datasetaudit.Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:20", Location: loc,
				ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: "RELIANCE", Interval: "1m"}}}}, Resolver: replay.FixedIntradayAvailabilityResolver{}}
	}
	maxOrder := mustMoney(t, "0.01")
	risk := papertrading.RiskLimits{MaxOrderValue: maxOrder, MaxPositionValue: mustMoney(t, "100000"), MaxGrossExposure: mustMoney(t, "100000"), MaxDailyLoss: mustMoney(t, "10000")}
	report, err := RunSessions(context.Background(), []SessionConfig{makeSession(date1, candles), makeSession(date2, second)}, papertrading.Config{StartingCash: mustMoney(t, "100000"), Risk: risk}, &lastBatchEntryStrategy{target: target}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.SessionEvidence) != 2 || len(report.SessionEvidence[0].OrdersCreated) != 1 {
		t.Fatalf("expected order to be created in first session: %+v", report.SessionEvidence)
	}
	if len(report.SessionEvidence[0].RiskEvents) != 0 || len(report.SessionEvidence[1].RiskEvents) != 1 {
		t.Fatalf("rejection should be attributed to second session: %+v", report.SessionEvidence)
	}
	event := report.SessionEvidence[1].RiskEvents[0]
	want := time.Date(2026, 12, 21, 9, 15, 0, 0, loc)
	if event.Kind != "ORDER_REJECTED" || !event.Timestamp.Equal(want) || event.OrderID != report.SessionEvidence[0].OrdersCreated[0].ID {
		t.Fatalf("unexpected deferred rejection evidence: %+v; want timestamp %s", event, want)
	}
}
