// Package researchreport consolidates independently generated offline research
// evidence. It verifies sealed run/robustness artifacts and records byte hashes
// for supporting JSON reports without pretending those reports are signed.
package researchreport

import (
	"trading-gate-offline-data-proof/internal/coverageaudit"
	"trading-gate-offline-data-proof/internal/reproducibility"
)

const SchemaVersion = 1

// Config names the existing evidence files to consolidate. Pipeline is
// required; every other evidence source is optional.
type Config struct {
	PipelinePath   string
	CoveragePath   string
	RunPath        string
	RobustnessPath string
	ComparisonPath string
}

type ArtifactReference struct {
	Present      bool   `json:"present"`
	FileName     string `json:"file_name,omitempty"`
	FileSHA256   string `json:"file_sha256,omitempty"`
	Verification string `json:"verification,omitempty"`
}

type ApprovalSummary struct {
	DatasetCount    int      `json:"dataset_count"`
	ApprovedCount   int      `json:"approved_count"`
	BlockedCount    int      `json:"blocked_count"`
	SelectedStatus  string   `json:"selected_status"`
	SelectedReasons []string `json:"selected_reasons,omitempty"`
}

type PipelineSummary struct {
	Status           string          `json:"status"`
	SelectedDataset  string          `json:"selected_dataset"`
	EvaluationStatus string          `json:"evaluation_status"`
	Approval         ApprovalSummary `json:"approval"`
	Limitations      []string        `json:"limitations"`
}

type CoverageSummary struct {
	Status            string                 `json:"status"`
	Instruments       int                    `json:"instruments"`
	SeriesCount       int                    `json:"series_count"`
	IssueCount        int                    `json:"issue_count"`
	CompleteSeries    int                    `json:"complete_series"`
	IncompleteSeries  int                    `json:"incomplete_series"`
	UnsupportedSeries int                    `json:"unsupported_series"`
	ExpectedCandles   int                    `json:"expected_candles"`
	ObservedCandles   int                    `json:"observed_candles"`
	MissingCandles    int                    `json:"missing_candles"`
	Series            []coverageaudit.Series `json:"series"`
	Limitations       []string               `json:"limitations"`
}

type SessionSummary struct {
	SessionDate             string `json:"session_date"`
	Status                  string `json:"status"`
	AuditStatus             string `json:"audit_status"`
	CausalEventCount        int    `json:"causal_event_count"`
	CausalBatchCount        int    `json:"causal_batch_count"`
	DecisionCount           int    `json:"decision_count"`
	OrdersCreated           int    `json:"orders_created"`
	FillCount               int    `json:"fill_count"`
	LedgerEntryCount        int    `json:"ledger_entry_count"`
	RiskEventCount          int    `json:"risk_event_count"`
	StartingCashPaise       int64  `json:"starting_cash_paise"`
	EndingCashPaise         int64  `json:"ending_cash_paise"`
	StartingEquityPaise     int64  `json:"starting_equity_paise"`
	EndingEquityPaise       int64  `json:"ending_equity_paise"`
	NetEquityChangePaise    int64  `json:"net_equity_change_paise"`
	RealisedPnLChangePaise  int64  `json:"realised_pnl_change_paise"`
	UnrealisedPnLAtEndPaise int64  `json:"unrealised_pnl_at_end_paise"`
}

type RunSummary struct {
	Available            bool                          `json:"available"`
	RunID                string                        `json:"run_id,omitempty"`
	ResultSHA256         string                        `json:"result_sha256,omitempty"`
	DatasetID            string                        `json:"dataset_id,omitempty"`
	DatasetSHA256        string                        `json:"dataset_sha256,omitempty"`
	ApprovalSHA256       string                        `json:"approval_evidence_sha256,omitempty"`
	Strategy             string                        `json:"strategy,omitempty"`
	StrategyConfigSHA256 string                        `json:"strategy_config_sha256,omitempty"`
	CodeVersion          string                        `json:"code_version,omitempty"`
	SessionDates         []string                      `json:"session_dates,omitempty"`
	Sessions             []SessionSummary              `json:"sessions,omitempty"`
	Metrics              reproducibility.ResultSummary `json:"metrics"`
}

type RobustnessSummary struct {
	Available           bool   `json:"available"`
	Status              string `json:"status,omitempty"`
	ReportSHA256        string `json:"report_sha256,omitempty"`
	BaselineRunID       string `json:"baseline_run_id,omitempty"`
	ScenarioCount       int    `json:"scenario_count"`
	ComparisonDimension string `json:"comparison_dimension,omitempty"`
}

type ComparisonSummary struct {
	Available         bool                        `json:"available"`
	Outcome           string                      `json:"outcome,omitempty"`
	LeftRunID         string                      `json:"left_run_id,omitempty"`
	RightRunID        string                      `json:"right_run_id,omitempty"`
	SameRunIdentity   bool                        `json:"same_run_identity"`
	SameResult        bool                        `json:"same_result"`
	ChangedDimensions []string                    `json:"changed_dimensions,omitempty"`
	MetricDelta       reproducibility.MetricDelta `json:"metric_delta"`
}

type Report struct {
	SchemaVersion int               `json:"schema_version"`
	Status        string            `json:"status"`
	Validation    string            `json:"strategy_validation_status"`
	Pipeline      ArtifactReference `json:"pipeline_artifact"`
	CoverageRef   ArtifactReference `json:"coverage_artifact"`
	RunRef        ArtifactReference `json:"run_artifact"`
	RobustnessRef ArtifactReference `json:"robustness_artifact"`
	CompareRef    ArtifactReference `json:"comparison_artifact"`
	PipelineData  PipelineSummary   `json:"pipeline"`
	Coverage      *CoverageSummary  `json:"coverage,omitempty"`
	Run           RunSummary        `json:"run"`
	Robustness    RobustnessSummary `json:"robustness"`
	Comparison    ComparisonSummary `json:"comparison"`
	Findings      []string          `json:"findings"`
	Limitations   []string          `json:"limitations"`
	ReportSHA256  string            `json:"report_sha256"`
}
