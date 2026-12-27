package robustness

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"trading-gate-offline-data-proof/internal/reproducibility"
)

const reportStatus = "DESCRIPTIVE_SENSITIVITY_ONLY"

// BuildReport builds a deterministic sensitivity report. Every variant must
// share the baseline's dataset, approval evidence, strategy, code version,
// simulation mode, session dates, and declared source inputs. Only the
// strategy/evaluation configuration fingerprint may differ.
func BuildReport(baseline reproducibility.Artifact, variants []NamedArtifact) (Report, error) {
	if err := reproducibility.VerifyArtifact(baseline); err != nil {
		return Report{}, fmt.Errorf("baseline artifact: %w", err)
	}
	if len(variants) == 0 {
		return Report{}, errors.New("at least one configuration-variation artifact is required")
	}
	baselineComparison, err := reproducibility.Compare(baseline, baseline)
	if err != nil {
		return Report{}, fmt.Errorf("read baseline metrics: %w", err)
	}
	if !baselineComparison.LeftSummary.Available {
		return Report{}, errors.New("baseline artifact has no supported performance-attribution summary")
	}
	baseScenario := Scenario{
		Label: "baseline", RunID: baseline.Manifest.RunID,
		StrategyConfigSHA256: baseline.Manifest.Spec.StrategyConfigSHA256,
		ResultSHA256:         baseline.ResultSHA256, Summary: baselineComparison.LeftSummary,
		DeltaFromBaseline: reproducibility.MetricDelta{Available: true},
	}

	seenLabels := map[string]bool{"baseline": true}
	seenRunIDs := map[string]bool{baseline.Manifest.RunID: true}
	scenarios := make([]Scenario, 0, len(variants))
	for i, variant := range variants {
		label := strings.TrimSpace(variant.Label)
		if label == "" || len(label) > 80 {
			return Report{}, fmt.Errorf("scenario %d label must contain 1 to 80 characters", i+1)
		}
		if seenLabels[label] {
			return Report{}, fmt.Errorf("duplicate or reserved scenario label %q", label)
		}
		seenLabels[label] = true
		if err := reproducibility.VerifyArtifact(variant.Artifact); err != nil {
			return Report{}, fmt.Errorf("scenario %q artifact: %w", label, err)
		}
		if seenRunIDs[variant.Artifact.Manifest.RunID] {
			return Report{}, fmt.Errorf("scenario %q repeats an existing run identity", label)
		}
		seenRunIDs[variant.Artifact.Manifest.RunID] = true

		comparison, compareErr := reproducibility.Compare(baseline, variant.Artifact)
		if compareErr != nil {
			return Report{}, fmt.Errorf("compare scenario %q: %w", label, compareErr)
		}
		if err := validateControlledVariation(comparison, label); err != nil {
			return Report{}, err
		}
		if !comparison.RightSummary.Available {
			return Report{}, fmt.Errorf("scenario %q has no supported performance-attribution summary", label)
		}
		scenarios = append(scenarios, Scenario{
			Label: label, RunID: variant.Artifact.Manifest.RunID,
			StrategyConfigSHA256: variant.Artifact.Manifest.Spec.StrategyConfigSHA256,
			ResultSHA256:         variant.Artifact.ResultSHA256,
			Summary:              comparison.RightSummary, DeltaFromBaseline: comparison.MetricDelta,
		})
	}
	sort.Slice(scenarios, func(i, j int) bool { return scenarios[i].Label < scenarios[j].Label })
	all := make([]reproducibility.ResultSummary, 0, len(scenarios)+1)
	all = append(all, baseScenario.Summary)
	for _, scenario := range scenarios {
		all = append(all, scenario.Summary)
	}

	report := Report{
		SchemaVersion:       SchemaVersion,
		Status:              reportStatus,
		ComparisonDimension: "strategy_and_simulation_configuration_fingerprint_only",
		Baseline:            baseScenario,
		Scenarios:           scenarios,
		MetricRanges:        buildRanges(all),
		SharedControls: []string{
			"same approved dataset ID and SHA-256",
			"same approval evidence fingerprint",
			"same strategy name and application code version",
			"same offline simulation mode and chronological session dates",
			"same instrument-master and daily/weekly/monthly input fingerprints",
		},
		ReviewNotes: []string{
			"Scenario labels are annotations; each immutable artifact fingerprint is authoritative.",
			"The configuration fingerprint is opaque; this report does not infer individual parameter values from a hash.",
			"Ranges and deltas are descriptive historical paper-simulation evidence, not an optimization or recommendation.",
			"Sensitivity results do not establish strategy validity, source authenticity, complete market history, or future performance.",
			"Interpret results alongside coverage, approval, fill, cost, liquidity, and market-regime limitations.",
		},
	}
	if err := sealReport(&report); err != nil {
		return Report{}, err
	}
	return report, nil
}

func validateControlledVariation(c reproducibility.Comparison, label string) error {
	if !c.SameDataset {
		return fmt.Errorf("scenario %q changes dataset; controlled sensitivity requires the same dataset", label)
	}
	if !c.SameApprovalEvidence {
		return fmt.Errorf("scenario %q changes approval evidence; controlled sensitivity requires identical approval evidence", label)
	}
	if !c.SameStrategy {
		return fmt.Errorf("scenario %q changes strategy identity", label)
	}
	if !c.SameMode || !c.SameCodeVersion {
		return fmt.Errorf("scenario %q changes simulation mode or code version", label)
	}
	if !c.SameSessions {
		return fmt.Errorf("scenario %q changes evaluation sessions; v0.51 requires identical windows to isolate configuration sensitivity", label)
	}
	if !c.SameInputs {
		return fmt.Errorf("scenario %q changes declared input fingerprints", label)
	}
	if c.SameStrategyConfig {
		return fmt.Errorf("scenario %q does not change the strategy/evaluation configuration fingerprint", label)
	}
	return nil
}

func buildRanges(summaries []reproducibility.ResultSummary) MetricRanges {
	intValues := func(value func(reproducibility.ResultSummary) int64) []int64 {
		values := make([]int64, 0, len(summaries))
		for _, s := range summaries {
			values = append(values, value(s))
		}
		return values
	}
	floatValues := func(value func(reproducibility.ResultSummary) float64) []float64 {
		values := make([]float64, 0, len(summaries))
		for _, s := range summaries {
			values = append(values, value(s))
		}
		return values
	}
	return MetricRanges{
		DecisionCandidates: integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return int64(s.DecisionCandidateCount) })),
		Orders:             integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return int64(s.OrderCount) })),
		Fills:              integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return int64(s.FillCount) })),
		CompletedTrades:    integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return int64(s.CompletedTradeCount) })),
		RejectedOrders:     integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return int64(s.RejectedOrderCount) })),
		NetEquityChange:    integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return s.NetEquityChangePaise })),
		RealisedPnL:        integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return s.RealisedPnLPaise })),
		UnrealisedPnL:      integerRange(intValues(func(s reproducibility.ResultSummary) int64 { return s.UnrealisedPnLPaise })),
		MaximumDrawdown:    floatRange(floatValues(func(s reproducibility.ResultSummary) float64 { return s.MaxDrawdownPercent })),
	}
}

func integerRange(values []int64) IntegerRange {
	if len(values) == 0 {
		return IntegerRange{}
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	minimum, maximum := values[0], values[len(values)-1]
	median := medianInt(values)
	return IntegerRange{Available: true, Minimum: minimum, Median: median, Maximum: maximum, Spread: maximum - minimum}
}

func floatRange(values []float64) FloatRange {
	if len(values) == 0 {
		return FloatRange{}
	}
	sort.Float64s(values)
	minimum, maximum := values[0], values[len(values)-1]
	median := medianFloat(values)
	return FloatRange{Available: true, Minimum: minimum, Median: median, Maximum: maximum, Spread: maximum - minimum}
}

func medianInt(sorted []int64) int64 {
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	// Avoid overflow from adding two int64 values.
	return sorted[mid-1]/2 + sorted[mid]/2 + (sorted[mid-1]%2+sorted[mid]%2)/2
}

func medianFloat(sorted []float64) float64 {
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return sorted[mid-1]/2 + sorted[mid]/2
}

func sealReport(report *Report) error {
	report.ReportSHA256 = ""
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	report.ReportSHA256 = hex.EncodeToString(digest[:])
	return nil
}

// VerifyReport checks the report's own integrity and required invariants.
func VerifyReport(report Report) error {
	if report.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported robustness report schema version %d", report.SchemaVersion)
	}
	if report.Status != reportStatus {
		return errors.New("unexpected robustness report status")
	}
	if report.Baseline.Label != "baseline" || len(report.Scenarios) == 0 {
		return errors.New("baseline and at least one scenario are required")
	}
	if report.Baseline.RunID == "" || report.Baseline.ResultSHA256 == "" || report.Baseline.StrategyConfigSHA256 == "" || !report.Baseline.Summary.Available {
		return errors.New("baseline is missing run evidence or performance-attribution metrics")
	}
	if report.ComparisonDimension != "strategy_and_simulation_configuration_fingerprint_only" {
		return errors.New("unexpected robustness comparison dimension")
	}
	copy := report
	stored := strings.ToLower(strings.TrimSpace(copy.ReportSHA256))
	if len(stored) != 64 {
		return errors.New("report SHA-256 is missing or malformed")
	}
	if _, err := hex.DecodeString(stored); err != nil {
		return errors.New("report SHA-256 is malformed")
	}
	if err := sealReport(&copy); err != nil {
		return err
	}
	if !strings.EqualFold(copy.ReportSHA256, stored) {
		return errors.New("robustness report SHA-256 does not match its contents")
	}
	seenLabels := map[string]bool{"baseline": true}
	seenRunIDs := map[string]bool{report.Baseline.RunID: true}
	previousLabel := ""
	for _, s := range report.Scenarios {
		if s.Label == "" || seenLabels[s.Label] {
			return errors.New("robustness report has an empty or duplicate scenario label")
		}
		if previousLabel != "" && s.Label <= previousLabel {
			return errors.New("robustness scenarios are not in canonical label order")
		}
		previousLabel = s.Label
		seenLabels[s.Label] = true
		if s.RunID == "" || seenRunIDs[s.RunID] || s.ResultSHA256 == "" || s.StrategyConfigSHA256 == "" || !s.Summary.Available || !s.DeltaFromBaseline.Available {
			return fmt.Errorf("scenario %q is missing or repeats run evidence", s.Label)
		}
		if s.StrategyConfigSHA256 == report.Baseline.StrategyConfigSHA256 {
			return fmt.Errorf("scenario %q does not differ from baseline configuration", s.Label)
		}
		seenRunIDs[s.RunID] = true
	}
	return nil
}

// WriteReport creates a new report without replacing existing evidence.
func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("robustness report output path is required")
	}
	if err := VerifyReport(report); err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return writeNewAtomic(path, append(data, '\n'))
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
	tmp, err := os.CreateTemp(parent, ".tg-robustness-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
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
	if err := os.Link(tmpName, path); err != nil {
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
