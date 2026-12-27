// Package researchreadiness consolidates local dataset integrity, provenance,
// historical depth, and calendar evidence into one conservative report.
// It is an offline research-readiness assessment, not a strategy validator.
package researchreadiness

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
	"trading-gate-offline-data-proof/internal/stockquality"
)

type Config struct {
	DatasetPath      string
	SourcePath       string
	CalendarPath     string
	MinimumDailyBars int
}

type Report struct {
	SchemaVersion      int                      `json:"schema_version"`
	ResearchReadiness  string                   `json:"research_readiness"`
	StrictValidation   string                   `json:"strict_strategy_validation"`
	DatasetPath        string                   `json:"dataset_path"`
	DatasetID          string                   `json:"dataset_id,omitempty"`
	IntegrityStatus    string                   `json:"integrity_status"`
	SourceCheck        string                   `json:"source_check"`
	VerifiedRows       int                      `json:"verified_rows"`
	DailyRows          int                      `json:"daily_rows"`
	InstrumentCount    int                      `json:"instrument_count"`
	ProvenanceEvidence datasetprovenance.Report `json:"provenance_evidence"`
	HistoricalQuality  stockquality.Report      `json:"historical_quality"`
	ReadinessReasons   []string                 `json:"readiness_reasons"`
	Limitations        []string                 `json:"limitations"`
}

// Build verifies the dataset before reading its candles. A rejected or
// tampered dataset is never passed into historical-quality assessment.
func Build(cfg Config) (Report, error) {
	if strings.TrimSpace(cfg.DatasetPath) == "" {
		return Report{}, errors.New("dataset path is required")
	}
	if cfg.MinimumDailyBars <= 0 {
		cfg.MinimumDailyBars = 200
	}
	prov, err := datasetprovenance.Verify(cfg.DatasetPath, cfg.SourcePath)
	if err != nil {
		return Report{}, fmt.Errorf("verify dataset provenance: %w", err)
	}
	r := Report{
		SchemaVersion: 1, ResearchReadiness: "BLOCKED", StrictValidation: "NOT_ESTABLISHED",
		DatasetPath: cfg.DatasetPath, DatasetID: prov.DatasetID,
		IntegrityStatus: prov.Integrity, SourceCheck: prov.SourceCheck,
		VerifiedRows: prov.VerifiedRows, ProvenanceEvidence: prov,
		HistoricalQuality: stockquality.Report{SchemaVersion: 1, Assessments: []stockquality.Assessment{}, Limitations: []string{}},
		ReadinessReasons:  []string{}, Limitations: []string{
			"dataset integrity is a byte-level check and does not authenticate the original publisher",
			"a matching local source hash does not establish that the source is authoritative or complete",
			"calendar completeness is limited to the supplied calendar's declared coverage and authenticity",
			"a configured minimum bar count is not proof of listing-to-date history or lifetime ATH",
			"strict strategy validation remains separate from exploratory research readiness",
			"offline historical research only; no broker connection, credentials, or orders",
		},
	}
	if prov.Integrity != "PASS" {
		r.ReadinessReasons = append(r.ReadinessReasons, "dataset integrity did not pass; candle-level research assessment was not run")
		return r, nil
	}

	dataPath := filepath.Join(cfg.DatasetPath, "candles.csv")
	rows, csvReport, err := marketdata.ReadCSVWithOptions(dataPath, marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return Report{}, fmt.Errorf("read verified normalized candles: %w", err)
	}
	if len(csvReport.Issues) != 0 || csvReport.DuplicateCandles != 0 {
		return Report{}, errors.New("verified normalized candles unexpectedly contain CSV issues or duplicates")
	}
	daily := make([]marketdata.Candle, 0, len(rows))
	for _, row := range rows {
		if strings.EqualFold(row.Interval, "1d") || strings.EqualFold(row.Interval, "day") {
			daily = append(daily, row)
		}
	}
	r.DailyRows = len(daily)
	if len(daily) == 0 {
		r.ResearchReadiness = "INTEGRITY_VERIFIED_QUALITY_NOT_ASSESSED"
		r.ReadinessReasons = append(r.ReadinessReasons, "dataset integrity passed, but no daily candles were available for historical-depth and session-completeness assessment")
		return r, nil
	}

	var calendar *sessioncalendar.Calendar
	if strings.TrimSpace(cfg.CalendarPath) != "" {
		calendar, err = sessioncalendar.LoadJSON(cfg.CalendarPath)
		if err != nil {
			return Report{}, fmt.Errorf("load session calendar: %w", err)
		}
	}
	quality, err := stockquality.Assess(daily, calendar, map[string]stockquality.Provenance{}, stockquality.Config{MinimumDailyBars: cfg.MinimumDailyBars})
	if err != nil {
		return Report{}, fmt.Errorf("assess historical quality: %w", err)
	}
	r.HistoricalQuality = quality
	r.InstrumentCount = quality.InstrumentCount
	r.ResearchReadiness = "EXPLORATORY_ONLY"
	r.ReadinessReasons = append(r.ReadinessReasons, "dataset integrity passed and daily historical quality was assessed")
	for _, a := range quality.Assessments {
		if a.HistoricalDepthStatus == "INSUFFICIENT" {
			r.ReadinessReasons = append(r.ReadinessReasons, fmt.Sprintf("%s: historical depth is below the configured minimum", a.Instrument))
		}
		if a.CalendarStatus == "INCOMPLETE" {
			r.ReadinessReasons = append(r.ReadinessReasons, fmt.Sprintf("%s: one or more expected sessions are missing or unexpected", a.Instrument))
		}
		if a.CalendarStatus == "NOT_ASSESSED" {
			r.ReadinessReasons = append(r.ReadinessReasons, fmt.Sprintf("%s: exchange-session completeness is not assessed", a.Instrument))
		}
		if a.StrategyEligibility != "ELIGIBLE" {
			r.ReadinessReasons = append(r.ReadinessReasons, fmt.Sprintf("%s: strict strategy eligibility is %s", a.Instrument, a.StrategyEligibility))
		}
	}
	return r, nil
}

// WriteReport creates a new report and refuses to overwrite existing evidence.
func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("report path is required")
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
	if _, err := f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
