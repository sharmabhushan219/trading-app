package datacertification

import (
	"os"
	"path/filepath"
	"testing"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func buildFixtureDataset(t *testing.T) (string, string) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "testdata", "stock_backtest_daily_fixture.csv")
	dataset := filepath.Join(t.TempDir(), "dataset")
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: dataset, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}
	return dataset, source
}

func TestBuildReportsCoverageDepthAndCorporateActionLimits(t *testing.T) {
	dataset, source := buildFixtureDataset(t)
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	report, err := Build(Config{DatasetPath: dataset, SourcePath: source, CalendarPath: filepath.Join(root, "testdata", "session_calendar_fixture.json"), MinimumDailyBars: 200})
	if err != nil {
		t.Fatal(err)
	}
	if report.IntegrityStatus != "PASS" || report.SourceCheck != "MATCH" || report.InstrumentCount != 3 || report.SeriesCount != 3 {
		t.Fatalf("unexpected source assessment: %+v", report)
	}
	if report.CertificationStatus != StatusReview || report.ResearchEligibility != "NOT_GRANTED_BY_QUALITY_REPORT" {
		t.Fatalf("short/incomplete dataset should require review: %+v", report)
	}
	if report.CorporateActions.Status != "NOT_ASSESSED" || report.CorporateActions.AdjustedPriceStatus != "UNKNOWN" || !report.CorporateActions.ReviewRequired {
		t.Fatalf("corporate-action limitations must remain explicit: %+v", report.CorporateActions)
	}
	if len(report.Instruments) != 3 || report.Instruments[0].HistoricalDepth != "INSUFFICIENT" {
		t.Fatalf("expected per-instrument insufficient history: %+v", report.Instruments)
	}
	if len(report.ReportSHA256) != 64 || !VerifyReport(report) {
		t.Fatalf("report hash failed verification: %q", report.ReportSHA256)
	}
	tampered := report
	tampered.CertificationStatus = StatusLimited
	if VerifyReport(tampered) {
		t.Fatal("tampered quality report passed fingerprint verification")
	}
}

func TestBuildWithoutCalendarRequiresReview(t *testing.T) {
	dataset, _ := buildFixtureDataset(t)
	report, err := Build(Config{DatasetPath: dataset, MinimumDailyBars: 3})
	if err != nil {
		t.Fatal(err)
	}
	if report.CalendarStatus != "NOT_PROVIDED" || report.CertificationStatus != StatusReview {
		t.Fatalf("calendar absence must not pass certification: %+v", report)
	}
}

func TestBuildRejectsTamperedDatasetBeforeQualityAssessment(t *testing.T) {
	dataset, _ := buildFixtureDataset(t)
	file := filepath.Join(dataset, "candles.csv")
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("tamper\n")
	_ = f.Close()
	report, err := Build(Config{DatasetPath: dataset})
	if err != nil {
		t.Fatal(err)
	}
	if report.CertificationStatus != StatusBlocked || report.IntegrityStatus != "REJECTED" {
		t.Fatalf("tampered dataset was not blocked: %+v", report)
	}
	if report.VerifiedRows != 0 || report.SeriesCount != 0 {
		t.Fatalf("quality assessment should not proceed after integrity failure: %+v", report)
	}
}

func TestWriteReportIsNoOverwrite(t *testing.T) {
	dataset, _ := buildFixtureDataset(t)
	report, err := Build(Config{DatasetPath: dataset})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "quality.json")
	if err := WriteReport(path, report); err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(path, report); err == nil {
		t.Fatal("expected overwrite to be rejected")
	}
}
