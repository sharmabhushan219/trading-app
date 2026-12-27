package researchreadiness

import (
	"os"
	"path/filepath"
	"testing"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func buildFixture(t *testing.T, sourceName string) (string, string) {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join("..", "..", "testdata", sourceName)
	dataset := filepath.Join(root, "dataset")
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: dataset, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatalf("ingest fixture: %v", err)
	}
	return dataset, source
}

func TestBuildConsolidatesVerifiedDatasetAndDailyQuality(t *testing.T) {
	dataset, source := buildFixture(t, "stock_backtest_daily_fixture.csv")
	calendar := filepath.Join("..", "..", "testdata", "session_calendar_fixture.json")
	r, err := Build(Config{DatasetPath: dataset, SourcePath: source, CalendarPath: calendar, MinimumDailyBars: 3})
	if err != nil {
		t.Fatal(err)
	}
	if r.IntegrityStatus != "PASS" || r.SourceCheck != "MATCH" || r.VerifiedRows != 9 {
		t.Fatalf("unexpected integrity evidence: %+v", r)
	}
	if r.ResearchReadiness != "EXPLORATORY_ONLY" || r.StrictValidation != "NOT_ESTABLISHED" {
		t.Fatalf("unsafe readiness claims: %+v", r)
	}
	if r.InstrumentCount != 3 || r.DailyRows != 9 || len(r.HistoricalQuality.Assessments) != 3 {
		t.Fatalf("quality evidence missing: %+v", r)
	}
	for _, a := range r.HistoricalQuality.Assessments {
		if a.StrategyEligibility == "ELIGIBLE" || a.LifetimeATHStatus != "UNVERIFIED" {
			t.Fatalf("strict eligibility/lifetime ATH was overstated: %+v", a)
		}
	}
}

func TestBuildBlocksTamperedDatasetBeforeQualityAssessment(t *testing.T) {
	dataset, _ := buildFixture(t, "stock_backtest_daily_fixture.csv")
	dataPath := filepath.Join(dataset, "candles.csv")
	f, err := os.OpenFile(dataPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	r, err := Build(Config{DatasetPath: dataset})
	if err != nil {
		t.Fatal(err)
	}
	if r.IntegrityStatus == "PASS" || r.ResearchReadiness != "BLOCKED" || r.DailyRows != 0 {
		t.Fatalf("tampered dataset was not blocked: %+v", r)
	}
}

func TestBuildReportsNoDailyHistoryWithoutInventingQuality(t *testing.T) {
	dataset, source := buildFixture(t, "paper_equity_fixture.csv")
	r, err := Build(Config{DatasetPath: dataset, SourcePath: source})
	if err != nil {
		t.Fatal(err)
	}
	if r.IntegrityStatus != "PASS" || r.SourceCheck != "MATCH" || r.DailyRows != 0 {
		t.Fatalf("unexpected report: %+v", r)
	}
	if r.ResearchReadiness != "INTEGRITY_VERIFIED_QUALITY_NOT_ASSESSED" || r.InstrumentCount != 0 {
		t.Fatalf("no-daily-data case overstated: %+v", r)
	}
}

func TestWriteReportRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	r := Report{SchemaVersion: 1, ResearchReadiness: "BLOCKED"}
	if err := WriteReport(path, r); err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(path, r); err == nil {
		t.Fatal("expected overwrite to be rejected")
	}
}
