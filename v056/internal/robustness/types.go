// Package robustness compares approved, immutable offline research runs under
// controlled configuration variations. It describes sensitivity; it does not
// rank configurations or recommend a strategy setting.
package robustness

import "trading-gate-offline-data-proof/internal/reproducibility"

const SchemaVersion = 1

// NamedArtifact associates a human-readable scenario label with a verified run.
// Labels should describe the declared configuration variation (for example,
// "quantity-small"); the artifact remains the source of truth for its hash.
type NamedArtifact struct {
	Label    string
	Artifact reproducibility.Artifact
}

type IntegerRange struct {
	Available bool  `json:"available"`
	Minimum   int64 `json:"minimum"`
	Median    int64 `json:"median"`
	Maximum   int64 `json:"maximum"`
	Spread    int64 `json:"spread"`
}

type FloatRange struct {
	Available bool    `json:"available"`
	Minimum   float64 `json:"minimum"`
	Median    float64 `json:"median"`
	Maximum   float64 `json:"maximum"`
	Spread    float64 `json:"spread"`
}

type MetricRanges struct {
	DecisionCandidates IntegerRange `json:"decision_candidates"`
	Orders             IntegerRange `json:"orders"`
	Fills              IntegerRange `json:"fills"`
	CompletedTrades    IntegerRange `json:"completed_trades"`
	RejectedOrders     IntegerRange `json:"rejected_orders"`
	NetEquityChange    IntegerRange `json:"net_equity_change_paise"`
	RealisedPnL        IntegerRange `json:"realised_pnl_paise"`
	UnrealisedPnL      IntegerRange `json:"unrealised_pnl_paise"`
	MaximumDrawdown    FloatRange   `json:"maximum_observed_drawdown_percent"`
}

type Scenario struct {
	Label                string                        `json:"label"`
	RunID                string                        `json:"run_id"`
	StrategyConfigSHA256 string                        `json:"strategy_config_sha256"`
	ResultSHA256         string                        `json:"result_sha256"`
	Summary              reproducibility.ResultSummary `json:"summary"`
	DeltaFromBaseline    reproducibility.MetricDelta   `json:"delta_from_baseline"`
}

type Report struct {
	SchemaVersion       int          `json:"schema_version"`
	Status              string       `json:"status"`
	ComparisonDimension string       `json:"comparison_dimension"`
	Baseline            Scenario     `json:"baseline"`
	Scenarios           []Scenario   `json:"scenarios"`
	MetricRanges        MetricRanges `json:"metric_ranges_including_baseline"`
	SharedControls      []string     `json:"shared_controls"`
	ReviewNotes         []string     `json:"review_notes"`
	ReportSHA256        string       `json:"report_sha256"`
}
