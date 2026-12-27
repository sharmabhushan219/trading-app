// Package datacertification creates a conservative, read-only assessment of an
// immutable historical dataset. It reports quality evidence but never approves
// research, repairs candles, or infers corporate-action adjustments.
package datacertification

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
	"time"

	"trading-gate-offline-data-proof/internal/coverageaudit"
	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/datasetregistry"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

const (
	StatusBlocked = "BLOCKED_INTEGRITY"
	StatusReview  = "QUALITY_REVIEW_REQUIRED"
	StatusLimited = "QUALITY_CHECKS_PASS_WITH_LIMITATIONS"
)

type Config struct {
	DatasetPath      string
	SourcePath       string
	CalendarPath     string
	MinimumDailyBars int
}

type Issue struct {
	Severity   string `json:"severity"`
	Code       string `json:"code"`
	Instrument string `json:"instrument,omitempty"`
	Interval   string `json:"interval,omitempty"`
	Timestamp  string `json:"timestamp,omitempty"`
	Detail     string `json:"detail"`
}

type SeriesAssessment struct {
	Instrument      string   `json:"instrument"`
	Interval        string   `json:"interval"`
	Bars            int      `json:"bars"`
	ZeroVolumeBars  int      `json:"zero_volume_bars"`
	FirstTimestamp  string   `json:"first_timestamp,omitempty"`
	LastTimestamp   string   `json:"last_timestamp,omitempty"`
	ExpectedBars    int      `json:"expected_bars,omitempty"`
	MissingBars     int      `json:"missing_bars,omitempty"`
	UnexpectedBars  int      `json:"unexpected_bars,omitempty"`
	CoveragePercent float64  `json:"coverage_percent,omitempty"`
	CoverageStatus  string   `json:"coverage_status"`
	Limitations     []string `json:"limitations,omitempty"`
}

type InstrumentAssessment struct {
	Instrument          string   `json:"instrument"`
	DailyBars           int      `json:"daily_bars"`
	MinimumDailyBars    int      `json:"minimum_daily_bars"`
	HistoricalDepth     string   `json:"historical_depth_status"`
	DailyCoverage       string   `json:"daily_coverage_status"`
	MissingSessions     int      `json:"missing_sessions"`
	UnexpectedDates     int      `json:"unexpected_dates"`
	ZeroVolumeDailyBars int      `json:"zero_volume_daily_bars"`
	Assessment          string   `json:"assessment"`
	Reasons             []string `json:"reasons"`
}

type CorporateActionAssessment struct {
	Status              string   `json:"status"`
	AdjustedPriceStatus string   `json:"adjusted_price_status"`
	EvidenceProvided    bool     `json:"evidence_provided"`
	ReviewRequired      bool     `json:"review_required"`
	Limitations         []string `json:"limitations"`
}

type Report struct {
	SchemaVersion       int                       `json:"schema_version"`
	GeneratedAt         time.Time                 `json:"generated_at"`
	DatasetPath         string                    `json:"dataset_path"`
	DatasetID           string                    `json:"dataset_id,omitempty"`
	DatasetSHA256       string                    `json:"dataset_sha256,omitempty"`
	ManifestSHA256      string                    `json:"manifest_sha256,omitempty"`
	SourceCheck         string                    `json:"source_check"`
	IntegrityStatus     string                    `json:"integrity_status"`
	RegistryStatus      string                    `json:"registry_status"`
	CalendarExchange    string                    `json:"calendar_exchange,omitempty"`
	CalendarStatus      string                    `json:"calendar_status"`
	CalendarCoverage    string                    `json:"calendar_coverage,omitempty"`
	MinimumDailyBars    int                       `json:"minimum_daily_bars"`
	VerifiedRows        int                       `json:"verified_rows"`
	InstrumentCount     int                       `json:"instrument_count"`
	SeriesCount         int                       `json:"series_count"`
	CertificationStatus string                    `json:"certification_status"`
	ResearchEligibility string                    `json:"research_eligibility"`
	CorporateActions    CorporateActionAssessment `json:"corporate_actions"`
	Instruments         []InstrumentAssessment    `json:"instruments"`
	Series              []SeriesAssessment        `json:"series"`
	Issues              []Issue                   `json:"issues"`
	Warnings            []string                  `json:"warnings"`
	Limitations         []string                  `json:"limitations"`
	ReportSHA256        string                    `json:"report_sha256,omitempty"`
}

type seriesKey struct{ instrument, interval string }

func Build(cfg Config) (Report, error) {
	if strings.TrimSpace(cfg.DatasetPath) == "" {
		return Report{}, errors.New("dataset path is required")
	}
	if cfg.MinimumDailyBars <= 0 {
		cfg.MinimumDailyBars = 200
	}
	r := Report{
		SchemaVersion: 1, GeneratedAt: time.Now().UTC(), DatasetPath: cfg.DatasetPath,
		SourceCheck: "NOT_PERFORMED", IntegrityStatus: "NOT_VERIFIED", RegistryStatus: "NOT_INSPECTED",
		CalendarStatus: "NOT_PROVIDED", MinimumDailyBars: cfg.MinimumDailyBars,
		CertificationStatus: StatusReview, ResearchEligibility: "NOT_GRANTED_BY_QUALITY_REPORT",
		Instruments: []InstrumentAssessment{}, Series: []SeriesAssessment{}, Issues: []Issue{}, Warnings: []string{},
		CorporateActions: CorporateActionAssessment{Status: "NOT_ASSESSED", AdjustedPriceStatus: "UNKNOWN", EvidenceProvided: false, ReviewRequired: true, Limitations: []string{
			"dataset candles do not by themselves prove whether historical prices are adjusted for splits, bonuses, rights issues, dividends, or other corporate actions",
			"no independently verified corporate-action event or adjustment-factor evidence was supplied",
		}},
		Limitations: []string{
			"quality certification is scoped to the supplied immutable dataset and explicit exchange calendar only",
			"SHA-256 verifies bytes; it does not authenticate the publisher or prove that source prices are authoritative",
			"calendar completeness depends on the supplied calendar and its independent authenticity is not verified here",
			"weekly and monthly coverage checks measure period presence, not provider-specific aggregation equivalence",
			"corporate-action and adjusted-price treatment is not established by this report",
			"this report does not change research approval, validate a strategy, or establish profitability",
			"offline historical data assessment only; no broker connection, credentials, live feeds, derivatives, or orders",
		},
	}

	// Inspect integrity before opening normalized candle content.
	inspection := datasetregistry.Inspect(cfg.DatasetPath)
	r.RegistryStatus = string(inspection.Status)
	r.Warnings = append(r.Warnings, inspection.Warnings...)
	if inspection.Status == datasetregistry.StatusRejected {
		r.IntegrityStatus = "REJECTED"
		r.CertificationStatus = StatusBlocked
		for _, detail := range inspection.Errors {
			r.Issues = append(r.Issues, Issue{Severity: "ERROR", Code: "DATASET_INTEGRITY", Detail: detail})
		}
		return finish(r)
	}

	provenance, err := datasetprovenance.Verify(cfg.DatasetPath, cfg.SourcePath)
	if err != nil {
		return Report{}, fmt.Errorf("verify dataset provenance: %w", err)
	}
	r.DatasetID, r.DatasetSHA256, r.ManifestSHA256 = provenance.DatasetID, provenance.DatasetSHA256, provenance.ManifestSHA256
	r.SourceCheck, r.IntegrityStatus, r.VerifiedRows = provenance.SourceCheck, provenance.Integrity, provenance.VerifiedRows
	r.Warnings = append(r.Warnings, provenance.Warnings...)
	for _, detail := range provenance.Errors {
		r.Issues = append(r.Issues, Issue{Severity: "ERROR", Code: "PROVENANCE", Detail: detail})
	}
	if provenance.Integrity != "PASS" {
		r.CertificationStatus = StatusBlocked
		return finish(r)
	}
	if provenance.SourceCheck == "MISMATCH" || provenance.SourceCheck == "ERROR" {
		r.Issues = append(r.Issues, Issue{Severity: "ERROR", Code: "SOURCE_HASH_MISMATCH", Detail: "supplied original source does not match the source hash recorded in the dataset manifest"})
		r.CertificationStatus = StatusBlocked
		return finish(r)
	}

	candlesPath := filepath.Join(cfg.DatasetPath, "candles.csv")
	candles, readReport, err := marketdata.ReadCSVWithOptions(candlesPath, marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		return Report{}, fmt.Errorf("read verified candles: %w", err)
	}
	for _, issue := range readReport.Issues {
		r.Issues = append(r.Issues, Issue{Severity: "ERROR", Code: issue.Code, Detail: fmt.Sprintf("row %d: %s", issue.Row, issue.Message)})
	}
	if readReport.DuplicateCandles > 0 {
		r.Issues = append(r.Issues, Issue{Severity: "ERROR", Code: "DUPLICATE_CANDLES", Detail: fmt.Sprintf("normalized dataset contains %d duplicate candle(s)", readReport.DuplicateCandles)})
	}
	if len(candles) == 0 {
		r.Issues = append(r.Issues, Issue{Severity: "ERROR", Code: "EMPTY_DATASET", Detail: "no valid normalized candles were found"})
		return finish(r)
	}

	groups := make(map[seriesKey][]marketdata.Candle)
	instrumentNames := make(map[string]bool)
	zeroVolume := make(map[seriesKey]int)
	for _, candle := range candles {
		inst := strings.ToUpper(strings.TrimSpace(candle.Instrument))
		interval := strings.ToLower(strings.TrimSpace(candle.Interval))
		key := seriesKey{inst, interval}
		groups[key] = append(groups[key], candle)
		instrumentNames[inst] = true
		if candle.Volume == 0 {
			zeroVolume[key]++
		}
	}
	keys := make([]seriesKey, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].instrument == keys[j].instrument {
			return keys[i].interval < keys[j].interval
		}
		return keys[i].instrument < keys[j].instrument
	})

	var coverage coverageaudit.Report
	var calendar *sessioncalendar.Calendar
	if strings.TrimSpace(cfg.CalendarPath) != "" {
		calendar, err = sessioncalendar.LoadJSON(cfg.CalendarPath)
		if err != nil {
			return Report{}, fmt.Errorf("load exchange calendar: %w", err)
		}
		coverage, err = coverageaudit.Audit(candles, coverageaudit.Config{Calendar: calendar})
		if err != nil {
			return Report{}, fmt.Errorf("audit calendar coverage: %w", err)
		}
		r.CalendarExchange = coverage.Exchange
		r.CalendarCoverage = coverage.CalendarCoverageStart + " through " + coverage.CalendarCoverageEnd
		r.CalendarStatus = "ASSESSED"
		for _, issue := range coverage.Issues {
			r.Issues = append(r.Issues, Issue{Severity: "ERROR", Code: issue.Code, Instrument: issue.Instrument, Interval: issue.Interval, Timestamp: issue.Timestamp, Detail: issue.Detail})
		}
	} else {
		r.Warnings = append(r.Warnings, "no exchange calendar supplied; expected-session completeness cannot be certified")
	}

	coverageByKey := make(map[seriesKey]coverageaudit.Series)
	for _, item := range coverage.Series {
		coverageByKey[seriesKey{item.Instrument, item.Interval}] = item
	}
	for _, key := range keys {
		rows := groups[key]
		sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.Before(rows[j].Timestamp) })
		first, last := rows[0].Timestamp, rows[len(rows)-1].Timestamp
		item := SeriesAssessment{Instrument: key.instrument, Interval: key.interval, Bars: len(rows), ZeroVolumeBars: zeroVolume[key], FirstTimestamp: first.Format(time.RFC3339), LastTimestamp: last.Format(time.RFC3339), CoverageStatus: "NOT_ASSESSED", Limitations: []string{}}
		if item.ZeroVolumeBars > 0 {
			r.Warnings = append(r.Warnings, fmt.Sprintf("%s %s contains %d zero-volume candle(s); confirm whether zero volume is valid for this instrument and source", key.instrument, key.interval, item.ZeroVolumeBars))
			item.Limitations = append(item.Limitations, "zero-volume candles require source-specific review; they are not automatically invalid")
		}
		if c, ok := coverageByKey[key]; ok {
			item.ExpectedBars, item.MissingBars, item.UnexpectedBars, item.CoveragePercent, item.CoverageStatus = c.Expected, c.Missing, c.Unexpected, c.CoveragePercent, c.Status
		}
		if key.interval == "1w" || key.interval == "week" || key.interval == "1mo" || key.interval == "1mth" || key.interval == "month" {
			item.Limitations = append(item.Limitations, "only period presence was checked; OHLCV equivalence to daily aggregation was not verified")
		}
		if key.interval != "1d" && key.interval != "day" && item.CoverageStatus == "UNSUPPORTED_INTERVAL_EXPECTED_COUNT_UNKNOWN" {
			item.Limitations = append(item.Limitations, "interval is not recognised for expected-bar counting")
		}
		r.Series = append(r.Series, item)
	}

	names := make([]string, 0, len(instrumentNames))
	for name := range instrumentNames {
		names = append(names, name)
	}
	sort.Strings(names)
	r.InstrumentCount = len(names)
	r.SeriesCount = len(r.Series)
	for _, name := range names {
		a := InstrumentAssessment{Instrument: name, MinimumDailyBars: cfg.MinimumDailyBars, HistoricalDepth: "NO_DAILY_HISTORY", DailyCoverage: "NOT_ASSESSED", Assessment: "REVIEW_REQUIRED", Reasons: []string{}}
		for _, s := range r.Series {
			if s.Instrument == name && (s.Interval == "1d" || s.Interval == "day") {
				a.DailyBars += s.Bars
				a.ZeroVolumeDailyBars += s.ZeroVolumeBars
				a.DailyCoverage = s.CoverageStatus
				a.MissingSessions += s.MissingBars
				a.UnexpectedDates += s.UnexpectedBars
			}
		}
		if a.DailyBars == 0 {
			a.Reasons = append(a.Reasons, "no daily candles are present for this instrument")
		} else if a.DailyBars < cfg.MinimumDailyBars {
			a.HistoricalDepth = "INSUFFICIENT"
			a.Reasons = append(a.Reasons, fmt.Sprintf("daily history has %d bars; configured minimum is %d", a.DailyBars, cfg.MinimumDailyBars))
		} else {
			a.HistoricalDepth = "MEETS_CONFIGURED_BAR_COUNT_ONLY"
			a.Reasons = append(a.Reasons, "bar-count threshold is met but does not prove listing-to-date history")
		}
		if calendar == nil {
			a.Reasons = append(a.Reasons, "exchange calendar was not supplied")
		} else if a.DailyCoverage != "COMPLETE_WITHIN_DECLARED_CALENDAR" {
			a.Reasons = append(a.Reasons, "daily coverage is incomplete or not certifiable within the supplied calendar")
		}
		if a.ZeroVolumeDailyBars > 0 {
			a.Reasons = append(a.Reasons, "zero-volume daily candles require source-specific review")
		}
		if len(a.Reasons) == 0 {
			a.Assessment = "QUALITY_CHECKS_PASS_WITH_LIMITATIONS"
		}
		r.Instruments = append(r.Instruments, a)
	}

	if hasSeverity(r.Issues, "ERROR") {
		r.CertificationStatus = StatusReview
	} else if len(r.Warnings) > 0 || calendar == nil || needsInstrumentReview(r.Instruments) {
		r.CertificationStatus = StatusReview
	} else {
		r.CertificationStatus = StatusLimited
	}
	if r.CertificationStatus == StatusLimited {
		r.Warnings = append(r.Warnings, "all configured quality checks passed within the declared scope, but corporate-action adjustment status remains unknown")
	}
	return finish(r)
}

func hasSeverity(issues []Issue, severity string) bool {
	for _, issue := range issues {
		if issue.Severity == severity {
			return true
		}
	}
	return false
}
func needsInstrumentReview(items []InstrumentAssessment) bool {
	for _, item := range items {
		if item.Assessment != "QUALITY_CHECKS_PASS_WITH_LIMITATIONS" {
			return true
		}
	}
	return false
}

func finish(r Report) (Report, error) {
	r.ReportSHA256 = ""
	b, err := json.Marshal(r)
	if err != nil {
		return Report{}, err
	}
	sum := sha256.Sum256(b)
	r.ReportSHA256 = hex.EncodeToString(sum[:])
	return r, nil
}

// VerifyReport checks the report fingerprint after clearing the stored digest.
func VerifyReport(report Report) bool {
	stored := report.ReportSHA256
	if len(stored) != 64 {
		return false
	}
	report.ReportSHA256 = ""
	b, err := json.Marshal(report)
	if err != nil {
		return false
	}
	sum := sha256.Sum256(b)
	return stored == hex.EncodeToString(sum[:])
}

// WriteReport writes a new certification report and refuses to overwrite prior evidence.
func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("report path is required")
	}
	if !VerifyReport(report) {
		return errors.New("report fingerprint is missing or invalid")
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
