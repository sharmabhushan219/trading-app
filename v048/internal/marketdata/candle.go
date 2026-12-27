package marketdata

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TimestampConvention describes how a source labels candle timestamps.
// Trading Gate stores every Candle.Timestamp using TimestampAtStart after
// ingestion/normalization.
type TimestampConvention string

const (
	TimestampAtStart TimestampConvention = "start"
	TimestampAtEnd   TimestampConvention = "end"
)

// CSVReadOptions controls source timestamp interpretation. Location defaults
// to Asia/Kolkata and timestamps are normalized to candle-start semantics.
type CSVReadOptions struct {
	Location            *time.Location
	TimestampConvention TimestampConvention
}

type Candle struct {
	Instrument string `json:"instrument"`
	Interval   string `json:"interval"`
	// Timestamp is always the candle START time in the exchange location.
	Timestamp time.Time `json:"timestamp"`
	Open      float64   `json:"open"`
	High      float64   `json:"high"`
	Low       float64   `json:"low"`
	Close     float64   `json:"close"`
	Volume    float64   `json:"volume"`
	Bid       *float64  `json:"bid,omitempty"`
	Ask       *float64  `json:"ask,omitempty"`
}

type Issue struct {
	Row     int    `json:"row"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Report struct {
	File                         string              `json:"file"`
	RowsRead                     int                 `json:"rows_read"`
	ValidRows                    int                 `json:"valid_rows"`
	Instruments                  []string            `json:"instruments"`
	Intervals                    []string            `json:"intervals"`
	FirstTimestamp               *time.Time          `json:"first_timestamp,omitempty"`
	LastTimestamp                *time.Time          `json:"last_timestamp,omitempty"`
	DuplicateCandles             int                 `json:"duplicate_candles"`
	Issues                       []Issue             `json:"issues"`
	MissingIntervals             []Gap               `json:"missing_intervals,omitempty"`
	SourceTimestampConvention    TimestampConvention `json:"source_timestamp_convention"`
	CanonicalTimestampConvention TimestampConvention `json:"canonical_timestamp_convention"`
}

type Gap struct {
	Instrument string    `json:"instrument"`
	Interval   string    `json:"interval"`
	From       time.Time `json:"from"`
	To         time.Time `json:"to"`
	Missing    int       `json:"missing_intervals"`
}

var requiredHeaders = []string{"instrument", "interval", "timestamp", "open", "high", "low", "close", "volume"}

func ReadCSV(path string) ([]Candle, Report, error) {
	return ReadCSVWithOptions(path, CSVReadOptions{})
}

// ReadCSVWithOptions reads a source CSV, interprets naive timestamps in the
// configured exchange location, and normalizes all timestamps to candle-start
// semantics. The returned candles are therefore canonical for downstream
// packages.
func ReadCSVWithOptions(path string, options CSVReadOptions) ([]Candle, Report, error) {
	location := options.Location
	if location == nil {
		var err error
		location, err = time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return nil, Report{}, fmt.Errorf("load default exchange timezone: %w", err)
		}
	}
	convention := options.TimestampConvention
	if convention == "" {
		convention = TimestampAtStart
	}
	if convention != TimestampAtStart && convention != TimestampAtEnd {
		return nil, Report{}, fmt.Errorf("timestamp convention must be %q or %q", TimestampAtStart, TimestampAtEnd)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, Report{}, fmt.Errorf("open input: %w", err)
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, Report{}, fmt.Errorf("read CSV header: %w", err)
	}
	indices := map[string]int{}
	for i, name := range header {
		indices[strings.ToLower(strings.TrimSpace(name))] = i
	}
	for _, name := range requiredHeaders {
		if _, ok := indices[name]; !ok {
			return nil, Report{}, fmt.Errorf("missing required CSV column %q", name)
		}
	}

	rows := make([]Candle, 0)
	report := Report{File: path, Issues: []Issue{}, SourceTimestampConvention: convention, CanonicalTimestampConvention: TimestampAtStart}
	seen := map[string]int{}
	instrumentSet := map[string]bool{}
	intervalSet := map[string]bool{}
	rowNo := 1
	for {
		fields, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		rowNo++
		if readErr != nil {
			report.Issues = append(report.Issues, Issue{Row: rowNo, Code: "csv_read_error", Message: readErr.Error()})
			continue
		}
		report.RowsRead++
		get := func(key string) string {
			i, ok := indices[key]
			if !ok || i >= len(fields) {
				return ""
			}
			return strings.TrimSpace(fields[i])
		}
		c, parseErr := parseRow(get, location, convention)
		if parseErr != nil {
			report.Issues = append(report.Issues, Issue{Row: rowNo, Code: "invalid_row", Message: parseErr.Error()})
			continue
		}
		if issue := validateCandle(c); issue != "" {
			report.Issues = append(report.Issues, Issue{Row: rowNo, Code: "invalid_ohlcv", Message: issue})
			continue
		}
		key := c.Instrument + "|" + c.Interval + "|" + c.Timestamp.UTC().Format(time.RFC3339Nano)
		if firstRow, ok := seen[key]; ok {
			report.DuplicateCandles++
			report.Issues = append(report.Issues, Issue{Row: rowNo, Code: "duplicate", Message: fmt.Sprintf("duplicate candle; first seen at row %d", firstRow)})
			continue
		}
		seen[key] = rowNo
		rows = append(rows, c)
		instrumentSet[c.Instrument] = true
		intervalSet[c.Interval] = true
		report.ValidRows++
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Instrument != rows[j].Instrument {
			return rows[i].Instrument < rows[j].Instrument
		}
		if rows[i].Interval != rows[j].Interval {
			return rows[i].Interval < rows[j].Interval
		}
		return rows[i].Timestamp.Before(rows[j].Timestamp)
	})
	for s := range instrumentSet {
		report.Instruments = append(report.Instruments, s)
	}
	sort.Strings(report.Instruments)
	for s := range intervalSet {
		report.Intervals = append(report.Intervals, s)
	}
	sort.Strings(report.Intervals)
	if len(rows) > 0 {
		first, last := rows[0].Timestamp, rows[0].Timestamp
		for _, r := range rows {
			if r.Timestamp.Before(first) {
				first = r.Timestamp
			}
			if r.Timestamp.After(last) {
				last = r.Timestamp
			}
		}
		report.FirstTimestamp = &first
		report.LastTimestamp = &last
	}
	report.MissingIntervals = FindGaps(rows)
	return rows, report, nil
}

func parseRow(get func(string) string, location *time.Location, convention TimestampConvention) (Candle, error) {
	instrument := get("instrument")
	interval := strings.ToLower(get("interval"))
	if instrument == "" || interval == "" {
		return Candle{}, errors.New("instrument and interval must not be empty")
	}
	ts, err := parseTimestamp(get("timestamp"), location)
	if err != nil {
		return Candle{}, fmt.Errorf("timestamp: %w", err)
	}
	ts, err = NormalizeTimestamp(ts, interval, convention)
	if err != nil {
		return Candle{}, fmt.Errorf("timestamp: %w", err)
	}
	ts = ts.In(location)
	vals := map[string]float64{}
	for _, key := range []string{"open", "high", "low", "close", "volume"} {
		v, e := strconv.ParseFloat(get(key), 64)
		if e != nil {
			return Candle{}, fmt.Errorf("%s: %w", key, e)
		}
		vals[key] = v
	}
	c := Candle{Instrument: instrument, Interval: interval, Timestamp: ts, Open: vals["open"], High: vals["high"], Low: vals["low"], Close: vals["close"], Volume: vals["volume"]}
	if bid := get("bid"); bid != "" {
		v, e := strconv.ParseFloat(bid, 64)
		if e != nil {
			return Candle{}, fmt.Errorf("bid: %w", e)
		}
		c.Bid = &v
	}
	if ask := get("ask"); ask != "" {
		v, e := strconv.ParseFloat(ask, 64)
		if e != nil {
			return Candle{}, fmt.Errorf("ask: %w", e)
		}
		c.Ask = &v
	}
	return c, nil
}

func validateCandle(c Candle) string {
	if strings.TrimSpace(c.Instrument) == "" {
		return "instrument must not be empty"
	}
	if strings.TrimSpace(c.Interval) == "" {
		return "interval must not be empty"
	}
	if c.Timestamp.IsZero() {
		return "timestamp must not be zero"
	}
	for _, field := range []struct {
		name  string
		value float64
	}{
		{name: "open", value: c.Open},
		{name: "high", value: c.High},
		{name: "low", value: c.Low},
		{name: "close", value: c.Close},
		{name: "volume", value: c.Volume},
	} {
		if math.IsNaN(field.value) || math.IsInf(field.value, 0) {
			return field.name + " must be finite"
		}
	}
	if c.Open <= 0 || c.High <= 0 || c.Low <= 0 || c.Close <= 0 {
		return "OHLC prices must be positive"
	}
	if c.Volume < 0 {
		return "volume cannot be negative"
	}
	if c.High < c.Low {
		return "high is below low"
	}
	if c.High < c.Open || c.High < c.Close {
		return "high must be greater than or equal to open and close"
	}
	if c.Low > c.Open || c.Low > c.Close {
		return "low must be less than or equal to open and close"
	}
	if c.Bid != nil {
		if math.IsNaN(*c.Bid) || math.IsInf(*c.Bid, 0) {
			return "bid must be finite when supplied"
		}
		if *c.Bid <= 0 {
			return "bid must be positive when supplied"
		}
	}
	if c.Ask != nil {
		if math.IsNaN(*c.Ask) || math.IsInf(*c.Ask, 0) {
			return "ask must be finite when supplied"
		}
		if *c.Ask <= 0 {
			return "ask must be positive when supplied"
		}
	}
	if c.Bid != nil && c.Ask != nil && *c.Bid > *c.Ask {
		return "bid exceeds ask"
	}
	return ""
}

func FindGaps(rows []Candle) []Gap {
	if len(rows) < 2 {
		return nil
	}
	var gaps []Gap
	for i := 1; i < len(rows); i++ {
		prev, cur := rows[i-1], rows[i]
		if prev.Instrument != cur.Instrument || prev.Interval != cur.Interval || !sameDate(prev.Timestamp, cur.Timestamp) {
			continue
		}
		step, ok := intervalDuration(cur.Interval)
		if !ok {
			continue
		}
		delta := cur.Timestamp.Sub(prev.Timestamp)
		if delta > step {
			missing := int(delta/step) - 1
			if missing > 0 {
				gaps = append(gaps, Gap{Instrument: cur.Instrument, Interval: cur.Interval, From: prev.Timestamp, To: cur.Timestamp, Missing: missing})
			}
		}
	}
	return gaps
}

func intervalDuration(v string) (time.Duration, bool) {
	switch v {
	case "1m", "minute":
		return time.Minute, true
	case "3m", "3minute":
		return 3 * time.Minute, true
	case "5m", "5minute":
		return 5 * time.Minute, true
	case "15m", "15minute":
		return 15 * time.Minute, true
	case "30m", "30minute":
		return 30 * time.Minute, true
	case "1h", "60minute":
		return time.Hour, true
	case "1d", "day":
		return 24 * time.Hour, true
	}
	return 0, false
}
func sameDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
func parseTimestamp(value string, defaultLocation *time.Location) (time.Time, error) {
	if defaultLocation == nil {
		return time.Time{}, errors.New("default timestamp location must not be nil")
	}
	value = strings.TrimSpace(value)
	// Parse timezone-bearing forms first. time.Parse preserves their instant.
	explicitLayouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04Z07:00",
	}
	for _, layout := range explicitLayouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.In(defaultLocation), nil
		}
	}
	// Naive timestamps are exchange-local, never implicitly UTC.
	localLayouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006/01/02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
	}
	for _, layout := range localLayouts {
		if parsed, err := time.ParseInLocation(layout, value, defaultLocation); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported time format %q", value)
}

// IntervalDuration returns the duration represented by a supported candle
// interval. Calendar intervals (weeks/months) are intentionally not included.
func IntervalDuration(value string) (time.Duration, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1m", "minute":
		return time.Minute, true
	case "3m", "3minute":
		return 3 * time.Minute, true
	case "5m", "5minute":
		return 5 * time.Minute, true
	case "15m", "15minute":
		return 15 * time.Minute, true
	case "30m", "30minute":
		return 30 * time.Minute, true
	case "1h", "60minute":
		return time.Hour, true
	case "1d", "day":
		return 24 * time.Hour, true
	default:
		return 0, false
	}
}

// NormalizeTimestamp converts a source timestamp into canonical candle-start
// semantics. It does not change the represented location or exchange instant
// beyond the source convention's start/end adjustment.
func NormalizeTimestamp(timestamp time.Time, interval string, sourceConvention TimestampConvention) (time.Time, error) {
	if timestamp.IsZero() {
		return time.Time{}, errors.New("timestamp must not be zero")
	}
	if sourceConvention == "" || sourceConvention == TimestampAtStart {
		return timestamp, nil
	}
	if sourceConvention != TimestampAtEnd {
		return time.Time{}, fmt.Errorf("unsupported timestamp convention %q", sourceConvention)
	}
	normalizedInterval := strings.ToLower(strings.TrimSpace(interval))
	if normalizedInterval == "1d" || normalizedInterval == "day" || normalizedInterval == "1w" || normalizedInterval == "1mo" {
		return time.Time{}, fmt.Errorf("end-timestamp normalization for calendar intervals such as %q requires an exchange-session calendar; normalize it in a session-aware source adapter", interval)
	}
	duration, ok := IntervalDuration(interval)
	if !ok {
		return time.Time{}, fmt.Errorf("cannot normalize end timestamp for unsupported interval %q", interval)
	}
	return timestamp.Add(-duration), nil
}

// NormalizeCandles returns a copy of candles whose timestamps all represent
// candle starts. The caller remains responsible for ensuring the supplied
// convention accurately describes the source dataset.
func NormalizeCandles(candles []Candle, sourceConvention TimestampConvention, location *time.Location) ([]Candle, error) {
	if location == nil {
		var err error
		location, err = time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return nil, fmt.Errorf("load default exchange timezone: %w", err)
		}
	}
	if sourceConvention == "" {
		sourceConvention = TimestampAtStart
	}
	if sourceConvention != TimestampAtStart && sourceConvention != TimestampAtEnd {
		return nil, fmt.Errorf("timestamp convention must be %q or %q", TimestampAtStart, TimestampAtEnd)
	}
	out := make([]Candle, len(candles))
	for i, candle := range candles {
		timestamp, err := NormalizeTimestamp(candle.Timestamp, candle.Interval, sourceConvention)
		if err != nil {
			return nil, fmt.Errorf("normalize candle %d (%s): %w", i, candle.Instrument, err)
		}
		candle.Timestamp = timestamp.In(location)
		out[i] = candle
	}
	return out, nil
}

func WriteNormalizedCSV(path string, rows []Candle) error {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return fmt.Errorf("create normalized CSV directory: %w", err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"instrument", "interval", "timestamp", "open", "high", "low", "close", "volume", "bid", "ask"}); err != nil {
		return err
	}
	for _, c := range rows {
		bid, ask := "", ""
		if c.Bid != nil {
			bid = strconv.FormatFloat(*c.Bid, 'f', -1, 64)
		}
		if c.Ask != nil {
			ask = strconv.FormatFloat(*c.Ask, 'f', -1, 64)
		}
		record := []string{c.Instrument, c.Interval, c.Timestamp.Format(time.RFC3339Nano), strconv.FormatFloat(c.Open, 'f', -1, 64), strconv.FormatFloat(c.High, 'f', -1, 64), strconv.FormatFloat(c.Low, 'f', -1, 64), strconv.FormatFloat(c.Close, 'f', -1, 64), strconv.FormatFloat(c.Volume, 'f', -1, 64), bid, ask}
		if err := w.Write(record); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// ValidateCandle checks the OHLCV and optional bid/ask invariants used by
// ReadCSV. It is exported so other internal packages can validate candles
// created in memory, not only candles read from CSV.
func ValidateCandle(c Candle) error {
	if issue := validateCandle(c); issue != "" {
		return errors.New(issue)
	}
	return nil
}
