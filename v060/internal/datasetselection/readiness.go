// Package datasetselection resolves registered PostgreSQL datasets into a
// read-only research-readiness decision. It never starts a backtest or alters
// dataset state.
package datasetselection

import (
	"errors"
	"strings"
	"time"
)

const DefaultMinimumDailyBars = 200

// Evidence is assembled from the immutable dataset registry and the actual
// candle rows stored for that registry identity.
type Evidence struct {
	DatasetID               uint64
	DatasetKey              string
	Provider                string
	Instrument              string
	Interval                string
	DatasetStatus           string
	SourceKind              string
	VolumeStatus            string
	RegisteredCandleCount   int
	StoredCandleCount       int64
	FinalCandleCount        int64
	HistoricalSourceCount   int64
	ProvidedVolumeCount     int64
	CoverageStart           time.Time
	CoverageEnd             time.Time
	ObservedFirstCandle     *time.Time
	ObservedLastCandle      *time.Time
	CompletedImportRunCount int64
}

type Report struct {
	SchemaVersion           int        `json:"schema_version"`
	DatasetID               uint64     `json:"dataset_id"`
	DatasetKey              string     `json:"dataset_key"`
	Provider                string     `json:"provider"`
	Instrument              string     `json:"instrument"`
	Interval                string     `json:"interval"`
	SelectionStatus         string     `json:"selection_status"`
	RegistryIntegrity       string     `json:"registry_integrity"`
	RegisteredCandleCount   int        `json:"registered_candle_count"`
	StoredCandleCount       int64      `json:"stored_candle_count"`
	FinalCandleCount        int64      `json:"final_candle_count"`
	HistoricalSourceCount   int64      `json:"historical_source_count"`
	ProvidedVolumeCount     int64      `json:"provided_volume_count"`
	CompletedImportRunCount int64      `json:"completed_import_run_count"`
	CoverageStart           time.Time  `json:"coverage_start"`
	CoverageEnd             time.Time  `json:"coverage_end"`
	ObservedFirstCandle     *time.Time `json:"observed_first_candle,omitempty"`
	ObservedLastCandle      *time.Time `json:"observed_last_candle,omitempty"`
	MinimumDailyBars        int        `json:"minimum_daily_bars"`
	HistoricalDepthStatus   string     `json:"historical_depth_status"`
	ResearchEligibility     string     `json:"research_eligibility"`
	StrictValidation        string     `json:"strict_strategy_validation"`
	Reasons                 []string   `json:"reasons"`
	Limitations             []string   `json:"limitations"`
}

func Assess(e Evidence, minimumDailyBars int) (Report, error) {
	if e.DatasetID == 0 || strings.TrimSpace(e.DatasetKey) == "" || strings.TrimSpace(e.Provider) == "" || strings.TrimSpace(e.Instrument) == "" || strings.TrimSpace(e.Interval) == "" {
		return Report{}, errors.New("dataset identity evidence is incomplete")
	}
	if minimumDailyBars == 0 {
		minimumDailyBars = DefaultMinimumDailyBars
	}
	if minimumDailyBars < 1 || minimumDailyBars > 100000 {
		return Report{}, errors.New("minimum daily bars must be between 1 and 100000")
	}

	r := Report{
		SchemaVersion: 1, DatasetID: e.DatasetID, DatasetKey: e.DatasetKey,
		Provider: e.Provider, Instrument: e.Instrument, Interval: strings.ToLower(strings.TrimSpace(e.Interval)),
		SelectionStatus: "RESOLVED_READ_ONLY", RegistryIntegrity: "PASS",
		RegisteredCandleCount: e.RegisteredCandleCount, StoredCandleCount: e.StoredCandleCount,
		FinalCandleCount: e.FinalCandleCount, HistoricalSourceCount: e.HistoricalSourceCount,
		ProvidedVolumeCount: e.ProvidedVolumeCount, CompletedImportRunCount: e.CompletedImportRunCount,
		CoverageStart: e.CoverageStart, CoverageEnd: e.CoverageEnd,
		ObservedFirstCandle: e.ObservedFirstCandle, ObservedLastCandle: e.ObservedLastCandle,
		MinimumDailyBars: minimumDailyBars, HistoricalDepthStatus: "NOT_ASSESSED",
		ResearchEligibility: "BLOCKED_INTEGRITY", StrictValidation: "NOT_ESTABLISHED",
		Reasons: []string{}, Limitations: []string{
			"dataset selection resolves registered PostgreSQL evidence only; it does not execute research or backtests",
			"registered CSV provenance identifies source bytes but does not authenticate the original publisher or market completeness",
			"the daily-bar threshold is a minimum screening rule, not proof of listing-to-date history or lifetime all-time-high coverage",
			"exchange calendar completeness, corporate actions, survivorship bias, and strategy-specific validation are not established by this assessment",
			"strict strategy validation remains NOT_ESTABLISHED until separate evidence and approval gates pass",
			"offline historical research only; no broker connection, credentials, live orders, or order APIs",
		},
	}

	fail := func(reason string) {
		r.RegistryIntegrity = "FAIL"
		r.Reasons = append(r.Reasons, reason)
	}
	if e.DatasetStatus != "REGISTERED" {
		fail("dataset registry status is not REGISTERED")
	}
	if e.SourceKind != "HISTORICAL_CANDLE" || e.VolumeStatus != "PROVIDED" {
		fail("dataset provenance type or volume status is not valid for historical candle research")
	}
	if e.RegisteredCandleCount <= 0 || e.StoredCandleCount != int64(e.RegisteredCandleCount) {
		fail("stored candle count does not match the immutable registry count")
	}
	if e.StoredCandleCount <= 0 || e.FinalCandleCount != e.StoredCandleCount {
		fail("one or more registered candles are missing or not final")
	}
	if e.HistoricalSourceCount != e.StoredCandleCount || e.ProvidedVolumeCount != e.StoredCandleCount {
		fail("stored candle provenance or volume status does not match the registered historical dataset")
	}
	if e.CoverageStart.IsZero() || e.CoverageEnd.IsZero() || e.CoverageEnd.Before(e.CoverageStart) {
		fail("registered coverage range is invalid")
	}
	if e.ObservedFirstCandle == nil || e.ObservedLastCandle == nil || !sameInstant(e.CoverageStart, valueOrZero(e.ObservedFirstCandle)) || !sameInstant(e.CoverageEnd, valueOrZero(e.ObservedLastCandle)) {
		fail("observed candle boundaries do not match registered coverage")
	}
	if e.CompletedImportRunCount < 1 {
		fail("no completed import audit run is linked to this dataset")
	}
	if r.RegistryIntegrity != "PASS" {
		r.ResearchEligibility = "BLOCKED_INTEGRITY"
		return r, nil
	}

	if isDailyInterval(r.Interval) {
		r.HistoricalDepthStatus = "INSUFFICIENT"
		if e.StoredCandleCount >= int64(minimumDailyBars) {
			r.HistoricalDepthStatus = "MINIMUM_MET"
			r.ResearchEligibility = "EXPLORATORY_ONLY"
			r.Reasons = append(r.Reasons, "registered daily dataset passed integrity checks and met the minimum historical-depth screen")
		} else {
			r.ResearchEligibility = "BLOCKED_INSUFFICIENT_HISTORY"
			r.Reasons = append(r.Reasons, "daily candle count is below the configured minimum")
		}
		return r, nil
	}

	r.HistoricalDepthStatus = "NOT_ASSESSED_BY_DAILY_SCREEN"
	r.ResearchEligibility = "INTERVAL_SPECIFIC_REVIEW_REQUIRED"
	r.Reasons = append(r.Reasons, "dataset is not a daily interval; it requires an interval-specific research-readiness assessment")
	return r, nil
}

func isDailyInterval(interval string) bool {
	switch strings.ToLower(strings.TrimSpace(interval)) {
	case "1d", "day", "1day", "daily":
		return true
	default:
		return false
	}
}

func sameInstant(a, b time.Time) bool { return a.UTC().Equal(b.UTC()) }

func valueOrZero(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}
