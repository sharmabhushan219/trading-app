package researchtrace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validEvidence() Evidence {
	start := time.Date(2026, 12, 18, 3, 45, 0, 0, time.UTC)
	end := start.Add(15 * time.Minute)
	return Evidence{
		GeneratedAt: time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC),
		Binding: BindingEvidence{
			ResearchRunID: "sha256:" + strings.Repeat("a", 64), ArtifactSHA256: strings.Repeat("b", 64),
			ResultSHA256: strings.Repeat("c", 64), ArtifactDatasetID: "sha256:" + strings.Repeat("d", 64),
			ArtifactDatasetSHA256: strings.Repeat("d", 64), ManifestSHA256: strings.Repeat("e", 64),
			RegisteredDatasetID: 9, DatasetKey: strings.Repeat("f", 64), Provider: "offline-fixture",
			Instrument: "NIFTY50", Interval: "15m", SourceSHA256: strings.Repeat("1", 64),
			CoverageStart: start, CoverageEnd: end, StrategyName: "fixture-strategy",
			StrategyConfigSHA256: strings.Repeat("2", 64), Mode: "OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION", CodeVersion: "0.50",
		},
		Artifact: ArtifactEvidence{IntegrityStatus: "PASS", RunID: "sha256:" + strings.Repeat("a", 64),
			FileSHA256: strings.Repeat("b", 64), ResultSHA256: strings.Repeat("c", 64),
			DatasetID: "sha256:" + strings.Repeat("d", 64), DatasetSHA256: strings.Repeat("d", 64),
			StrategyName: "fixture-strategy", StrategyConfigSHA256: strings.Repeat("2", 64),
			Mode: "OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION", CodeVersion: "0.50"},
		Dataset: DatasetEvidence{IntegrityStatus: "PASS", SourceCheck: "MATCH",
			DatasetID: "sha256:" + strings.Repeat("d", 64), DatasetSHA256: strings.Repeat("d", 64),
			ManifestSHA256: strings.Repeat("e", 64), SourceSHA256: strings.Repeat("1", 64),
			SourceFileSHA256: strings.Repeat("1", 64), RegistryInspectionStatus: "valid",
			Instruments: []string{"NIFTY50"}, Intervals: []string{"15m"},
			FirstTimestamp: &start, LastTimestamp: &end},
		Registry: RegistryEvidence{DatasetID: 9, DatasetKey: strings.Repeat("f", 64), Provider: "offline-fixture",
			Instrument: "NIFTY50", Interval: "15m", SourceSHA256: strings.Repeat("1", 64),
			CoverageStart: start, CoverageEnd: end, CandleCount: 1, SourceKind: "HISTORICAL_CANDLE",
			VolumeStatus: "PROVIDED", Status: "REGISTERED"},
		Readiness: ReadinessEvidence{RegistryIntegrity: "PASS", ResearchEligibility: "INTERVAL_SPECIFIC_REVIEW_REQUIRED", StrictStrategyValidation: "NOT_ESTABLISHED"},
	}
}

func findCheck(report Report, name string) Check {
	for _, check := range report.Checks {
		if check.Name == name {
			return check
		}
	}
	return Check{}
}

func TestEvaluateProducesFullTraceWithoutPromotingResearchEligibility(t *testing.T) {
	report, err := Evaluate(validEvidence())
	if err != nil {
		t.Fatal(err)
	}
	if report.TraceStatus != "TRACE_VERIFIED" {
		t.Fatalf("trace status = %q, want TRACE_VERIFIED: %#v", report.TraceStatus, report.Checks)
	}
	if report.Readiness.ResearchEligibility != "INTERVAL_SPECIFIC_REVIEW_REQUIRED" || report.Readiness.StrictStrategyValidation != "NOT_ESTABLISHED" {
		t.Fatalf("trace changed research readiness: %#v", report.Readiness)
	}
	if err := VerifySeal(report); err != nil {
		t.Fatalf("sealed report did not verify: %v", err)
	}
}

func TestEvaluateDetectsArtifactHashMismatch(t *testing.T) {
	evidence := validEvidence()
	evidence.Artifact.FileSHA256 = strings.Repeat("9", 64)
	report, err := Evaluate(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if report.TraceStatus != "MISMATCH_DETECTED" {
		t.Fatalf("trace status = %q, want MISMATCH_DETECTED", report.TraceStatus)
	}
	if got := findCheck(report, "artifact_file_sha256_matches_binding").Status; got != StatusFail {
		t.Fatalf("artifact hash check = %q, want FAIL", got)
	}
}

func TestEvaluateMarksMissingLocalEvidenceNotChecked(t *testing.T) {
	evidence := validEvidence()
	evidence.Artifact = ArtifactEvidence{}
	evidence.Dataset = DatasetEvidence{}
	report, err := Evaluate(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if report.TraceStatus != "DATABASE_ONLY_PARTIAL" {
		t.Fatalf("trace status = %q, want DATABASE_ONLY_PARTIAL", report.TraceStatus)
	}
	if got := findCheck(report, "artifact_internal_integrity").Status; got != StatusNotChecked {
		t.Fatalf("artifact check = %q, want NOT_CHECKED", got)
	}
	if got := findCheck(report, "registered_dataset_identity_matches_binding").Status; got != StatusPass {
		t.Fatalf("database identity check = %q, want PASS", got)
	}
}

func TestEvaluateDetectsStrategyConfigurationMismatch(t *testing.T) {
	evidence := validEvidence()
	evidence.Artifact.StrategyConfigSHA256 = strings.Repeat("7", 64)
	report, err := Evaluate(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if report.TraceStatus != "MISMATCH_DETECTED" {
		t.Fatalf("trace status = %q, want MISMATCH_DETECTED", report.TraceStatus)
	}
	if got := findCheck(report, "artifact_strategy_config_matches_binding").Status; got != StatusFail {
		t.Fatalf("strategy config check = %q, want FAIL", got)
	}
}

func TestEvaluateDetectsSourceAndCoverageMismatch(t *testing.T) {
	evidence := validEvidence()
	evidence.Dataset.SourceFileSHA256 = strings.Repeat("8", 64)
	evidence.Registry.CoverageEnd = evidence.Registry.CoverageEnd.Add(time.Minute)
	report, err := Evaluate(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if report.TraceStatus != "MISMATCH_DETECTED" {
		t.Fatalf("trace status = %q, want MISMATCH_DETECTED", report.TraceStatus)
	}
	if findCheck(report, "source_csv_matches_manifest").Status != StatusFail {
		t.Fatal("source checksum mismatch was not detected")
	}
	if findCheck(report, "registered_coverage_matches_binding").Status != StatusFail {
		t.Fatal("registered coverage mismatch was not detected")
	}
}

func TestVerifySealRejectsMutation(t *testing.T) {
	report, err := Evaluate(validEvidence())
	if err != nil {
		t.Fatal(err)
	}
	report.Registry.CandleCount++
	if err := VerifySeal(report); err == nil {
		t.Fatal("mutated report unexpectedly passed its checksum")
	}
}

func TestWriteReportIsExclusiveAndPrivate(t *testing.T) {
	report, err := Evaluate(validEvidence())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "trace.json")
	if err := WriteReport(path, report); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadReport(path)
	if err != nil {
		t.Fatalf("read and verify saved report: %v", err)
	}
	if loaded.ReportSHA256 != report.ReportSHA256 {
		t.Fatal("saved report checksum changed after round-trip")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("report permissions = %o, want 600", info.Mode().Perm())
	}
	if err := WriteReport(path, report); err == nil {
		t.Fatal("second write unexpectedly overwrote existing report")
	}
}
