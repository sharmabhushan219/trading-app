package researchreport

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/coverageaudit"
	"trading-gate-offline-data-proof/internal/reproducibility"
	"trading-gate-offline-data-proof/internal/researchapproval"
	"trading-gate-offline-data-proof/internal/researchpipeline"
	"trading-gate-offline-data-proof/internal/robustness"
)

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}

func blockedPipeline() researchpipeline.Report {
	return researchpipeline.Report{
		SchemaVersion: 1, Status: researchpipeline.StatusBlocked, SelectedDataset: "base",
		EvaluationStatus: "NOT_STARTED",
		Approval: researchapproval.Report{SchemaVersion: 1, ApprovedDatasets: 0, BlockedDatasets: 1,
			Datasets: []researchapproval.DatasetDecision{{Name: "base", Status: researchapproval.StatusBlocked, DailyRows: 9, InstrumentCount: 3,
				Reasons: []string{"daily history is below the configured minimum"}}}},
		Limitations: []string{"exploratory research only"},
	}
}

func TestBuildConsolidatesBlockedPipelineAndIncompleteCoverage(t *testing.T) {
	dir := t.TempDir()
	pipelinePath := filepath.Join(dir, "pipeline.json")
	coveragePath := filepath.Join(dir, "coverage.json")
	writeJSON(t, pipelinePath, blockedPipeline())
	writeJSON(t, coveragePath, coverageaudit.Report{SchemaVersion: 1, Instruments: 1, SeriesCount: 1,
		Series:      []coverageaudit.Series{{Instrument: "SYNTH", Interval: "1m", Observed: 2, Expected: 10, Missing: 8, CoveragePercent: 20, Status: "INCOMPLETE"}},
		Limitations: []string{"fixture coverage only"}})

	report, err := Build(Config{PipelinePath: pipelinePath, CoveragePath: coveragePath})
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "BLOCKED_BY_RESEARCH_APPROVAL" {
		t.Fatalf("unexpected status: %s", report.Status)
	}
	if report.PipelineData.EvaluationStatus != "NOT_STARTED" {
		t.Fatalf("evaluation unexpectedly started: %s", report.PipelineData.EvaluationStatus)
	}
	if report.Coverage == nil || report.Coverage.Status != "INCOMPLETE" || report.Coverage.MissingCandles != 8 {
		t.Fatalf("unexpected coverage summary: %+v", report.Coverage)
	}
	if err := Verify(report); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "combined.json")
	if err := WriteReport(out, report); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadReport(out)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ReportSHA256 != report.ReportSHA256 {
		t.Fatal("report digest changed after write/read")
	}
	if err := WriteReport(out, report); err == nil {
		t.Fatal("expected no-overwrite protection")
	}
}

func TestBuildRejectsInconsistentApprovalCounts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipeline.json")
	p := blockedPipeline()
	p.Approval.BlockedDatasets = 0
	writeJSON(t, path, p)
	if _, err := Build(Config{PipelinePath: path}); err == nil {
		t.Fatal("expected approval count mismatch to fail")
	}
}

func TestReadReportDetectsTampering(t *testing.T) {
	dir := t.TempDir()
	pipelinePath := filepath.Join(dir, "pipeline.json")
	writeJSON(t, pipelinePath, blockedPipeline())
	r, err := Build(Config{PipelinePath: pipelinePath})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "combined.json")
	if err := WriteReport(path, r); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.Replace(b, []byte("BLOCKED_BY_RESEARCH_APPROVAL"), []byte("TAMPERED_BY_RESEARCH_GATE"), 1)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReport(path); err == nil {
		t.Fatal("expected tampered report to fail verification")
	}
}

func TestBuildLinksVerifiedRunRobustnessAndComparison(t *testing.T) {
	dir := t.TempDir()
	pipelinePath := filepath.Join(dir, "pipeline.json")
	runPath := filepath.Join(dir, "baseline-run.json")
	robustnessPath := filepath.Join(dir, "robustness.json")
	comparisonPath := filepath.Join(dir, "comparison.json")

	const datasetID = "sha256:synthetic-dataset"
	datasetSHA := strings.Repeat("a", 64)
	approvalSHA := ""
	configSHA := strings.Repeat("c", 64)
	inputSHA := strings.Repeat("d", 64)
	mode := "OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION"
	strategy := "stock-ath-breakout-1510"
	decision := researchapproval.DatasetDecision{Name: "base", DatasetID: datasetID, DatasetSHA256: datasetSHA,
		Integrity: "PASS", Status: researchapproval.StatusApproved, DailyRows: 250, InstrumentCount: 1}
	attribution := map[string]any{
		"available": true, "session_count": 1, "decision_candidate_count": 2, "order_count": 1,
		"fill_count": 1, "completed_trade_count": 0, "rejected_order_count": 0,
		"starting_cash_paise": int64(10000000), "ending_equity_paise": int64(10001000),
		"net_equity_change_paise": int64(1000), "realised_pnl_paise": int64(0),
		"unrealised_pnl_paise": int64(1000), "max_drawdown_percent": 0.1,
		"metric_basis": "synthetic marked-equity fixture",
	}
	evaluation := map[string]any{
		"code_version": "0.50", "mode": mode, "strategy": strategy,
		"strategy_config_sha256": configSHA, "validation_status": "NOT_ESTABLISHED",
		"dataset_provenance": map[string]any{"dataset_id": datasetID, "dataset_sha256": datasetSHA},
		"paper_simulation": map[string]any{
			"performance_attribution": attribution,
			"session_evidence":        []map[string]any{{"session_date": "2026-12-18", "status": "COMPLETED", "audit_status": "PASS", "causal_event_count": 4, "causal_batch_count": 2, "decisions": []any{map[string]any{"outcome": "CANDIDATE"}}, "orders_created": []any{map[string]any{"id": "order-1"}}, "fills": []any{map[string]any{"id": "fill-1"}}, "cash_ledger_entries": []any{}, "risk_events": []any{}}},
		},
	}
	evaluationJSON, err := json.Marshal(evaluation)
	if err != nil {
		t.Fatal(err)
	}
	pipeline := researchpipeline.Report{SchemaVersion: 1, Status: researchpipeline.StatusEvaluated,
		SelectedDataset: "base", EvaluationStatus: "COMPLETED", Evaluation: evaluationJSON,
		Approval: researchapproval.Report{SchemaVersion: 1, ApprovedDatasets: 1, BlockedDatasets: 0,
			Datasets: []researchapproval.DatasetDecision{decision}},
		Limitations: []string{"synthetic test fixture only"}}
	writeJSON(t, pipelinePath, pipeline)
	approvalSHA, err = approvalEvidenceFingerprint(pipeline.Approval)
	if err != nil {
		t.Fatal(err)
	}

	spec := reproducibility.RunSpec{DatasetID: datasetID, DatasetSHA256: datasetSHA, ApprovalSHA256: approvalSHA,
		StrategyName: strategy, StrategyConfigSHA256: configSHA, Mode: mode, CodeVersion: "0.50",
		SessionDates: []string{"2026-12-18"}, Inputs: []reproducibility.InputFingerprint{{Role: "instrument_master", SHA256: inputSHA}}}
	manifest, err := reproducibility.BuildManifest(spec, time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]any{
		"schema_version": 1, "selected_dataset": "base", "pipeline_status": researchpipeline.StatusEvaluated,
		"evaluation_status": "COMPLETED",
		"approval":          snapshotApproval(pipeline.Approval),
		"evaluation":        evaluation,
	}
	recordedJSON, err := json.Marshal(recorded)
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := reproducibility.BuildArtifact(manifest, recordedJSON)
	if err != nil {
		t.Fatal(err)
	}
	if err := reproducibility.WriteArtifact(runPath, baseline); err != nil {
		t.Fatal(err)
	}

	variantSpec := spec
	variantSpec.StrategyConfigSHA256 = strings.Repeat("e", 64)
	variantManifest, err := reproducibility.BuildManifest(variantSpec, time.Date(2026, 12, 27, 0, 1, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	variantRecorded := map[string]any{
		"schema_version": 1, "selected_dataset": "base", "pipeline_status": researchpipeline.StatusEvaluated,
		"evaluation_status": "COMPLETED",
		"approval":          snapshotApproval(pipeline.Approval),
		"evaluation": map[string]any{
			"code_version": "0.50", "mode": mode, "strategy": strategy,
			"strategy_config_sha256": variantSpec.StrategyConfigSHA256, "validation_status": "NOT_ESTABLISHED",
			"dataset_provenance": map[string]any{"dataset_id": datasetID, "dataset_sha256": datasetSHA},
			"paper_simulation": map[string]any{
				"performance_attribution": attribution,
				"session_evidence":        []map[string]any{{"session_date": "2026-12-18", "status": "COMPLETED", "audit_status": "PASS", "causal_event_count": 4, "causal_batch_count": 2, "decisions": []any{map[string]any{"outcome": "CANDIDATE"}}, "orders_created": []any{map[string]any{"id": "order-1"}}, "fills": []any{map[string]any{"id": "fill-1"}}, "cash_ledger_entries": []any{}, "risk_events": []any{}}},
			},
		},
	}
	variantJSON, err := json.Marshal(variantRecorded)
	if err != nil {
		t.Fatal(err)
	}
	variant, err := reproducibility.BuildArtifact(variantManifest, variantJSON)
	if err != nil {
		t.Fatal(err)
	}

	robust, err := robustness.BuildReport(baseline, []robustness.NamedArtifact{{Label: "quantity-variant", Artifact: variant}})
	if err != nil {
		t.Fatal(err)
	}
	if err := robustness.WriteReport(robustnessPath, robust); err != nil {
		t.Fatal(err)
	}
	comparison, err := reproducibility.Compare(baseline, baseline)
	if err != nil {
		t.Fatal(err)
	}
	if err := reproducibility.WriteComparison(comparisonPath, comparison); err != nil {
		t.Fatal(err)
	}

	report, err := Build(Config{PipelinePath: pipelinePath, RunPath: runPath, RobustnessPath: robustnessPath, ComparisonPath: comparisonPath})
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "CONSOLIDATED_WITH_ROBUSTNESS_EVIDENCE" {
		t.Fatalf("unexpected status %q", report.Status)
	}
	if !report.Run.Available || report.Run.Metrics.FillCount != 1 || len(report.Run.Sessions) != 1 || report.Run.Sessions[0].FillCount != 1 {
		t.Fatalf("run metrics missing: %+v", report.Run)
	}
	if !report.Robustness.Available || report.Robustness.ScenarioCount != 1 {
		t.Fatalf("robustness evidence missing: %+v", report.Robustness)
	}
	if !report.Comparison.Available || report.Comparison.Outcome != "REPRODUCIBLE_MATCH" {
		t.Fatalf("comparison evidence missing: %+v", report.Comparison)
	}
	if err := Verify(report); err != nil {
		t.Fatal(err)
	}

	// Even when dataset IDs match, changed evaluation evidence must not be
	// paired with an immutable run artifact created from the prior report.
	var mutatedEval map[string]any
	if err := json.Unmarshal(pipeline.Evaluation, &mutatedEval); err != nil {
		t.Fatal(err)
	}
	mutatedEval["strategy"] = "different-strategy-label"
	mutatedRaw, err := json.Marshal(mutatedEval)
	if err != nil {
		t.Fatal(err)
	}
	mutatedPipeline := pipeline
	mutatedPipeline.Evaluation = mutatedRaw
	mutatedPipelinePath := filepath.Join(dir, "pipeline-mutated-evaluation.json")
	writeJSON(t, mutatedPipelinePath, mutatedPipeline)
	if _, err := Build(Config{PipelinePath: mutatedPipelinePath, RunPath: runPath}); err == nil {
		t.Fatal("expected run/evaluation mismatch to be rejected")
	}
}
