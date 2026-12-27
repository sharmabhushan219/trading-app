// Package researchpipeline coordinates research approval and a caller-supplied
// causal evaluation stage. The evaluator is never invoked for a blocked dataset.
// This package has no network, broker, or order-submission capability.
package researchpipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"trading-gate-offline-data-proof/internal/researchapproval"
)

const (
	StatusBlocked   = "BLOCKED_BEFORE_EVALUATION"
	StatusEvaluated = "EVALUATED_OFFLINE"
	StatusNotRun    = "APPROVED_EVALUATION_NOT_RUN"
)

type Config struct {
	Approval        researchapproval.Config
	SelectedDataset string
	Evaluator       Evaluator
}

// Evaluator is an integration seam for the existing causal strategy and paper
// simulation components. It receives only the exact approved candidate.
type Evaluator func(context.Context, researchapproval.DatasetDecision) (json.RawMessage, error)

type Report struct {
	SchemaVersion    int                     `json:"schema_version"`
	Status           string                  `json:"status"`
	SelectedDataset  string                  `json:"selected_dataset"`
	Approval         researchapproval.Report `json:"approval"`
	Evaluation       json.RawMessage         `json:"evaluation,omitempty"`
	EvaluationStatus string                  `json:"evaluation_status"`
	Limitations      []string                `json:"limitations"`
}

func Run(ctx context.Context, cfg Config) (Report, error) {
	if ctx == nil {
		return Report{}, errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	selected := strings.TrimSpace(cfg.SelectedDataset)
	if selected == "" {
		return Report{}, errors.New("selected dataset name is required")
	}
	approval, err := researchapproval.Build(cfg.Approval)
	if err != nil {
		return Report{}, fmt.Errorf("research approval: %w", err)
	}
	report := Report{SchemaVersion: 1, Status: StatusBlocked, SelectedDataset: selected, Approval: approval,
		EvaluationStatus: "NOT_STARTED", Limitations: []string{
			"approval is an exploratory-research gate, not proof of authoritative prices or lifetime ATH coverage",
			"evaluation is permitted only for the exact selected dataset after approval passes",
			"offline local-file workflow only; no broker, live feed, derivatives, or external orders",
		}}
	var decision *researchapproval.DatasetDecision
	for i := range approval.Datasets {
		if approval.Datasets[i].Name == selected {
			decision = &approval.Datasets[i]
			break
		}
	}
	if decision == nil {
		return report, fmt.Errorf("selected dataset %q is not among approval candidates", selected)
	}
	if decision.Status != researchapproval.StatusApproved {
		report.Limitations = append(report.Limitations, "strategy evaluation and paper simulation were not started because the selected dataset is blocked")
		return report, nil
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	if cfg.Evaluator == nil {
		report.Status = StatusNotRun
		report.EvaluationStatus = "NOT_CONFIGURED"
		report.Limitations = append(report.Limitations, "dataset passed approval, but no causal evaluator was supplied; no strategy decisions or simulated fills were generated")
		return report, nil
	}
	result, err := cfg.Evaluator(ctx, *decision)
	if err != nil {
		return report, fmt.Errorf("offline evaluation: %w", err)
	}
	if !json.Valid(result) {
		return report, errors.New("evaluator returned invalid JSON")
	}
	report.Status, report.EvaluationStatus = StatusEvaluated, "COMPLETED"
	report.Evaluation = append(json.RawMessage(nil), result...)
	return report, nil
}

// WriteReport creates a new report and refuses to overwrite prior evidence.
func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("output path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
