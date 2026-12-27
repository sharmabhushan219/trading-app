package datasetselection

import (
	"strings"
	"testing"
	"time"
)

func validEvidence(interval string, count int) Evidence {
	start := time.Date(2026, 12, 18, 3, 45, 0, 0, time.UTC)
	end := start.Add(time.Duration(count-1) * 24 * time.Hour)
	return Evidence{
		DatasetID: 7, DatasetKey: strings.Repeat("a", 64), Provider: "offline-csv-test",
		Instrument: "NIFTY50", Interval: interval, DatasetStatus: "REGISTERED",
		SourceKind: "HISTORICAL_CANDLE", VolumeStatus: "PROVIDED",
		RegisteredCandleCount: count, StoredCandleCount: int64(count), FinalCandleCount: int64(count),
		HistoricalSourceCount: int64(count), ProvidedVolumeCount: int64(count),
		CoverageStart: start, CoverageEnd: end, ObservedFirstCandle: &start,
		ObservedLastCandle: &end, CompletedImportRunCount: 1,
	}
}

func TestIntradayDatasetRequiresIntervalSpecificReview(t *testing.T) {
	report, err := Assess(validEvidence("15m", 3), 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.RegistryIntegrity != "PASS" || report.SelectionStatus != "RESOLVED_READ_ONLY" {
		t.Fatalf("unexpected registry assessment: %+v", report)
	}
	if report.ResearchEligibility != "INTERVAL_SPECIFIC_REVIEW_REQUIRED" || report.StrictValidation != "NOT_ESTABLISHED" {
		t.Fatalf("intraday dataset was incorrectly promoted: %+v", report)
	}
}

func TestDailyDatasetBelowMinimumIsBlocked(t *testing.T) {
	report, err := Assess(validEvidence("1d", 199), 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.HistoricalDepthStatus != "INSUFFICIENT" || report.ResearchEligibility != "BLOCKED_INSUFFICIENT_HISTORY" {
		t.Fatalf("insufficient daily history was not blocked: %+v", report)
	}
}

func TestDailyDatasetMeetingMinimumIsExploratoryOnly(t *testing.T) {
	report, err := Assess(validEvidence("1d", 200), 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.HistoricalDepthStatus != "MINIMUM_MET" || report.ResearchEligibility != "EXPLORATORY_ONLY" {
		t.Fatalf("unexpected daily research eligibility: %+v", report)
	}
	if report.StrictValidation != "NOT_ESTABLISHED" {
		t.Fatalf("minimum bars incorrectly established strict validation: %s", report.StrictValidation)
	}
}

func TestRegistryCountMismatchBlocksSelectionIntegrity(t *testing.T) {
	evidence := validEvidence("1d", 200)
	evidence.StoredCandleCount = 199
	report, err := Assess(evidence, 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.RegistryIntegrity != "FAIL" || report.ResearchEligibility != "BLOCKED_INTEGRITY" {
		t.Fatalf("registry mismatch was not blocked: %+v", report)
	}
}

func TestNonFinalCandleBlocksSelectionIntegrity(t *testing.T) {
	evidence := validEvidence("1d", 200)
	evidence.FinalCandleCount = 199
	report, err := Assess(evidence, 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.RegistryIntegrity != "FAIL" {
		t.Fatalf("non-final candle was accepted: %+v", report)
	}
}

func TestCoverageMismatchBlocksSelectionIntegrity(t *testing.T) {
	evidence := validEvidence("1d", 200)
	wrong := evidence.CoverageStart.Add(time.Minute)
	evidence.ObservedFirstCandle = &wrong
	report, err := Assess(evidence, 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.RegistryIntegrity != "FAIL" {
		t.Fatalf("coverage mismatch was accepted: %+v", report)
	}
}

func TestMissingCompletedImportRunBlocksSelectionIntegrity(t *testing.T) {
	evidence := validEvidence("1d", 200)
	evidence.CompletedImportRunCount = 0
	report, err := Assess(evidence, 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.RegistryIntegrity != "FAIL" {
		t.Fatalf("missing audit link was accepted: %+v", report)
	}
}

func TestAssessRejectsInvalidIdentityAndMinimum(t *testing.T) {
	if _, err := Assess(Evidence{}, 200); err == nil {
		t.Fatal("incomplete identity accepted")
	}
	if _, err := Assess(validEvidence("1d", 200), 100001); err == nil {
		t.Fatal("oversized minimum daily bar threshold accepted")
	}
}

func TestCandleProvenanceMismatchBlocksSelectionIntegrity(t *testing.T) {
	evidence := validEvidence("1d", 200)
	evidence.ProvidedVolumeCount = 199
	report, err := Assess(evidence, 200)
	if err != nil {
		t.Fatal(err)
	}
	if report.RegistryIntegrity != "FAIL" {
		t.Fatalf("provenance mismatch was accepted: %+v", report)
	}
}
