package robustness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/reproducibility"
)

func TestBuildReportSortsScenariosAndCalculatesDescriptiveRanges(t *testing.T) {
	base := testArtifact(t, "c", 100, 1.5, 4)
	variantB := testArtifact(t, "e", 80, 2.5, 3)
	variantA := testArtifact(t, "d", 120, 1.0, 5)

	first, err := BuildReport(base, []NamedArtifact{{Label: "variant-b", Artifact: variantB}, {Label: "variant-a", Artifact: variantA}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildReport(base, []NamedArtifact{{Label: "variant-a", Artifact: variantA}, {Label: "variant-b", Artifact: variantB}})
	if err != nil {
		t.Fatal(err)
	}
	if first.ReportSHA256 != second.ReportSHA256 {
		t.Fatal("scenario ordering changed deterministic report fingerprint")
	}
	if got := first.Scenarios[0].Label; got != "variant-a" {
		t.Fatalf("scenarios are not sorted by label: first=%q", got)
	}
	if got := first.MetricRanges.NetEquityChange; !got.Available || got.Minimum != 80 || got.Median != 100 || got.Maximum != 120 || got.Spread != 40 {
		t.Fatalf("unexpected net-equity range: %+v", got)
	}
	if got := first.MetricRanges.MaximumDrawdown; !got.Available || got.Minimum != 1 || got.Median != 1.5 || got.Maximum != 2.5 || got.Spread != 1.5 {
		t.Fatalf("unexpected drawdown range: %+v", got)
	}
	if err := VerifyReport(first); err != nil {
		t.Fatalf("VerifyReport: %v", err)
	}
}

func TestBuildReportRejectsUncontrolledChanges(t *testing.T) {
	base := testArtifact(t, "c", 100, 1, 2)

	tests := []struct {
		name  string
		other reproducibility.Artifact
		want  string
	}{
		{"dataset", testArtifactWith(t, "d", 100, 1, 2, func(s *reproducibility.RunSpec) { s.DatasetID = "another-dataset" }), "changes dataset"},
		{"approval", testArtifactWith(t, "d", 100, 1, 2, func(s *reproducibility.RunSpec) { s.ApprovalSHA256 = strings.Repeat("f", 64) }), "approval evidence"},
		{"session-window", testArtifactWith(t, "d", 100, 1, 2, func(s *reproducibility.RunSpec) { s.SessionDates = []string{"2026-12-18"} }), "evaluation sessions"},
		{"input-file", testArtifactWith(t, "d", 100, 1, 2, func(s *reproducibility.RunSpec) { s.Inputs[0].SHA256 = strings.Repeat("f", 64) }), "input fingerprints"},
		{"same-config", testArtifact(t, "c", 110, 1, 2), "repeats an existing run identity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuildReport(base, []NamedArtifact{{Label: "case", Artifact: tt.other}})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestBuildReportRejectsTamperedArtifactAndDuplicateLabels(t *testing.T) {
	base := testArtifact(t, "c", 100, 1, 2)
	variant := testArtifact(t, "d", 110, 1, 3)
	variant.Result = json.RawMessage(`{"tampered":true}`)
	if _, err := BuildReport(base, []NamedArtifact{{Label: "changed", Artifact: variant}}); err == nil {
		t.Fatal("expected tampered artifact to be rejected")
	}
	variant = testArtifact(t, "d", 110, 1, 3)
	if _, err := BuildReport(base, []NamedArtifact{{Label: "same", Artifact: variant}, {Label: "same", Artifact: testArtifact(t, "e", 90, 2, 1)}}); err == nil {
		t.Fatal("expected duplicate labels to be rejected")
	}
}

func TestVerifyReportDetectsTampering(t *testing.T) {
	report, err := BuildReport(testArtifact(t, "c", 100, 1, 2), []NamedArtifact{{Label: "variant", Artifact: testArtifact(t, "d", 110, 2, 3)}})
	if err != nil {
		t.Fatal(err)
	}
	report.Scenarios[0].Summary.FillCount++
	if err := VerifyReport(report); err == nil {
		t.Fatal("expected modified report to fail integrity check")
	}
}

func TestWriteReportDoesNotOverwrite(t *testing.T) {
	report, err := BuildReport(testArtifact(t, "c", 100, 1, 2), []NamedArtifact{{Label: "variant", Artifact: testArtifact(t, "d", 110, 2, 3)}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "nested", "report.json")
	if err := WriteReport(path, report); err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(path, report); err == nil {
		t.Fatal("expected overwrite to be refused")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("report missing: %v", err)
	}
}

func testArtifact(t *testing.T, configMarker string, netEquity int64, drawdown float64, fills int) reproducibility.Artifact {
	t.Helper()
	return testArtifactWith(t, configMarker, netEquity, drawdown, fills, nil)
}

func testArtifactWith(t *testing.T, configMarker string, netEquity int64, drawdown float64, fills int, mutate func(*reproducibility.RunSpec)) reproducibility.Artifact {
	t.Helper()
	spec := reproducibility.RunSpec{
		DatasetID:            "sha256:" + strings.Repeat("a", 64),
		DatasetSHA256:        strings.Repeat("a", 64),
		ApprovalSHA256:       strings.Repeat("b", 64),
		StrategyName:         "stock-ath-breakout-1510",
		StrategyConfigSHA256: strings.Repeat(configMarker, 64),
		Mode:                 "OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION",
		CodeVersion:          "0.50",
		SessionDates:         []string{"2026-12-17", "2026-12-18"},
		Inputs: []reproducibility.InputFingerprint{
			{Role: "instrument_master", SHA256: strings.Repeat("1", 64)},
			{Role: "daily_history", SHA256: strings.Repeat("2", 64)},
		},
	}
	if mutate != nil {
		mutate(&spec)
	}
	manifest, err := reproducibility.BuildManifest(spec, time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("BuildManifest: %v", err)
	}
	result, err := json.Marshal(map[string]any{
		"paper_simulation": map[string]any{
			"performance_attribution": map[string]any{
				"session_count":            2,
				"decision_candidate_count": fills + 2,
				"order_count":              fills + 1,
				"fill_count":               fills,
				"completed_trade_count":    fills - 1,
				"rejected_order_count":     1,
				"starting_cash_paise":      100000,
				"ending_equity_paise":      100000 + netEquity,
				"net_equity_change_paise":  netEquity,
				"realised_pnl_paise":       netEquity / 2,
				"unrealised_pnl_paise":     netEquity - netEquity/2,
				"max_drawdown_percent":     drawdown,
				"metric_basis":             "synthetic fixture metrics",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := reproducibility.BuildArtifact(manifest, result)
	if err != nil {
		t.Fatalf("BuildArtifact: %v", err)
	}
	return artifact
}
