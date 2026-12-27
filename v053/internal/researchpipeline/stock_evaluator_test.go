package researchpipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/researchapproval"
)

func TestStockPaperEvaluatorRunsApprovedDatasetCausally(t *testing.T) {
	root := t.TempDir()
	loc := time.FixedZone("IST", 5*60*60+30*60)
	source := filepath.Join(root, "source.csv")
	var csv strings.Builder
	csv.WriteString("instrument,interval,timestamp,open,high,low,close,volume\n")
	for i := 0; i < 200; i++ {
		date := time.Date(2025, 1, 1, 9, 15, 0, 0, loc).AddDate(0, 0, i)
		fmt.Fprintf(&csv, "RELIANCE,1d,%s,90,100,89,95,1000\n", date.Format(time.RFC3339))
	}
	csv.WriteString("RELIANCE,1m,2026-12-18T15:09:00+05:30,105,106,104,106,1000\n")
	csv.WriteString("RELIANCE,1m,2026-12-18T15:10:00+05:30,107,108,106,107,1000\n")
	if err := os.WriteFile(source, []byte(csv.String()), 0600); err != nil {
		t.Fatal(err)
	}
	dataset := filepath.Join(root, "dataset")
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: dataset, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}

	fixtureRoot := filepath.Join("..", "..", "testdata")
	config, err := NewStockPaperEvaluator(StockPaperConfig{
		Provider: "fixture", InstrumentMasterPath: filepath.Join(fixtureRoot, "instrument_master.csv"),
		DailyHistoryPath: filepath.Join(fixtureRoot, "stock_ath_daily.csv"), WeeklyHistoryPath: filepath.Join(fixtureRoot, "stock_ath_weekly.csv"),
		MonthlyHistoryPath: filepath.Join(fixtureRoot, "stock_ath_monthly.csv"), Symbols: []string{"RELIANCE"},
		SessionDate: time.Date(2026, 12, 18, 0, 0, 0, 0, loc), WindowStart: "15:09", WindowEnd: "15:11",
		StartingCash: mustTestMoney(t, "1000000.00"), EntryQuantity: 1,
		Risk: papertrading.RiskLimits{MaxOrderValue: mustTestMoney(t, "100000.00"), MaxPositionValue: mustTestMoney(t, "100000.00"), MaxGrossExposure: mustTestMoney(t, "200000.00"), MaxDailyLoss: mustTestMoney(t, "10000.00")},
	})
	if err != nil {
		t.Fatal(err)
	}
	report, err := Run(context.Background(), Config{
		Approval:        researchapproval.Config{Candidates: []researchapproval.Candidate{{Name: "synthetic", DatasetPath: dataset, SourcePath: source}}, MinimumDailyBars: 200},
		SelectedDataset: "synthetic", Evaluator: config,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != StatusEvaluated || report.EvaluationStatus != "COMPLETED" {
		t.Fatalf("pipeline status: %+v", report)
	}
	var result StockPaperEvaluation
	if err := json.Unmarshal(report.Evaluation, &result); err != nil {
		t.Fatal(err)
	}
	if result.ValidationStatus != "NOT_ESTABLISHED" || result.StrategyConfigSHA256 == "" {
		t.Fatalf("missing conservative validation metadata: %+v", result)
	}
	if result.PaperSimulation.Status != "COMPLETED" {
		t.Fatalf("paper simulation status: %+v", result.PaperSimulation)
	}
	fills := result.PaperSimulation.Portfolio.Fills
	if len(fills) != 1 {
		t.Fatalf("expected one next-candle paper fill, got %d", len(fills))
	}
	want := time.Date(2026, 12, 18, 15, 10, 0, 0, loc)
	if !fills[0].Timestamp.Equal(want) {
		t.Fatalf("fill timestamp=%s; want next candle open %s", fills[0].Timestamp, want)
	}
}

func TestStockPaperEvaluatorRejectsNonEquityAndMissingInputs(t *testing.T) {
	_, err := NewStockPaperEvaluator(StockPaperConfig{})
	if err == nil {
		t.Fatal("expected incomplete explicit configuration to be rejected")
	}
}

func TestStockPaperEvaluatorRejectsIndexTarget(t *testing.T) {
	fixtureRoot := filepath.Join("..", "..", "testdata")
	_, err := NewStockPaperEvaluator(StockPaperConfig{
		Provider: "fixture", InstrumentMasterPath: filepath.Join(fixtureRoot, "instrument_master.csv"),
		DailyHistoryPath: filepath.Join(fixtureRoot, "stock_ath_daily.csv"), WeeklyHistoryPath: filepath.Join(fixtureRoot, "stock_ath_weekly.csv"),
		MonthlyHistoryPath: filepath.Join(fixtureRoot, "stock_ath_monthly.csv"), Symbols: []string{"NIFTY50"},
		SessionDate: time.Date(2026, 12, 18, 0, 0, 0, 0, time.FixedZone("IST", 19800)), WindowStart: "15:09", WindowEnd: "15:11",
		StartingCash: mustTestMoney(t, "1000000.00"), EntryQuantity: 1,
		Risk: papertrading.RiskLimits{MaxOrderValue: mustTestMoney(t, "100000.00"), MaxPositionValue: mustTestMoney(t, "100000.00"), MaxGrossExposure: mustTestMoney(t, "200000.00"), MaxDailyLoss: mustTestMoney(t, "10000.00")},
	})
	if err == nil || !strings.Contains(err.Error(), "not a cash equity") {
		t.Fatalf("expected index target rejection, got %v", err)
	}
}

func mustTestMoney(t *testing.T, value string) papertrading.Money {
	t.Helper()
	money, err := papertrading.ParseMoney(value)
	if err != nil {
		t.Fatal(err)
	}
	return money
}
