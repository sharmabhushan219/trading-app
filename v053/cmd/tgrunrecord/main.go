// Command tgrunrecord wraps a completed, approved offline research report in
// an immutable artifact with a deterministic identity and verified inputs.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/reproducibility"
	"trading-gate-offline-data-proof/internal/researchapproval"
	"trading-gate-offline-data-proof/internal/researchpipeline"
)

const codeVersion = "0.50"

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

type recordedResult struct {
	SchemaVersion    int                                          `json:"schema_version"`
	SelectedDataset  string                                       `json:"selected_dataset"`
	PipelineStatus   string                                       `json:"pipeline_status"`
	EvaluationStatus string                                       `json:"evaluation_status"`
	Approval         approvalSnapshot                             `json:"approval"`
	Evaluation       researchpipeline.MultiSessionStockEvaluation `json:"evaluation"`
	Limitations      []string                                     `json:"limitations"`
}

func snapshotApproval(report researchapproval.Report) approvalSnapshot {
	datasets := append([]researchapproval.DatasetDecision(nil), report.Datasets...)
	for i := range datasets {
		// Machine-specific paths are not portable approval evidence. Dataset IDs
		// and byte hashes remain in the snapshot and the run identity.
		datasets[i].DatasetPath = ""
	}
	return approvalSnapshot{SchemaVersion: report.SchemaVersion, ApprovalPolicy: report.ApprovalPolicy,
		AutomaticDataSelection: report.AutomaticDataSelection, CandleMutation: report.CandleMutation,
		StrictStrategyValidation: report.StrictStrategyValidation, Datasets: datasets,
		Conflicts:            append([]researchapproval.ConflictDecision(nil), report.Conflicts...),
		ReviewEventsVerified: report.ReviewEventsVerified, ApprovedDatasets: report.ApprovedDatasets,
		BlockedDatasets: report.BlockedDatasets, Limitations: append([]string(nil), report.Limitations...)}
}

type pairs map[string]string

func (p *pairs) String() string { return fmt.Sprint(map[string]string(*p)) }
func (p *pairs) Set(value string) error {
	role, path, ok := strings.Cut(value, "=")
	role, path = strings.TrimSpace(role), strings.TrimSpace(path)
	if !ok || role == "" || path == "" {
		return fmt.Errorf("expected role=path, got %q", value)
	}
	if *p == nil {
		*p = make(map[string]string)
	}
	if _, exists := (*p)[role]; exists {
		return fmt.Errorf("duplicate input role %q", role)
	}
	(*p)[role] = path
	return nil
}

func main() {
	reportPath := flag.String("report", "", "completed research pipeline JSON report")
	datasetPath := flag.String("dataset", "", "exact approved dataset directory used by the report")
	outputPath := flag.String("output", "", "new immutable run-artifact JSON path")
	var inputs pairs
	flag.Var(&inputs, "input", "configuration input role=path (repeat for instrument_master, daily_history, weekly_history, monthly_history)")
	flag.Parse()
	if *reportPath == "" || *datasetPath == "" || *outputPath == "" {
		log.Fatal("--report, --dataset, --output, and all four --input role=path values are required")
	}

	data, err := os.ReadFile(*reportPath)
	if err != nil {
		log.Fatal(err)
	}
	var pipelineReport researchpipeline.Report
	if err := json.Unmarshal(data, &pipelineReport); err != nil {
		log.Fatalf("decode research report: %v", err)
	}
	if pipelineReport.Status != researchpipeline.StatusEvaluated || pipelineReport.EvaluationStatus != "COMPLETED" || len(pipelineReport.Evaluation) == 0 {
		log.Fatal("only a completed, approval-gated offline evaluation can be recorded")
	}
	var evaluation researchpipeline.MultiSessionStockEvaluation
	if err := json.Unmarshal(pipelineReport.Evaluation, &evaluation); err != nil {
		log.Fatalf("decode multi-session evaluation: %v", err)
	}
	if evaluation.CodeVersion != codeVersion || evaluation.Mode != "OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION" || evaluation.ValidationStatus != "NOT_ESTABLISHED" || len(evaluation.PaperSimulation.Sessions) == 0 || evaluation.SessionCount != len(evaluation.SessionDates) {
		log.Fatal("report is not a supported offline multi-session paper evaluation or has an unexpected validation status")
	}
	if evaluation.Dataset.DatasetID == "" || evaluation.Dataset.DatasetSHA256 == "" || evaluation.StrategyConfigSHA256 == "" {
		log.Fatal("research report is missing dataset or configuration fingerprints")
	}
	if len(evaluation.PaperSimulation.Sessions) != len(evaluation.SessionDates) || len(evaluation.PaperSimulation.SessionEvidence) != len(evaluation.SessionDates) {
		log.Fatal("multi-session result count does not match the declared session dates")
	}
	for i, date := range evaluation.SessionDates {
		if evaluation.PaperSimulation.Sessions[i].Audit.SessionDate != date || evaluation.PaperSimulation.SessionEvidence[i].SessionDate != date {
			log.Fatalf("session evidence at index %d does not match declared date %s", i, date)
		}
	}
	selectedApproved := false
	for _, decision := range pipelineReport.Approval.Datasets {
		if decision.Name == pipelineReport.SelectedDataset && decision.Status == researchapproval.StatusApproved &&
			decision.Integrity == "PASS" && decision.DatasetID == evaluation.Dataset.DatasetID &&
			strings.EqualFold(decision.DatasetSHA256, evaluation.Dataset.DatasetSHA256) {
			selectedApproved = true
			break
		}
	}
	if !selectedApproved {
		log.Fatal("selected dataset does not have a matching APPROVED decision in the pipeline report")
	}

	verifyDataset := func() error {
		verified, verifyErr := datasetprovenance.Verify(*datasetPath, "")
		if verifyErr != nil {
			return verifyErr
		}
		if verified.Integrity != "PASS" || verified.DatasetID != evaluation.Dataset.DatasetID || !strings.EqualFold(verified.DatasetSHA256, evaluation.Dataset.DatasetSHA256) {
			return errors.New("supplied dataset does not match the exact dataset identity recorded by the evaluation")
		}
		return nil
	}
	if err := verifyDataset(); err != nil {
		log.Fatalf("dataset verification: %v", err)
	}

	expected := map[string]string{
		"instrument_master": evaluation.InputFingerprints.InstrumentMaster,
		"daily_history":     evaluation.InputFingerprints.DailyHistory,
		"weekly_history":    evaluation.InputFingerprints.WeeklyHistory,
		"monthly_history":   evaluation.InputFingerprints.MonthlyHistory,
	}
	if len(inputs) != len(expected) {
		log.Fatalf("exactly four --input roles are required: instrument_master, daily_history, weekly_history, monthly_history")
	}
	fingerprints := make([]reproducibility.InputFingerprint, 0, len(expected))
	for role, recordedHash := range expected {
		path, ok := inputs[role]
		if !ok {
			log.Fatalf("missing --input %s=path", role)
		}
		actualHash, hashErr := hashFile(path)
		if hashErr != nil {
			log.Fatalf("fingerprint %s: %v", role, hashErr)
		}
		if !strings.EqualFold(actualHash, recordedHash) {
			log.Fatalf("input %s does not match the SHA-256 recorded by the evaluation", role)
		}
		fingerprints = append(fingerprints, reproducibility.InputFingerprint{Role: role, SHA256: actualHash})
	}
	for role := range inputs {
		if _, ok := expected[role]; !ok {
			log.Fatalf("unexpected input role %q", role)
		}
	}

	approvalEvidence := snapshotApproval(pipelineReport.Approval)
	approvalJSON, err := json.Marshal(approvalEvidence)
	if err != nil {
		log.Fatalf("encode approval evidence: %v", err)
	}
	approvalSHA256, err := reproducibility.FingerprintJSON(approvalJSON)
	if err != nil {
		log.Fatalf("fingerprint approval evidence: %v", err)
	}
	spec := reproducibility.RunSpec{DatasetID: evaluation.Dataset.DatasetID, DatasetSHA256: evaluation.Dataset.DatasetSHA256,
		ApprovalSHA256: approvalSHA256, StrategyName: evaluation.Strategy, StrategyConfigSHA256: evaluation.StrategyConfigSHA256,
		Mode: evaluation.Mode, CodeVersion: evaluation.CodeVersion, SessionDates: evaluation.SessionDates, Inputs: fingerprints}
	manifest, err := reproducibility.BuildManifest(spec, time.Now().UTC())
	if err != nil {
		log.Fatalf("build run manifest: %v", err)
	}
	// Local filesystem paths and wall-clock report generation time are omitted
	// from the portable result; hashes and approval records retain provenance.
	evaluation.Dataset.DatasetPath = ""
	recorded := recordedResult{SchemaVersion: 1, SelectedDataset: pipelineReport.SelectedDataset,
		PipelineStatus: pipelineReport.Status, EvaluationStatus: pipelineReport.EvaluationStatus,
		Approval: approvalEvidence, Evaluation: evaluation, Limitations: append([]string(nil), pipelineReport.Limitations...)}
	portableResult, err := json.Marshal(recorded)
	if err != nil {
		log.Fatalf("encode portable evaluation evidence: %v", err)
	}
	artifact, err := reproducibility.BuildArtifact(manifest, portableResult)
	if err != nil {
		log.Fatalf("build run artifact: %v", err)
	}

	// Recheck all external inputs immediately before publishing the immutable
	// record to reduce the chance of recording files changed during packaging.
	if err := verifyDataset(); err != nil {
		log.Fatalf("final dataset verification: %v", err)
	}
	for role, path := range inputs {
		actualHash, hashErr := hashFile(path)
		if hashErr != nil || !strings.EqualFold(actualHash, expected[role]) {
			log.Fatalf("input %s changed before artifact publication", role)
		}
	}
	if err := reproducibility.WriteArtifact(*outputPath, artifact); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Run artifact: CREATED | run_id=%s | result_sha256=%s\n", manifest.RunID, artifact.ResultSHA256)
	fmt.Printf("Dataset: VERIFIED | sessions=%d | inputs=%d | approval_sha256=%s | version=v%s\n", len(evaluation.SessionDates), len(fingerprints), approvalSHA256, codeVersion)
	fmt.Printf("Artifact: %s\n", *outputPath)
	fmt.Println("OFFLINE / SYNTHETIC / PAPER-ONLY — run recording does not submit orders or establish strategy validity.")
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
