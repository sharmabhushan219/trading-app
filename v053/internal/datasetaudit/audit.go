// Package datasetaudit performs offline integrity checks across a normalized
// instrument master, historical candles, and an explicit exchange-session window.
// It does not infer missing exchange data or connect to a broker.
package datasetaudit

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

var (
	ErrInvalidConfig = errors.New("invalid dataset audit configuration")
)

type SeriesKey struct {
	Instrument string `json:"instrument"`
	Interval   string `json:"interval"`
}

type Config struct {
	Provider       string
	SessionDate    time.Time
	WindowStart    string // HH:MM in Location; inclusive candle-start boundary.
	WindowEnd      string // HH:MM in Location; exclusive boundary.
	Location       *time.Location
	ExpectedSeries []SeriesKey
	Holidays       map[string]string // YYYY-MM-DD -> reason
}

type Finding struct {
	Severity   string `json:"severity"`
	Code       string `json:"code"`
	Instrument string `json:"instrument,omitempty"`
	Interval   string `json:"interval,omitempty"`
	Message    string `json:"message"`
}

type SeriesCoverage struct {
	Instrument        string      `json:"instrument"`
	InstrumentType    string      `json:"instrument_type,omitempty"`
	Interval          string      `json:"interval"`
	ExpectedBars      int         `json:"expected_bars"`
	ActualBars        int         `json:"actual_bars"`
	MissingBars       int         `json:"missing_bars"`
	CoveragePercent   float64     `json:"coverage_percent"`
	MissingTimestamps []time.Time `json:"missing_timestamps,omitempty"`
}

type Report struct {
	Status                       string                         `json:"status"`
	Provider                     string                         `json:"provider"`
	SessionDate                  string                         `json:"session_date"`
	WindowStart                  time.Time                      `json:"window_start_inclusive"`
	WindowEnd                    time.Time                      `json:"window_end_exclusive"`
	TimestampConvention          marketdata.TimestampConvention `json:"timestamp_convention"` // canonical internal convention
	SourceTimestampConvention    marketdata.TimestampConvention `json:"source_timestamp_convention"`
	CanonicalTimestampConvention marketdata.TimestampConvention `json:"canonical_timestamp_convention"`
	InputRows                    int                            `json:"input_rows"`
	ValidCandles                 int                            `json:"valid_candles"`
	ExpectedSeries               int                            `json:"expected_series"`
	Series                       []SeriesCoverage               `json:"series_coverage"`
	Findings                     []Finding                      `json:"findings"`
	ErrorCount                   int                            `json:"error_count"`
	WarningCount                 int                            `json:"warning_count"`
	MissingBarsTotal             int                            `json:"missing_bars_total"`
}

type seriesID struct {
	instrument string
	interval   string
}

// Audit compares canonical candle-start data with an explicit list of required
// instrument/interval series. Source files should be normalized during import
// with marketdata.ReadCSVWithOptions before this function is called.
// WindowStart is inclusive and WindowEnd is exclusive.
func Audit(
	master *instruments.Master,
	provider string,
	candles []marketdata.Candle,
	sourceReport marketdata.Report,
	cfg Config,
) (Report, error) {
	if master == nil {
		return Report{}, fmt.Errorf("%w: instrument master is nil", ErrInvalidConfig)
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return Report{}, fmt.Errorf("%w: provider is required", ErrInvalidConfig)
	}
	if cfg.Location == nil {
		return Report{}, fmt.Errorf("%w: exchange location is required", ErrInvalidConfig)
	}
	if cfg.SessionDate.IsZero() {
		return Report{}, fmt.Errorf("%w: session date is required", ErrInvalidConfig)
	}
	if len(cfg.ExpectedSeries) == 0 {
		return Report{}, fmt.Errorf("%w: at least one expected instrument/interval series is required", ErrInvalidConfig)
	}
	startClock, err := time.Parse("15:04", cfg.WindowStart)
	if err != nil {
		return Report{}, fmt.Errorf("%w: invalid window start %q (expected HH:MM)", ErrInvalidConfig, cfg.WindowStart)
	}
	endClock, err := time.Parse("15:04", cfg.WindowEnd)
	if err != nil {
		return Report{}, fmt.Errorf("%w: invalid window end %q (expected HH:MM)", ErrInvalidConfig, cfg.WindowEnd)
	}
	localDate := cfg.SessionDate.In(cfg.Location)
	y, m, d := localDate.Date()
	date := time.Date(y, m, d, 0, 0, 0, 0, cfg.Location)
	windowStart := time.Date(y, m, d, startClock.Hour(), startClock.Minute(), 0, 0, cfg.Location)
	windowEnd := time.Date(y, m, d, endClock.Hour(), endClock.Minute(), 0, 0, cfg.Location)
	if !windowEnd.After(windowStart) {
		return Report{}, fmt.Errorf("%w: window end must be after window start", ErrInvalidConfig)
	}

	sourceConvention := sourceReport.SourceTimestampConvention
	if sourceConvention == "" {
		sourceConvention = marketdata.TimestampAtStart
	}
	canonicalConvention := sourceReport.CanonicalTimestampConvention
	if canonicalConvention == "" {
		canonicalConvention = marketdata.TimestampAtStart
	}
	report := Report{
		Status:                       "PASS",
		Provider:                     provider,
		SessionDate:                  date.Format("2006-01-02"),
		WindowStart:                  windowStart,
		WindowEnd:                    windowEnd,
		TimestampConvention:          marketdata.TimestampAtStart,
		SourceTimestampConvention:    sourceConvention,
		CanonicalTimestampConvention: canonicalConvention,
		InputRows:                    sourceReport.RowsRead,
		ValidCandles:                 len(candles),
		ExpectedSeries:               len(cfg.ExpectedSeries),
		Series:                       make([]SeriesCoverage, 0, len(cfg.ExpectedSeries)),
		Findings:                     []Finding{},
	}

	addFinding := func(severity, code, instrument, interval, message string) {
		report.Findings = append(report.Findings, Finding{Severity: severity, Code: code, Instrument: instrument, Interval: interval, Message: message})
		if severity == "ERROR" {
			report.ErrorCount++
		} else if severity == "WARNING" {
			report.WarningCount++
		}
	}

	if canonicalConvention != marketdata.TimestampAtStart {
		addFinding("ERROR", "non_canonical_timestamp_convention", "", "", fmt.Sprintf("audit requires canonical candle-start timestamps; source report declares %q", canonicalConvention))
	}

	if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
		addFinding("ERROR", "non_trading_weekday", "", "", date.Format("2006-01-02")+" falls on a weekend")
	}
	if reason, holiday := cfg.Holidays[date.Format("2006-01-02")]; holiday {
		if strings.TrimSpace(reason) == "" {
			reason = "listed in supplied holiday calendar"
		}
		addFinding("ERROR", "exchange_holiday", "", "", date.Format("2006-01-02")+" is a configured exchange holiday: "+reason)
	}

	// The CSV loader excludes invalid and duplicate rows from candles, so retain
	// those source-level findings instead of silently losing their existence.
	for _, issue := range sourceReport.Issues {
		severity := "ERROR"
		code := "source_" + issue.Code
		addFinding(severity, code, "", "", fmt.Sprintf("source row %d: %s", issue.Row, issue.Message))
	}

	expected := make(map[seriesID]struct{}, len(cfg.ExpectedSeries))
	coverageByKey := make(map[seriesID]*SeriesCoverage, len(cfg.ExpectedSeries))
	for _, raw := range cfg.ExpectedSeries {
		key := seriesID{instrument: strings.ToUpper(strings.TrimSpace(raw.Instrument)), interval: normalizeInterval(raw.Interval)}
		if key.instrument == "" || key.interval == "" {
			return Report{}, fmt.Errorf("%w: expected series contains an empty instrument or interval", ErrInvalidConfig)
		}
		if _, ok := expected[key]; ok {
			return Report{}, fmt.Errorf("%w: duplicate expected series %s/%s", ErrInvalidConfig, key.instrument, key.interval)
		}
		if _, ok := intervalDuration(key.interval); !ok {
			return Report{}, fmt.Errorf("%w: unsupported interval %q (supported: 1m, 5m, 15m, 30m, 1h)", ErrInvalidConfig, key.interval)
		}
		if _, err := master.FindByProviderSymbol(provider, key.instrument); err != nil {
			addFinding("ERROR", "expected_instrument_unresolved", key.instrument, key.interval, err.Error())
		}
		expected[key] = struct{}{}
		coverageByKey[key] = &SeriesCoverage{Instrument: key.instrument, Interval: key.interval}
	}

	actualTimestamps := make(map[seriesID]map[int64]struct{}, len(expected))
	for key := range expected {
		actualTimestamps[key] = make(map[int64]struct{})
	}
	seenCandles := make(map[string]struct{}, len(candles))

	for i, candle := range candles {
		instrument, resolveErr := master.FindByProviderSymbol(provider, candle.Instrument)
		if resolveErr != nil {
			addFinding("ERROR", "instrument_unresolved", candle.Instrument, candle.Interval, fmt.Sprintf("candle %d: %v", i+1, resolveErr))
			continue
		}
		if err := marketdata.ValidateCandle(candle); err != nil {
			addFinding("ERROR", "invalid_candle", candle.Instrument, candle.Interval, fmt.Sprintf("candle %d: %v", i+1, err))
			continue
		}
		localTS := candle.Timestamp.In(cfg.Location)
		if localTS.IsZero() || localTS.Year() != y || localTS.Month() != m || localTS.Day() != d {
			addFinding("ERROR", "wrong_session_date", candle.Instrument, candle.Interval, "candle timestamp is outside the audited session date")
			continue
		}
		interval := normalizeInterval(candle.Interval)
		key := seriesID{instrument: strings.ToUpper(strings.TrimSpace(candle.Instrument)), interval: interval}
		if _, ok := expected[key]; !ok {
			addFinding("ERROR", "unexpected_series", candle.Instrument, interval, "candle series was not declared in the expected-series list")
			continue
		}
		step, _ := intervalDuration(interval)
		if localTS.Before(windowStart) || !localTS.Before(windowEnd) || localTS.Add(step).After(windowEnd) {
			addFinding("ERROR", "outside_audit_window", candle.Instrument, interval, "candle is outside the complete-bar audit window")
			continue
		}
		if localTS.Nanosecond() != 0 || localTS.Second() != 0 || localTS.Sub(windowStart)%step != 0 {
			addFinding("ERROR", "misaligned_timestamp", candle.Instrument, interval, "candle start is not aligned to the configured session window and interval")
			continue
		}
		duplicateKey := fmt.Sprintf("%s|%s|%d", key.instrument, key.interval, localTS.UnixNano())
		if _, exists := seenCandles[duplicateKey]; exists {
			addFinding("ERROR", "duplicate_candle", candle.Instrument, interval, "duplicate normalized candle timestamp")
			continue
		}
		seenCandles[duplicateKey] = struct{}{}
		if instrument.Type == instruments.TypeOption {
			candleDate := time.Date(localTS.Year(), localTS.Month(), localTS.Day(), 0, 0, 0, 0, cfg.Location)
			expiry := instrument.Expiry.In(cfg.Location)
			expiryDate := time.Date(expiry.Year(), expiry.Month(), expiry.Day(), 0, 0, 0, 0, cfg.Location)
			if candleDate.After(expiryDate) {
				addFinding("ERROR", "option_after_expiry", candle.Instrument, interval, "option candle occurs after the contract expiry date")
				continue
			}
		}
		actualTimestamps[key][localTS.UnixNano()] = struct{}{}
		coverageByKey[key].InstrumentType = string(instrument.Type)
	}

	keys := make([]seriesID, 0, len(expected))
	for key := range expected {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].instrument != keys[j].instrument {
			return keys[i].instrument < keys[j].instrument
		}
		return keys[i].interval < keys[j].interval
	})

	for _, key := range keys {
		coverage := coverageByKey[key]
		step, _ := intervalDuration(key.interval)
		for ts := windowStart; !ts.Add(step).After(windowEnd); ts = ts.Add(step) {
			coverage.ExpectedBars++
			if _, ok := actualTimestamps[key][ts.UnixNano()]; ok {
				coverage.ActualBars++
			} else {
				coverage.MissingBars++
				coverage.MissingTimestamps = append(coverage.MissingTimestamps, ts)
			}
		}
		if coverage.ExpectedBars > 0 {
			coverage.CoveragePercent = math.Round((float64(coverage.ActualBars)/float64(coverage.ExpectedBars))*10000) / 100
		}
		report.MissingBarsTotal += coverage.MissingBars
		if coverage.MissingBars > 0 {
			addFinding("WARNING", "missing_candles", key.instrument, key.interval, fmt.Sprintf("%d of %d expected candle starts are missing", coverage.MissingBars, coverage.ExpectedBars))
		}
		report.Series = append(report.Series, *coverage)
	}

	if report.ErrorCount > 0 {
		report.Status = "FAIL"
	} else if report.MissingBarsTotal > 0 {
		report.Status = "INCOMPLETE"
	}
	return report, nil
}

func normalizeInterval(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "minute":
		return "1m"
	case "3minute":
		return "3m"
	case "5minute":
		return "5m"
	case "15minute":
		return "15m"
	case "30minute":
		return "30m"
	case "60minute":
		return "1h"
	default:
		return v
	}
}

func intervalDuration(value string) (time.Duration, bool) {
	switch value {
	case "1m":
		return time.Minute, true
	case "3m":
		return 3 * time.Minute, true
	case "5m":
		return 5 * time.Minute, true
	case "15m":
		return 15 * time.Minute, true
	case "30m":
		return 30 * time.Minute, true
	case "1h":
		return time.Hour, true
	default:
		return 0, false
	}
}
