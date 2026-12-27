package researchreport

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"trading-gate-offline-data-proof/internal/coverageaudit"
	"trading-gate-offline-data-proof/internal/reproducibility"
	"trading-gate-offline-data-proof/internal/researchapproval"
	"trading-gate-offline-data-proof/internal/researchpipeline"
	"trading-gate-offline-data-proof/internal/robustness"
)

const maxArtifactBytes = 64 << 20

// Build reads, validates, cross-links, and summarizes the supplied evidence.
// It never runs a strategy or changes an input artifact.
func Build(cfg Config) (Report, error) {
	if strings.TrimSpace(cfg.PipelinePath) == "" {
		return Report{}, errors.New("pipeline report path is required")
	}
	pipelineRaw, pipelineRef, err := readJSONFile(cfg.PipelinePath, "STRUCTURE_VALIDATED_UNSEALED_JSON")
	if err != nil {
		return Report{}, fmt.Errorf("pipeline report: %w", err)
	}
	var pipeline researchpipeline.Report
	if err := decodeStrict(pipelineRaw, &pipeline); err != nil {
		return Report{}, fmt.Errorf("decode pipeline report: %w", err)
	}
	pipelineData, selectedDecision, err := summarizePipeline(pipeline)
	if err != nil {
		return Report{}, err
	}

	r := Report{
		SchemaVersion: SchemaVersion,
		Validation:    "NOT_ESTABLISHED",
		Pipeline:      pipelineRef,
		PipelineData:  pipelineData,
		Findings:      []string{},
		Limitations: []string{
			"strategy validation remains NOT_ESTABLISHED; consolidated evidence is not proof of predictive value or future performance",
			"pipeline and coverage JSON reports are structurally validated and byte-fingerprinted, but are not digitally signed",
			"coverage evidence is a separate report and is not cryptographically bound to the selected dataset unless independently reconciled by the operator",
			"coverage is limited to the explicit calendar and intervals supplied to the coverage audit",
			"SHA-256 establishes local byte identity, not source authenticity, publisher identity, or exchange authority",
			"performance attribution reflects the simulator's documented fill, cost, and marking assumptions",
			"offline historical research and paper simulation only; no broker, live feed, credentials, derivatives, or external orders",
		},
	}

	if cfg.CoveragePath != "" {
		raw, ref, readErr := readJSONFile(cfg.CoveragePath, "STRUCTURE_VALIDATED_UNSEALED_JSON")
		if readErr != nil {
			return Report{}, fmt.Errorf("coverage report: %w", readErr)
		}
		var coverage coverageaudit.Report
		if decodeErr := decodeStrict(raw, &coverage); decodeErr != nil {
			return Report{}, fmt.Errorf("decode coverage report: %w", decodeErr)
		}
		summary, summarizeErr := summarizeCoverage(coverage)
		if summarizeErr != nil {
			return Report{}, summarizeErr
		}
		r.CoverageRef, r.Coverage = ref, &summary
	}

	var runArtifact *reproducibility.Artifact
	if cfg.RunPath != "" {
		artifact, ref, runErr := readRunArtifact(cfg.RunPath)
		if runErr != nil {
			return Report{}, fmt.Errorf("run artifact: %w", runErr)
		}
		if err := verifyRunMatchesPipeline(artifact, pipeline, selectedDecision); err != nil {
			return Report{}, fmt.Errorf("run artifact does not match pipeline evidence: %w", err)
		}
		metrics, compareErr := reproducibility.Compare(artifact, artifact)
		if compareErr != nil {
			return Report{}, compareErr
		}
		sessions, sessionErr := summarizeRunSessions(artifact)
		if sessionErr != nil {
			return Report{}, fmt.Errorf("run session evidence: %w", sessionErr)
		}
		r.RunRef = ref
		r.Run = RunSummary{Available: true, RunID: artifact.Manifest.RunID, ResultSHA256: artifact.ResultSHA256,
			DatasetID: artifact.Manifest.Spec.DatasetID, DatasetSHA256: artifact.Manifest.Spec.DatasetSHA256,
			ApprovalSHA256: artifact.Manifest.Spec.ApprovalSHA256, Strategy: artifact.Manifest.Spec.StrategyName,
			StrategyConfigSHA256: artifact.Manifest.Spec.StrategyConfigSHA256, CodeVersion: artifact.Manifest.Spec.CodeVersion,
			SessionDates: append([]string(nil), artifact.Manifest.Spec.SessionDates...), Sessions: sessions, Metrics: metrics.LeftSummary}
		runArtifact = &artifact
	}

	if cfg.RobustnessPath != "" {
		if runArtifact == nil {
			return Report{}, errors.New("--run is required when consolidating a robustness report so its baseline/scenario linkage can be verified")
		}
		raw, ref, readErr := readJSONFile(cfg.RobustnessPath, "REPORT_SHA256_VERIFIED")
		if readErr != nil {
			return Report{}, fmt.Errorf("robustness report: %w", readErr)
		}
		var robust robustness.Report
		if decodeErr := decodeStrict(raw, &robust); decodeErr != nil {
			return Report{}, fmt.Errorf("decode robustness report: %w", decodeErr)
		}
		if verifyErr := robustness.VerifyReport(robust); verifyErr != nil {
			return Report{}, fmt.Errorf("verify robustness report: %w", verifyErr)
		}
		if !robustnessContainsRun(robust, runArtifact.Manifest.RunID) {
			return Report{}, errors.New("run artifact is not the baseline or a scenario in the supplied robustness report")
		}
		r.RobustnessRef = ref
		r.Robustness = RobustnessSummary{Available: true, Status: robust.Status, ReportSHA256: robust.ReportSHA256,
			BaselineRunID: robust.Baseline.RunID, ScenarioCount: len(robust.Scenarios), ComparisonDimension: robust.ComparisonDimension}
	}

	if cfg.ComparisonPath != "" {
		if runArtifact == nil {
			return Report{}, errors.New("--run is required when consolidating a run comparison so its linkage can be verified")
		}
		raw, ref, readErr := readJSONFile(cfg.ComparisonPath, "STRUCTURE_VALIDATED_UNSEALED_JSON")
		if readErr != nil {
			return Report{}, fmt.Errorf("comparison report: %w", readErr)
		}
		var comparison reproducibility.Comparison
		if decodeErr := decodeStrict(raw, &comparison); decodeErr != nil {
			return Report{}, fmt.Errorf("decode comparison report: %w", decodeErr)
		}
		if err := validateComparison(comparison, runArtifact.Manifest.RunID); err != nil {
			return Report{}, err
		}
		r.CompareRef = ref
		r.Comparison = ComparisonSummary{Available: true, Outcome: comparison.Outcome, LeftRunID: comparison.LeftRunID,
			RightRunID: comparison.RightRunID, SameRunIdentity: comparison.SameRunIdentity, SameResult: comparison.SameResult,
			ChangedDimensions: append([]string(nil), comparison.ChangedDimensions...), MetricDelta: comparison.MetricDelta}
	}

	r.Findings = buildFindings(r)
	r.Status = deriveStatus(r, selectedDecision)
	if err := seal(&r); err != nil {
		return Report{}, err
	}
	return r, nil
}

func summarizePipeline(p researchpipeline.Report) (PipelineSummary, *researchapproval.DatasetDecision, error) {
	if p.SchemaVersion != 1 {
		return PipelineSummary{}, nil, fmt.Errorf("unsupported pipeline schema version %d", p.SchemaVersion)
	}
	if p.SelectedDataset == "" {
		return PipelineSummary{}, nil, errors.New("pipeline report has no selected dataset")
	}
	if p.Approval.SchemaVersion != 1 {
		return PipelineSummary{}, nil, fmt.Errorf("unsupported approval schema version %d", p.Approval.SchemaVersion)
	}
	if p.Status != researchpipeline.StatusBlocked && p.Status != researchpipeline.StatusEvaluated && p.Status != researchpipeline.StatusNotRun {
		return PipelineSummary{}, nil, fmt.Errorf("unknown pipeline status %q", p.Status)
	}
	if p.EvaluationStatus != "NOT_STARTED" && p.EvaluationStatus != "NOT_CONFIGURED" && p.EvaluationStatus != "COMPLETED" {
		return PipelineSummary{}, nil, fmt.Errorf("unknown pipeline evaluation status %q", p.EvaluationStatus)
	}
	if p.Status == researchpipeline.StatusEvaluated && p.EvaluationStatus != "COMPLETED" {
		return PipelineSummary{}, nil, errors.New("evaluated pipeline does not have COMPLETED evaluation status")
	}
	if p.Status == researchpipeline.StatusBlocked && p.EvaluationStatus != "NOT_STARTED" {
		return PipelineSummary{}, nil, errors.New("blocked pipeline must show NOT_STARTED evaluation")
	}
	if p.Status == researchpipeline.StatusNotRun && p.EvaluationStatus != "NOT_CONFIGURED" {
		return PipelineSummary{}, nil, errors.New("approved-but-not-run pipeline must show NOT_CONFIGURED evaluation")
	}
	if p.Approval.ApprovedDatasets+p.Approval.BlockedDatasets != len(p.Approval.Datasets) {
		return PipelineSummary{}, nil, errors.New("approval dataset counts do not match the approval decisions")
	}
	var selected *researchapproval.DatasetDecision
	seen := map[string]bool{}
	approved, blocked := 0, 0
	for i := range p.Approval.Datasets {
		d := &p.Approval.Datasets[i]
		if d.Name == "" || seen[d.Name] {
			return PipelineSummary{}, nil, errors.New("approval report contains an empty or duplicate dataset name")
		}
		seen[d.Name] = true
		switch d.Status {
		case researchapproval.StatusApproved:
			approved++
		case researchapproval.StatusBlocked:
			blocked++
		default:
			return PipelineSummary{}, nil, fmt.Errorf("dataset %q has unknown approval status %q", d.Name, d.Status)
		}
		if d.Name == p.SelectedDataset {
			selected = d
		}
	}
	if approved != p.Approval.ApprovedDatasets || blocked != p.Approval.BlockedDatasets {
		return PipelineSummary{}, nil, errors.New("approval counts do not match individual dataset statuses")
	}
	if selected == nil {
		return PipelineSummary{}, nil, errors.New("selected dataset is absent from approval decisions")
	}
	if p.Status == researchpipeline.StatusBlocked && selected.Status != researchapproval.StatusBlocked {
		return PipelineSummary{}, nil, errors.New("pipeline says blocked but selected dataset is approved")
	}
	if p.Status != researchpipeline.StatusBlocked && selected.Status != researchapproval.StatusApproved {
		return PipelineSummary{}, nil, errors.New("pipeline proceeded without selected dataset approval")
	}
	summary := PipelineSummary{Status: p.Status, SelectedDataset: p.SelectedDataset, EvaluationStatus: p.EvaluationStatus,
		Approval: ApprovalSummary{DatasetCount: len(p.Approval.Datasets), ApprovedCount: approved, BlockedCount: blocked,
			SelectedStatus: selected.Status, SelectedReasons: append([]string(nil), selected.Reasons...)},
		Limitations: append([]string(nil), p.Limitations...)}
	return summary, selected, nil
}

func summarizeCoverage(c coverageaudit.Report) (CoverageSummary, error) {
	if c.SchemaVersion != 1 {
		return CoverageSummary{}, fmt.Errorf("unsupported coverage schema version %d", c.SchemaVersion)
	}
	if c.SeriesCount != len(c.Series) || c.IssueCount != len(c.Issues) {
		return CoverageSummary{}, errors.New("coverage report counts do not match their detail arrays")
	}
	if c.Instruments < 0 || c.SeriesCount < 0 || c.IssueCount < 0 {
		return CoverageSummary{}, errors.New("coverage report contains negative counts")
	}
	s := CoverageSummary{Instruments: c.Instruments, SeriesCount: c.SeriesCount, IssueCount: c.IssueCount,
		Series: append([]coverageaudit.Series(nil), c.Series...), Limitations: append([]string(nil), c.Limitations...)}
	for _, item := range c.Series {
		if item.Instrument == "" || item.Interval == "" || item.Observed < 0 || item.Expected < 0 || item.Missing < 0 || item.Unexpected < 0 {
			return CoverageSummary{}, errors.New("coverage series has missing identity or negative counts")
		}
		s.ExpectedCandles += item.Expected
		s.ObservedCandles += item.Observed
		s.MissingCandles += item.Missing
		switch item.Status {
		case "COMPLETE_WITHIN_DECLARED_CALENDAR":
			s.CompleteSeries++
		case "INCOMPLETE", "INCOMPLETE_PERIOD_COVERAGE":
			s.IncompleteSeries++
		case "UNSUPPORTED_INTERVAL_EXPECTED_COUNT_UNKNOWN", "OBSERVED_ONLY", "PERIOD_PRESENCE_ONLY_AGGREGATION_NOT_VERIFIED":
			s.UnsupportedSeries++
		default:
			return CoverageSummary{}, fmt.Errorf("coverage series %s/%s has unknown status %q", item.Instrument, item.Interval, item.Status)
		}
	}
	switch {
	case s.IssueCount > 0:
		s.Status = "QUALITY_ISSUES_PRESENT"
	case s.IncompleteSeries > 0:
		s.Status = "INCOMPLETE"
	case s.UnsupportedSeries > 0:
		s.Status = "PARTIALLY_ASSESSED"
	case s.SeriesCount == 0:
		s.Status = "NO_SERIES"
	default:
		s.Status = "COMPLETE_WITHIN_DECLARED_CALENDAR"
	}
	return s, nil
}

type approvalSnapshot struct {
	SchemaVersion            int                                 `json:"schema_version"`
	ApprovalPolicy           string                              `json:"approval_policy"`
	AutomaticDataSelection   string                              `json:"automatic_data_selection"`
	CandleMutation           string                              `json:"candle_mutation"`
	StrictStrategyValidation string                              `json:"strict_strategy_validation"`
	Datasets                 []researchapproval.DatasetDecision  `json:"datasets"`
	Conflicts                []researchapproval.ConflictDecision `json:"conflicts"`
	ReviewEventsVerified     int                                 `json:"review_events_verified"`
	ApprovedDatasets         int                                 `json:"approved_datasets"`
	BlockedDatasets          int                                 `json:"blocked_datasets"`
	Limitations              []string                            `json:"limitations"`
}

func snapshotApproval(report researchapproval.Report) approvalSnapshot {
	datasets := append([]researchapproval.DatasetDecision(nil), report.Datasets...)
	for i := range datasets {
		// tgrunrecord excludes local paths and wall-clock generation time from
		// the portable approval-evidence fingerprint.
		datasets[i].DatasetPath = ""
	}
	return approvalSnapshot{
		SchemaVersion: report.SchemaVersion, ApprovalPolicy: report.ApprovalPolicy,
		AutomaticDataSelection: report.AutomaticDataSelection, CandleMutation: report.CandleMutation,
		StrictStrategyValidation: report.StrictStrategyValidation, Datasets: datasets,
		Conflicts:            append([]researchapproval.ConflictDecision(nil), report.Conflicts...),
		ReviewEventsVerified: report.ReviewEventsVerified, ApprovedDatasets: report.ApprovedDatasets,
		BlockedDatasets: report.BlockedDatasets, Limitations: append([]string(nil), report.Limitations...),
	}
}

func approvalEvidenceFingerprint(report researchapproval.Report) (string, error) {
	raw, err := json.Marshal(snapshotApproval(report))
	if err != nil {
		return "", err
	}
	return reproducibility.FingerprintJSON(raw)
}

type sessionEvidenceRecord struct {
	SessionDate        string            `json:"session_date"`
	Status             string            `json:"status"`
	AuditStatus        string            `json:"audit_status"`
	CausalEventCount   int               `json:"causal_event_count"`
	CausalBatchCount   int               `json:"causal_batch_count"`
	StartingCash       int64             `json:"starting_cash_paise"`
	EndingCash         int64             `json:"ending_cash_paise"`
	StartingEquity     int64             `json:"starting_equity_paise"`
	EndingEquity       int64             `json:"ending_equity_paise"`
	NetEquityChange    int64             `json:"net_equity_change_paise"`
	RealisedPnLChange  int64             `json:"realised_pnl_change_paise"`
	UnrealisedPnLAtEnd int64             `json:"unrealised_pnl_at_end_paise"`
	Decisions          []json.RawMessage `json:"decisions"`
	OrdersCreated      []json.RawMessage `json:"orders_created"`
	Fills              []json.RawMessage `json:"fills"`
	LedgerEntries      []json.RawMessage `json:"cash_ledger_entries"`
	RiskEvents         []json.RawMessage `json:"risk_events"`
}

type recordedResult struct {
	SelectedDataset  string `json:"selected_dataset"`
	PipelineStatus   string `json:"pipeline_status"`
	EvaluationStatus string `json:"evaluation_status"`
	Approval         struct {
		Datasets []researchapproval.DatasetDecision `json:"datasets"`
	} `json:"approval"`
	Evaluation struct {
		CodeVersion          string `json:"code_version"`
		Mode                 string `json:"mode"`
		Strategy             string `json:"strategy"`
		StrategyConfigSHA256 string `json:"strategy_config_sha256"`
		ValidationStatus     string `json:"validation_status"`
		Dataset              struct {
			DatasetID     string `json:"dataset_id"`
			DatasetSHA256 string `json:"dataset_sha256"`
		} `json:"dataset_provenance"`
		PaperSimulation struct {
			SessionEvidence []sessionEvidenceRecord `json:"session_evidence"`
		} `json:"paper_simulation"`
	} `json:"evaluation"`
}

func summarizeRunSessions(a reproducibility.Artifact) ([]SessionSummary, error) {
	var recorded recordedResult
	if err := json.Unmarshal(a.Result, &recorded); err != nil {
		return nil, err
	}
	evidence := recorded.Evaluation.PaperSimulation.SessionEvidence
	if len(evidence) != len(a.Manifest.Spec.SessionDates) || len(evidence) == 0 {
		return nil, errors.New("session evidence count does not match run manifest session dates")
	}
	out := make([]SessionSummary, 0, len(evidence))
	for i, e := range evidence {
		if e.SessionDate != a.Manifest.Spec.SessionDates[i] || e.Status == "" || e.AuditStatus == "" || e.CausalEventCount < 0 || e.CausalBatchCount < 0 {
			return nil, fmt.Errorf("session evidence %d has invalid date, status, or counts", i+1)
		}
		out = append(out, SessionSummary{SessionDate: e.SessionDate, Status: e.Status, AuditStatus: e.AuditStatus,
			CausalEventCount: e.CausalEventCount, CausalBatchCount: e.CausalBatchCount,
			DecisionCount: len(e.Decisions), OrdersCreated: len(e.OrdersCreated), FillCount: len(e.Fills),
			LedgerEntryCount: len(e.LedgerEntries), RiskEventCount: len(e.RiskEvents),
			StartingCashPaise: e.StartingCash, EndingCashPaise: e.EndingCash,
			StartingEquityPaise: e.StartingEquity, EndingEquityPaise: e.EndingEquity,
			NetEquityChangePaise: e.NetEquityChange, RealisedPnLChangePaise: e.RealisedPnLChange,
			UnrealisedPnLAtEndPaise: e.UnrealisedPnLAtEnd})
	}
	return out, nil
}

func verifyRunMatchesPipeline(a reproducibility.Artifact, p researchpipeline.Report, decision *researchapproval.DatasetDecision) error {
	if p.Status != researchpipeline.StatusEvaluated || p.EvaluationStatus != "COMPLETED" || len(p.Evaluation) == 0 {
		return errors.New("run artifact supplied for a pipeline without a completed approved evaluation")
	}
	var recorded recordedResult
	if err := json.Unmarshal(a.Result, &recorded); err != nil {
		return fmt.Errorf("decode recorded run result: %w", err)
	}
	if recorded.SelectedDataset != p.SelectedDataset || recorded.PipelineStatus != p.Status || recorded.EvaluationStatus != p.EvaluationStatus {
		return errors.New("selected dataset or pipeline status differs from the supplied pipeline report")
	}
	approvalHash, err := approvalEvidenceFingerprint(p.Approval)
	if err != nil {
		return fmt.Errorf("fingerprint pipeline approval evidence: %w", err)
	}
	if !strings.EqualFold(approvalHash, a.Manifest.Spec.ApprovalSHA256) {
		return errors.New("run manifest approval-evidence fingerprint does not match the supplied pipeline report")
	}
	var resultRoot map[string]json.RawMessage
	if err := json.Unmarshal(a.Result, &resultRoot); err != nil {
		return fmt.Errorf("decode run result envelope: %w", err)
	}
	resultApproval, ok := resultRoot["approval"]
	if !ok {
		return errors.New("run result is missing its approval evidence snapshot")
	}
	resultApprovalHash, err := reproducibility.FingerprintJSON(resultApproval)
	if err != nil {
		return fmt.Errorf("fingerprint run approval evidence: %w", err)
	}
	if !strings.EqualFold(resultApprovalHash, a.Manifest.Spec.ApprovalSHA256) {
		return errors.New("run result approval snapshot does not match its manifest approval fingerprint")
	}
	if decision.Status != researchapproval.StatusApproved || decision.DatasetID != a.Manifest.Spec.DatasetID || !strings.EqualFold(decision.DatasetSHA256, a.Manifest.Spec.DatasetSHA256) {
		return errors.New("run manifest dataset does not match the approved pipeline decision")
	}
	if recorded.Evaluation.Dataset.DatasetID != a.Manifest.Spec.DatasetID || !strings.EqualFold(recorded.Evaluation.Dataset.DatasetSHA256, a.Manifest.Spec.DatasetSHA256) {
		return errors.New("run result dataset provenance does not match its manifest")
	}
	if recorded.Evaluation.Strategy != a.Manifest.Spec.StrategyName || recorded.Evaluation.StrategyConfigSHA256 != a.Manifest.Spec.StrategyConfigSHA256 || recorded.Evaluation.Mode != a.Manifest.Spec.Mode || recorded.Evaluation.CodeVersion != a.Manifest.Spec.CodeVersion {
		return errors.New("run result strategy/configuration/mode/version does not match its manifest")
	}
	if recorded.Evaluation.ValidationStatus != "NOT_ESTABLISHED" {
		return errors.New("run result has an unexpected strategy-validation status")
	}
	if _, err := summarizeRunSessions(a); err != nil {
		return err
	}
	// tgrunrecord deliberately strips the machine-specific dataset path from
	// the evaluation snapshot. Normalize only that field, then compare every
	// remaining evaluation field through the same typed schema.
	var pipelineEvaluation researchpipeline.MultiSessionStockEvaluation
	if err := json.Unmarshal(p.Evaluation, &pipelineEvaluation); err != nil {
		return fmt.Errorf("decode pipeline evaluation: %w", err)
	}
	var runEnvelope struct {
		Evaluation json.RawMessage `json:"evaluation"`
	}
	if err := json.Unmarshal(a.Result, &runEnvelope); err != nil {
		return fmt.Errorf("decode recorded evaluation envelope: %w", err)
	}
	var runEvaluation researchpipeline.MultiSessionStockEvaluation
	if err := json.Unmarshal(runEnvelope.Evaluation, &runEvaluation); err != nil {
		return fmt.Errorf("decode recorded evaluation: %w", err)
	}
	pipelineEvaluation.Dataset.DatasetPath = ""
	runEvaluation.Dataset.DatasetPath = ""
	pipelineJSON, err := json.Marshal(pipelineEvaluation)
	if err != nil {
		return err
	}
	runJSON, err := json.Marshal(runEvaluation)
	if err != nil {
		return err
	}
	pipelineEvaluationHash, err := reproducibility.FingerprintJSON(pipelineJSON)
	if err != nil {
		return err
	}
	runEvaluationHash, err := reproducibility.FingerprintJSON(runJSON)
	if err != nil {
		return err
	}
	if !strings.EqualFold(pipelineEvaluationHash, runEvaluationHash) {
		return errors.New("run artifact evaluation does not match the complete evaluation embedded in the supplied pipeline report")
	}
	approvedInRun := false
	for _, d := range recorded.Approval.Datasets {
		if d.Name == p.SelectedDataset && d.Status == researchapproval.StatusApproved && d.DatasetID == a.Manifest.Spec.DatasetID && strings.EqualFold(d.DatasetSHA256, a.Manifest.Spec.DatasetSHA256) {
			approvedInRun = true
			break
		}
	}
	if !approvedInRun {
		return errors.New("run artifact does not preserve the matching approved dataset decision")
	}
	return nil
}

func readRunArtifact(path string) (reproducibility.Artifact, ArtifactReference, error) {
	a, err := reproducibility.ReadArtifact(path)
	if err != nil {
		return reproducibility.Artifact{}, ArtifactReference{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return reproducibility.Artifact{}, ArtifactReference{}, err
	}
	d := sha256.Sum256(b)
	return a, ArtifactReference{Present: true, FileName: filepath.Base(path), FileSHA256: hex.EncodeToString(d[:]), Verification: "RUN_ID_AND_RESULT_SHA256_VERIFIED"}, nil
}

func robustnessContainsRun(r robustness.Report, runID string) bool {
	if r.Baseline.RunID == runID {
		return true
	}
	for _, s := range r.Scenarios {
		if s.RunID == runID {
			return true
		}
	}
	return false
}

func validateComparison(c reproducibility.Comparison, runID string) error {
	if c.SchemaVersion != reproducibility.SchemaVersion || c.LeftRunID == "" || c.RightRunID == "" {
		return errors.New("comparison report has missing run identities or unsupported schema")
	}
	if c.Outcome != "REPRODUCIBLE_MATCH" && c.Outcome != "SAME_INPUTS_DIFFERENT_OUTPUT" && c.Outcome != "DIFFERENT_INPUTS_OR_CONFIGURATION" {
		return fmt.Errorf("unknown comparison outcome %q", c.Outcome)
	}
	if c.Outcome == "REPRODUCIBLE_MATCH" && (!c.SameRunIdentity || !c.SameResult) {
		return errors.New("comparison outcome conflicts with identity/result flags")
	}
	if c.Outcome == "SAME_INPUTS_DIFFERENT_OUTPUT" && (!c.SameRunIdentity || c.SameResult) {
		return errors.New("comparison outcome conflicts with identity/result flags")
	}
	if c.Outcome == "DIFFERENT_INPUTS_OR_CONFIGURATION" && c.SameRunIdentity {
		return errors.New("comparison outcome conflicts with run identity flag")
	}
	if c.LeftRunID != runID && c.RightRunID != runID {
		return errors.New("comparison does not reference the supplied run artifact")
	}
	return nil
}

func buildFindings(r Report) []string {
	findings := []string{}
	if r.PipelineData.Approval.SelectedStatus == researchapproval.StatusBlocked {
		findings = append(findings, "selected dataset is BLOCKED; strategy evaluation was not started")
	}
	if r.PipelineData.EvaluationStatus == "COMPLETED" {
		findings = append(findings, "approval-gated multi-session strategy evaluation is recorded in the pipeline report")
	} else {
		findings = append(findings, "no completed strategy evaluation is present in the pipeline report")
	}
	if r.Coverage != nil {
		findings = append(findings, fmt.Sprintf("coverage assessment: %s (%d/%d series complete; %d issues; %d missing expected candles)", r.Coverage.Status, r.Coverage.CompleteSeries, r.Coverage.SeriesCount, r.Coverage.IssueCount, r.Coverage.MissingCandles))
	}
	if r.Run.Available {
		findings = append(findings, fmt.Sprintf("immutable run evidence verified across %d chronological session(s)", len(r.Run.Sessions)))
	}
	if r.Robustness.Available {
		findings = append(findings, fmt.Sprintf("descriptive robustness evidence includes %d configuration scenario(s)", r.Robustness.ScenarioCount))
	}
	if r.Comparison.Available {
		findings = append(findings, "run comparison evidence is linked to the consolidated run artifact")
	}
	return findings
}

func deriveStatus(r Report, selected *researchapproval.DatasetDecision) string {
	if selected.Status == researchapproval.StatusBlocked {
		return "BLOCKED_BY_RESEARCH_APPROVAL"
	}
	if r.PipelineData.EvaluationStatus != "COMPLETED" {
		return "APPROVED_EVALUATION_NOT_COMPLETED"
	}
	if r.Coverage != nil && r.Coverage.Status != "COMPLETE_WITHIN_DECLARED_CALENDAR" {
		return "CONSOLIDATED_WITH_DATA_QUALITY_LIMITATIONS"
	}
	if !r.Run.Available {
		return "EVALUATION_NOT_RECORDED_AS_IMMUTABLE_RUN"
	}
	if r.Robustness.Available {
		return "CONSOLIDATED_WITH_ROBUSTNESS_EVIDENCE"
	}
	return "CONSOLIDATED_WITH_RUN_EVIDENCE"
}

func readJSONFile(path, verification string) (json.RawMessage, ArtifactReference, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, ArtifactReference{}, err
	}
	if len(b) == 0 || len(b) > maxArtifactBytes {
		return nil, ArtifactReference{}, fmt.Errorf("file must be between 1 byte and %d bytes", maxArtifactBytes)
	}
	if !json.Valid(b) {
		return nil, ArtifactReference{}, errors.New("file is not valid JSON")
	}
	d := sha256.Sum256(b)
	return append(json.RawMessage(nil), b...), ArtifactReference{Present: true, FileName: filepath.Base(path), FileSHA256: hex.EncodeToString(d[:]), Verification: verification}, nil
}

func decodeStrict(raw []byte, target any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}

func seal(r *Report) error {
	r.ReportSHA256 = ""
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	d := sha256.Sum256(b)
	r.ReportSHA256 = hex.EncodeToString(d[:])
	return nil
}

// Verify checks the consolidated report's own digest and high-level invariants.
func Verify(r Report) error {
	if r.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported consolidated report schema version %d", r.SchemaVersion)
	}
	if r.Validation != "NOT_ESTABLISHED" {
		return errors.New("strategy validation must remain NOT_ESTABLISHED")
	}
	if !r.Pipeline.Present || r.Pipeline.FileSHA256 == "" || r.PipelineData.SelectedDataset == "" {
		return errors.New("pipeline evidence reference is required")
	}
	if r.Status == "" {
		return errors.New("consolidated report status is required")
	}
	stored := strings.ToLower(strings.TrimSpace(r.ReportSHA256))
	if len(stored) != 64 {
		return errors.New("consolidated report SHA-256 is missing or malformed")
	}
	if _, err := hex.DecodeString(stored); err != nil {
		return errors.New("consolidated report SHA-256 is malformed")
	}
	copy := r
	if err := seal(&copy); err != nil {
		return err
	}
	if !strings.EqualFold(stored, copy.ReportSHA256) {
		return errors.New("consolidated report SHA-256 does not match its contents")
	}
	if r.Run.Available && (!r.RunRef.Present || r.Run.RunID == "" || r.Run.ResultSHA256 == "") {
		return errors.New("run summary is missing its artifact reference or digest")
	}
	if r.Robustness.Available && (!r.RobustnessRef.Present || r.Robustness.ReportSHA256 == "") {
		return errors.New("robustness summary is missing its verified artifact reference")
	}
	if r.Comparison.Available && (!r.CompareRef.Present || r.Comparison.LeftRunID == "" || r.Comparison.RightRunID == "") {
		return errors.New("comparison summary is missing its artifact reference")
	}
	if r.Coverage != nil && !r.CoverageRef.Present {
		return errors.New("coverage summary is missing its artifact reference")
	}
	return nil
}

// WriteReport writes a sealed report atomically and never overwrites prior evidence.
func WriteReport(path string, r Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("output path is required")
	}
	if err := Verify(r); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeNewAtomic(path, append(b, '\n'))
}

func ReadReport(path string) (Report, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Report{}, err
	}
	if len(b) == 0 || len(b) > maxArtifactBytes {
		return Report{}, errors.New("consolidated report has invalid size")
	}
	var r Report
	if err := decodeStrict(b, &r); err != nil {
		return Report{}, err
	}
	if err := Verify(r); err != nil {
		return Report{}, err
	}
	return r, nil
}

func writeNewAtomic(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0750); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("refusing to overwrite existing evidence: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.CreateTemp(parent, ".tg-research-report-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Link(name, path); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("refusing to overwrite existing evidence: %s", path)
		}
		return err
	}
	if dir, err := os.Open(parent); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

// SortedSourceNames returns the present input artifact names for deterministic CLI output.
func SortedSourceNames(r Report) []string {
	values := []string{}
	for _, ref := range []ArtifactReference{r.Pipeline, r.CoverageRef, r.RunRef, r.RobustnessRef, r.CompareRef} {
		if ref.Present {
			values = append(values, ref.FileName)
		}
	}
	sort.Strings(values)
	return values
}

var _ = sort.Strings
