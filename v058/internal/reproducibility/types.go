// Package reproducibility creates immutable, verifiable records for offline
// historical research runs. Run identity is derived only from declared inputs
// and configuration; wall-clock creation time and result bytes are excluded.
package reproducibility

import (
	"encoding/json"
	"time"
)

const SchemaVersion = 1

type InputFingerprint struct {
	Role   string `json:"role"`
	SHA256 string `json:"sha256"`
}

type RunSpec struct {
	DatasetID            string             `json:"dataset_id"`
	DatasetSHA256        string             `json:"dataset_sha256"`
	ApprovalSHA256       string             `json:"approval_evidence_sha256"`
	StrategyName         string             `json:"strategy_name"`
	StrategyConfigSHA256 string             `json:"strategy_config_sha256"`
	Mode                 string             `json:"mode"`
	CodeVersion          string             `json:"code_version"`
	SessionDates         []string           `json:"session_dates"`
	Inputs               []InputFingerprint `json:"inputs"`
}

type Manifest struct {
	SchemaVersion int       `json:"schema_version"`
	RunID         string    `json:"run_id"`
	CreatedAt     time.Time `json:"created_at_utc"`
	Spec          RunSpec   `json:"spec"`
}

type Artifact struct {
	Manifest     Manifest        `json:"manifest"`
	ResultSHA256 string          `json:"result_sha256"`
	Result       json.RawMessage `json:"result"`
}

type ResultSummary struct {
	Available              bool    `json:"available"`
	SessionCount           int     `json:"session_count"`
	DecisionCandidateCount int     `json:"decision_candidate_count"`
	OrderCount             int     `json:"order_count"`
	FillCount              int     `json:"fill_count"`
	CompletedTradeCount    int     `json:"completed_trade_count"`
	RejectedOrderCount     int     `json:"rejected_order_count"`
	StartingCashPaise      int64   `json:"starting_cash_paise"`
	EndingEquityPaise      int64   `json:"ending_equity_paise"`
	NetEquityChangePaise   int64   `json:"net_equity_change_paise"`
	RealisedPnLPaise       int64   `json:"realised_pnl_paise"`
	UnrealisedPnLPaise     int64   `json:"unrealised_pnl_paise"`
	MaxDrawdownPercent     float64 `json:"max_drawdown_percent"`
	MetricBasis            string  `json:"metric_basis,omitempty"`
}

type MetricDelta struct {
	Available                   bool    `json:"available"`
	SessionCount                int     `json:"session_count_delta"`
	StartingCashPaise           int64   `json:"starting_cash_paise_delta"`
	DecisionCandidateCount      int     `json:"decision_candidate_count_delta"`
	OrderCount                  int     `json:"order_count_delta"`
	FillCount                   int     `json:"fill_count_delta"`
	CompletedTradeCount         int     `json:"completed_trade_count_delta"`
	RejectedOrderCount          int     `json:"rejected_order_count_delta"`
	EndingEquityPaise           int64   `json:"ending_equity_paise_delta"`
	NetEquityChangePaise        int64   `json:"net_equity_change_paise_delta"`
	RealisedPnLPaise            int64   `json:"realised_pnl_paise_delta"`
	UnrealisedPnLPaise          int64   `json:"unrealised_pnl_paise_delta"`
	MaxDrawdownPercentagePoints float64 `json:"max_drawdown_percentage_points_delta"`
}

type Comparison struct {
	SchemaVersion        int           `json:"schema_version"`
	LeftRunID            string        `json:"left_run_id"`
	RightRunID           string        `json:"right_run_id"`
	Outcome              string        `json:"outcome"`
	SameRunIdentity      bool          `json:"same_run_identity"`
	SameDataset          bool          `json:"same_dataset"`
	SameApprovalEvidence bool          `json:"same_approval_evidence"`
	SameStrategy         bool          `json:"same_strategy"`
	SameStrategyConfig   bool          `json:"same_strategy_config"`
	SameMode             bool          `json:"same_mode"`
	SameCodeVersion      bool          `json:"same_code_version"`
	SameSessions         bool          `json:"same_sessions"`
	SameInputs           bool          `json:"same_inputs"`
	SameResult           bool          `json:"same_result"`
	ChangedDimensions    []string      `json:"changed_dimensions"`
	LeftSummary          ResultSummary `json:"left_summary"`
	RightSummary         ResultSummary `json:"right_summary"`
	MetricDelta          MetricDelta   `json:"metric_delta"`
	Limitations          []string      `json:"limitations"`
}
