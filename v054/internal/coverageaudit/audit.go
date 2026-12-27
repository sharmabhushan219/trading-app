// Package coverageaudit measures historical candle coverage against an explicit
// exchange calendar. It reports evidence; it never repairs or promotes datasets.
package coverageaudit

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

type Config struct{ Calendar *sessioncalendar.Calendar }
type Issue struct {
	Code       string `json:"code"`
	Instrument string `json:"instrument,omitempty"`
	Interval   string `json:"interval,omitempty"`
	Timestamp  string `json:"timestamp,omitempty"`
	Detail     string `json:"detail"`
}
type Series struct {
	Instrument        string   `json:"instrument"`
	Interval          string   `json:"interval"`
	Observed          int      `json:"observed"`
	Expected          int      `json:"expected,omitempty"`
	Missing           int      `json:"missing,omitempty"`
	Unexpected        int      `json:"unexpected,omitempty"`
	CoveragePercent   float64  `json:"coverage_percent,omitempty"`
	Status            string   `json:"status"`
	MissingTimestamps []string `json:"missing_timestamps,omitempty"`
}
type Report struct {
	SchemaVersion         int      `json:"schema_version"`
	Exchange              string   `json:"exchange,omitempty"`
	CalendarCoverageStart string   `json:"calendar_coverage_start,omitempty"`
	CalendarCoverageEnd   string   `json:"calendar_coverage_end,omitempty"`
	Instruments           int      `json:"instruments"`
	SeriesCount           int      `json:"series_count"`
	IssueCount            int      `json:"issue_count"`
	Series                []Series `json:"series"`
	Issues                []Issue  `json:"issues"`
	Limitations           []string `json:"limitations"`
}

type key struct{ instrument, interval string }

func Audit(candles []marketdata.Candle, cfg Config) (Report, error) {
	if len(candles) == 0 {
		return Report{}, fmt.Errorf("at least one candle is required")
	}
	if cfg.Calendar == nil || cfg.Calendar.Location == nil {
		return Report{}, fmt.Errorf("an explicit exchange calendar is required")
	}
	loc := cfg.Calendar.Location
	r := Report{SchemaVersion: 1, Exchange: cfg.Calendar.Exchange, CalendarCoverageStart: cfg.Calendar.CoverageStart.Format("2006-01-02"), CalendarCoverageEnd: cfg.Calendar.CoverageEnd.Format("2006-01-02"), Series: []Series{}, Issues: []Issue{}, Limitations: []string{"coverage is assessed only within the supplied calendar coverage; calendar authenticity is not independently verified", "weekly and monthly bars are checked for period presence, not source-specific aggregation equivalence", "this audit does not repair candles, authenticate providers, or approve a dataset", "offline historical data quality only; no broker connections, credentials, or orders"}}
	grouped := map[key][]marketdata.Candle{}
	seen := map[string]bool{}
	instruments := map[string]bool{}
	for i, c := range candles {
		inst := strings.ToUpper(strings.TrimSpace(c.Instrument))
		interval := strings.ToLower(strings.TrimSpace(c.Interval))
		if inst == "" || interval == "" {
			r.Issues = append(r.Issues, Issue{Code: "MISSING_IDENTITY", Detail: fmt.Sprintf("row %d has empty instrument or interval", i+1)})
			continue
		}
		c.Instrument = inst
		c.Interval = interval
		instruments[inst] = true
		if err := marketdata.ValidateCandle(c); err != nil {
			r.Issues = append(r.Issues, Issue{Code: "INVALID_OHLCV", Instrument: inst, Interval: interval, Timestamp: c.Timestamp.In(loc).Format(time.RFC3339), Detail: fmt.Sprintf("row %d: %v", i+1, err)})
			continue
		}
		if !cfg.Calendar.IsCovered(c.Timestamp) {
			r.Issues = append(r.Issues, Issue{Code: "OUTSIDE_CALENDAR_COVERAGE", Instrument: inst, Interval: interval, Timestamp: c.Timestamp.In(loc).Format(time.RFC3339), Detail: "candle date is outside declared calendar coverage"})
			continue
		}
		sk := key{inst, interval}
		id := inst + "|" + interval + "|" + c.Timestamp.UTC().Format(time.RFC3339Nano)
		if seen[id] {
			r.Issues = append(r.Issues, Issue{Code: "DUPLICATE_CANDLE", Instrument: inst, Interval: interval, Timestamp: c.Timestamp.In(loc).Format(time.RFC3339), Detail: "duplicate instrument/interval/timestamp"})
			continue
		}
		seen[id] = true
		grouped[sk] = append(grouped[sk], c)
	}
	keys := make([]key, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].instrument == keys[j].instrument {
			return keys[i].interval < keys[j].interval
		}
		return keys[i].instrument < keys[j].instrument
	})
	for _, k := range keys {
		rows := grouped[k]
		sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.Before(rows[j].Timestamp) })
		s := Series{Instrument: k.instrument, Interval: k.interval, Observed: len(rows), Status: "OBSERVED_ONLY"}
		switch k.interval {
		case "1d", "day":
			expected := map[string]bool{}
			for _, sess := range cfg.Calendar.SessionsBetween(cfg.Calendar.CoverageStart, cfg.Calendar.CoverageEnd) {
				expected[sess.Date.In(loc).Format("2006-01-02")] = true
			}
			observed := map[string]bool{}
			for _, c := range rows {
				d := c.Timestamp.In(loc).Format("2006-01-02")
				if _, ok := cfg.Calendar.SessionFor(c.Timestamp); !ok {
					s.Unexpected++
				}
				observed[d] = true
			}
			s.Expected = len(expected)
			for d := range expected {
				if !observed[d] {
					s.Missing++
					s.MissingTimestamps = append(s.MissingTimestamps, d)
				}
			}
		case "1w", "week", "1mo", "1mth", "month":
			monthly := strings.Contains(k.interval, "mo") || k.interval == "month"
			periodKey := func(d time.Time) string {
				if monthly {
					return d.In(loc).Format("2006-01")
				}
				y, w := d.In(loc).ISOWeek()
				return fmt.Sprintf("%04d-W%02d", y, w)
			}
			expectedPeriods, observedPeriods := map[string]bool{}, map[string]bool{}
			for _, sess := range cfg.Calendar.SessionsBetween(cfg.Calendar.CoverageStart, cfg.Calendar.CoverageEnd) {
				expectedPeriods[periodKey(sess.Date)] = true
			}
			for _, c := range rows {
				observedPeriods[periodKey(c.Timestamp)] = true
				if _, ok := cfg.Calendar.SessionFor(c.Timestamp); !ok {
					s.Unexpected++
				}
			}
			s.Expected = len(expectedPeriods)
			for period := range expectedPeriods {
				if !observedPeriods[period] {
					s.Missing++
					s.MissingTimestamps = append(s.MissingTimestamps, period)
				}
			}
			s.Status = "PERIOD_PRESENCE_ONLY_AGGREGATION_NOT_VERIFIED"
		default:
			if duration, ok := intervalDuration(k.interval); ok {
				expected := map[string]bool{}
				for _, sess := range cfg.Calendar.SessionsBetween(cfg.Calendar.CoverageStart, cfg.Calendar.CoverageEnd) {
					for _, seg := range sess.Segments {
						for t := seg.Open; t.Before(seg.Close); t = t.Add(duration) {
							expected[t.UTC().Format(time.RFC3339Nano)] = true
						}
					}
				}
				observed := map[string]bool{}
				for _, c := range rows {
					ts := c.Timestamp.UTC().Format(time.RFC3339Nano)
					observed[ts] = true
					if !expected[ts] {
						s.Unexpected++
					}
				}
				s.Expected = len(expected)
				for ts := range expected {
					if !observed[ts] {
						s.Missing++
						if len(s.MissingTimestamps) < 100 {
							s.MissingTimestamps = append(s.MissingTimestamps, ts)
						}
					}
				}
			} else {
				s.Status = "UNSUPPORTED_INTERVAL_EXPECTED_COUNT_UNKNOWN"
			}
		}
		if s.Expected > 0 {
			s.CoveragePercent = float64(s.Observed-s.Unexpected) / float64(s.Expected) * 100
			if s.CoveragePercent < 0 {
				s.CoveragePercent = 0
			}
			if s.Missing == 0 && s.Unexpected == 0 {
				if s.Status == "OBSERVED_ONLY" {
					s.Status = "COMPLETE_WITHIN_DECLARED_CALENDAR"
				}
			} else if strings.HasPrefix(s.Status, "PERIOD_PRESENCE_ONLY") {
				s.Status = "INCOMPLETE_PERIOD_COVERAGE"
			} else {
				s.Status = "INCOMPLETE"
			}
		}
		sort.Strings(s.MissingTimestamps)
		r.Series = append(r.Series, s)
	}
	r.Instruments = len(instruments)
	r.SeriesCount = len(r.Series)
	r.IssueCount = len(r.Issues)
	return r, nil
}
func intervalDuration(v string) (time.Duration, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if strings.HasSuffix(v, "m") {
		n := strings.TrimSuffix(v, "m")
		var x int
		if _, e := fmt.Sscanf(n, "%d", &x); e == nil && x > 0 {
			return time.Duration(x) * time.Minute, true
		}
	}
	if strings.HasSuffix(v, "h") {
		n := strings.TrimSuffix(v, "h")
		var x int
		if _, e := fmt.Sscanf(n, "%d", &x); e == nil && x > 0 {
			return time.Duration(x) * time.Hour, true
		}
	}
	return 0, false
}
