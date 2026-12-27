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

func TestStockMultiSessionEvaluatorRunsApprovedChronologicalSessions(t *testing.T) {
	root := t.TempDir()
	loc, _ := time.LoadLocation("Asia/Kolkata")
	source := filepath.Join(root, "source.csv")
	var b strings.Builder
	b.WriteString("instrument,interval,timestamp,open,high,low,close,volume\n")
	for i := 0; i < 200; i++ {
		date := time.Date(2025, 1, 1, 9, 15, 0, 0, loc).AddDate(0, 0, i)
		fmt.Fprintf(&b, "RELIANCE,1d,%s,90,100,89,95,1000\n", date.Format(time.RFC3339))
	}
	for _, date := range []string{"2026-12-18", "2026-12-21"} {
		for _, minute := range []int{9, 10} {
			fmt.Fprintf(&b, "RELIANCE,1m,%sT15:%02d:00+05:30,105,106,104,105,1000\n", date, minute)
		}
	}
	if err := os.WriteFile(source, []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	dataset := filepath.Join(root, "dataset")
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: dataset, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join("..", "..", "testdata")
	cfg := StockPaperConfig{Provider: "fixture", InstrumentMasterPath: filepath.Join(fixture, "instrument_master.csv"), DailyHistoryPath: filepath.Join(fixture, "stock_ath_daily.csv"), WeeklyHistoryPath: filepath.Join(fixture, "stock_ath_weekly.csv"), MonthlyHistoryPath: filepath.Join(fixture, "stock_ath_monthly.csv"), Symbols: []string{"RELIANCE"}, WindowStart: "15:09", WindowEnd: "15:11", StartingCash: mustTestMoney(t, "1000000.00"), EntryQuantity: 1, Risk: papertrading.RiskLimits{MaxOrderValue: mustTestMoney(t, "100000.00"), MaxPositionValue: mustTestMoney(t, "100000.00"), MaxGrossExposure: mustTestMoney(t, "200000.00"), MaxDailyLoss: mustTestMoney(t, "10000.00")}}
	dates := []time.Time{time.Date(2026, 12, 18, 0, 0, 0, 0, loc), time.Date(2026, 12, 21, 0, 0, 0, 0, loc)}
	evaluator, err := NewStockMultiSessionEvaluator(cfg, dates)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Run(context.Background(), Config{Approval: researchapproval.Config{Candidates: []researchapproval.Candidate{{Name: "synthetic", DatasetPath: dataset, SourcePath: source}}, MinimumDailyBars: 200}, SelectedDataset: "synthetic", Evaluator: evaluator})
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != StatusEvaluated || report.EvaluationStatus != "COMPLETED" {
		t.Fatalf("pipeline status: %+v", report)
	}
	var result MultiSessionStockEvaluation
	if err := json.Unmarshal(report.Evaluation, &result); err != nil {
		t.Fatal(err)
	}
	if result.SessionCount != 2 || len(result.PaperSimulation.Sessions) != 2 {
		t.Fatalf("expected two audited sessions: %+v", result)
	}
	if result.ValidationStatus != "NOT_ESTABLISHED" || result.StrategyConfigSHA256 == "" || result.Dataset.DatasetID == "" {
		t.Fatalf("missing conservative provenance: %+v", result)
	}
	if result.EvidenceSchemaVersion != 1 || result.CodeVersion != "0.50" || result.AttributionScope == "" {
		t.Fatalf("missing evidence schema/methodology metadata: %+v", result)
	}
	if len(result.PaperSimulation.SessionEvidence) != 2 || result.PaperSimulation.Attribution.SessionCount != 2 {
		t.Fatalf("missing per-session evidence and aggregate attribution: %+v", result.PaperSimulation)
	}
	for i, s := range result.PaperSimulation.Sessions {
		if s.Audit.Status != "PASS" {
			t.Fatalf("session %d audit: %+v", i, s.Audit)
		}
	}
}

func TestStockMultiSessionEvaluatorRejectsNonChronologicalDates(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	fixture := filepath.Join("..", "..", "testdata")
	cfg := StockPaperConfig{Provider: "fixture", InstrumentMasterPath: filepath.Join(fixture, "instrument_master.csv"), DailyHistoryPath: filepath.Join(fixture, "stock_ath_daily.csv"), WeeklyHistoryPath: filepath.Join(fixture, "stock_ath_weekly.csv"), MonthlyHistoryPath: filepath.Join(fixture, "stock_ath_monthly.csv"), Symbols: []string{"RELIANCE"}, WindowStart: "15:09", WindowEnd: "15:11", StartingCash: mustTestMoney(t, "1000000.00"), EntryQuantity: 1, Risk: papertrading.RiskLimits{MaxOrderValue: mustTestMoney(t, "100000.00"), MaxPositionValue: mustTestMoney(t, "100000.00"), MaxGrossExposure: mustTestMoney(t, "200000.00"), MaxDailyLoss: mustTestMoney(t, "10000.00")}}
	_, err := NewStockMultiSessionEvaluator(cfg, []time.Time{time.Date(2026, 12, 21, 0, 0, 0, 0, loc), time.Date(2026, 12, 18, 0, 0, 0, 0, loc)})
	if err == nil || !strings.Contains(err.Error(), "strictly chronological") {
		t.Fatalf("expected chronological validation, got %v", err)
	}
}
