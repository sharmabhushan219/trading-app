// Package stockquality assesses historical-data evidence independently from
// strategy signals. It is deliberately conservative: caller declarations are
// not treated as independently verified source provenance.
package stockquality

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

type Provenance struct {
	SourceName            string    `json:"source_name,omitempty"`
	SourceKind            string    `json:"source_kind,omitempty"`
	RetrievedAt           time.Time `json:"retrieved_at,omitempty"`
	EvidenceReference     string    `json:"evidence_reference,omitempty"`
	ListingDate           string    `json:"listing_date,omitempty"`
	ListingToDateComplete bool      `json:"listing_to_date_complete_declared"`
}
type Config struct{ MinimumDailyBars int }
type Assessment struct {
	Instrument            string     `json:"instrument"`
	HistoryStart          string     `json:"history_start,omitempty"`
	HistoryEnd            string     `json:"history_end,omitempty"`
	DailyBars             int        `json:"daily_bars"`
	MinimumDailyBars      int        `json:"minimum_daily_bars"`
	HistoricalDepthStatus string     `json:"historical_depth_status"`
	ProvenanceStatus      string     `json:"provenance_status"`
	Provenance            Provenance `json:"provenance"`
	CalendarStatus        string     `json:"calendar_status"`
	ExpectedSessions      int        `json:"expected_sessions"`
	ObservedSessions      int        `json:"observed_sessions"`
	MissingSessions       []string   `json:"missing_sessions"`
	UnexpectedDates       []string   `json:"unexpected_dates"`
	LifetimeATHStatus     string     `json:"lifetime_ath_status"`
	StrategyEligibility   string     `json:"strategy_eligibility"`
	EligibilityReasons    []string   `json:"eligibility_reasons"`
	Limitations           []string   `json:"limitations"`
}

type Report struct {
	SchemaVersion         int          `json:"schema_version"`
	InstrumentCount       int          `json:"instrument_count"`
	CalendarExchange      string       `json:"calendar_exchange,omitempty"`
	CalendarCoverageStart string       `json:"calendar_coverage_start,omitempty"`
	CalendarCoverageEnd   string       `json:"calendar_coverage_end,omitempty"`
	Assessments           []Assessment `json:"assessments"`
	Limitations           []string     `json:"limitations"`
}

func Assess(candles []marketdata.Candle, calendar *sessioncalendar.Calendar, provenance map[string]Provenance, cfg Config) (Report, error) {
	if len(candles) == 0 {
		return Report{}, fmt.Errorf("at least one daily candle is required")
	}
	if cfg.MinimumDailyBars <= 0 {
		cfg.MinimumDailyBars = 200
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return Report{}, fmt.Errorf("load exchange timezone: %w", err)
	}
	by := map[string][]marketdata.Candle{}
	seenDaily := map[string]bool{}
	for i, c := range candles {
		if !strings.EqualFold(c.Interval, "1d") && !strings.EqualFold(c.Interval, "day") {
			return Report{}, fmt.Errorf("row %d: expected daily candle, got %q", i+1, c.Interval)
		}
		if err := marketdata.ValidateCandle(c); err != nil {
			return Report{}, fmt.Errorf("row %d: %w", i+1, err)
		}
		name := strings.ToUpper(strings.TrimSpace(c.Instrument))
		if name == "" {
			return Report{}, fmt.Errorf("row %d: empty instrument", i+1)
		}
		c.Instrument = name
		dayKey := name + "|" + c.Timestamp.In(loc).Format("2006-01-02")
		if seenDaily[dayKey] {
			return Report{}, fmt.Errorf("duplicate daily session candle for %s", dayKey)
		}
		seenDaily[dayKey] = true
		by[name] = append(by[name], c)
	}
	names := make([]string, 0, len(by))
	for n := range by {
		names = append(names, n)
	}
	sort.Strings(names)
	out := Report{SchemaVersion: 1, InstrumentCount: len(names), Assessments: make([]Assessment, 0, len(names)), Limitations: []string{
		"source metadata is caller-declared and is not independently authenticated by this tool",
		"calendar completeness is assessed only within the calendar's declared coverage and authenticity is the data owner's responsibility",
		"lifetime ATH is never established by a short local sample or an unsigned provenance declaration",
		"this report assesses data quality only; it does not validate or recommend any trading decision",
		"offline historical research only; no broker connection, credentials, or orders",
	}}
	if calendar != nil {
		out.CalendarExchange = calendar.Exchange
		out.CalendarCoverageStart = calendar.CoverageStart.Format("2006-01-02")
		out.CalendarCoverageEnd = calendar.CoverageEnd.Format("2006-01-02")
	}
	for _, name := range names {
		rows := by[name]
		sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.Before(rows[j].Timestamp) })
		a := Assessment{Instrument: name, DailyBars: len(rows), MinimumDailyBars: cfg.MinimumDailyBars, ProvenanceStatus: "UNVERIFIED", Provenance: provenance[name], CalendarStatus: "NOT_ASSESSED", MissingSessions: []string{}, UnexpectedDates: []string{}, EligibilityReasons: []string{}, Limitations: []string{}}
		a.HistoryStart = rows[0].Timestamp.In(loc).Format("2006-01-02")
		a.HistoryEnd = rows[len(rows)-1].Timestamp.In(loc).Format("2006-01-02")
		if len(rows) >= cfg.MinimumDailyBars {
			a.HistoricalDepthStatus = "SUFFICIENT_BY_CONFIGURED_BAR_COUNT"
		} else {
			a.HistoricalDepthStatus = "INSUFFICIENT"
			a.EligibilityReasons = append(a.EligibilityReasons, fmt.Sprintf("daily history has %d bars; configured minimum is %d", len(rows), cfg.MinimumDailyBars))
		}
		observed := map[string]bool{}
		for _, r := range rows {
			observed[r.Timestamp.In(loc).Format("2006-01-02")] = true
		}
		if calendar != nil {
			start := rows[0].Timestamp
			end := rows[len(rows)-1].Timestamp
			if calendar.IsCovered(start) && calendar.IsCovered(end) {
				sessions := calendar.SessionsBetween(start, end)
				a.ExpectedSessions = len(sessions)
				for _, s := range sessions {
					key := s.Date.In(calendar.Location).Format("2006-01-02")
					if observed[key] {
						a.ObservedSessions++
					} else {
						a.MissingSessions = append(a.MissingSessions, key)
					}
				}
				for key := range observed {
					date, _ := time.ParseInLocation("2006-01-02", key, calendar.Location)
					if !calendar.IsCovered(date) {
						a.UnexpectedDates = append(a.UnexpectedDates, key)
					} else if _, ok := calendar.SessionFor(date); !ok {
						a.UnexpectedDates = append(a.UnexpectedDates, key)
					}
				}
				sort.Strings(a.UnexpectedDates)
				if len(a.MissingSessions) == 0 && len(a.UnexpectedDates) == 0 && a.ExpectedSessions == a.ObservedSessions {
					a.CalendarStatus = "COMPLETE_WITHIN_DECLARED_COVERAGE"
				} else {
					a.CalendarStatus = "INCOMPLETE"
					a.EligibilityReasons = append(a.EligibilityReasons, "one or more expected exchange sessions are missing or unexpected dates are present")
				}
			} else {
				a.CalendarStatus = "NOT_ASSESSED"
				a.Limitations = append(a.Limitations, "calendar does not cover the full observed history range")
			}
		} else {
			a.Limitations = append(a.Limitations, "no exchange calendar supplied")
		}
		a.LifetimeATHStatus = "UNVERIFIED"
		a.Limitations = append(a.Limitations, "listing-to-date history and lifetime high are not independently verified")
		if a.Provenance.SourceName == "" || a.Provenance.EvidenceReference == "" {
			a.EligibilityReasons = append(a.EligibilityReasons, "source provenance evidence is absent or incomplete")
		} else {
			a.EligibilityReasons = append(a.EligibilityReasons, "source provenance is declared but not independently authenticated")
		}
		if a.HistoricalDepthStatus == "INSUFFICIENT" || a.CalendarStatus == "INCOMPLETE" {
			a.StrategyEligibility = "INELIGIBLE"
		} else {
			a.StrategyEligibility = "NOT_ASSESSED"
		}
		if a.CalendarStatus == "NOT_ASSESSED" {
			a.EligibilityReasons = append(a.EligibilityReasons, "exchange-session completeness is not assessed")
		}
		out.Assessments = append(out.Assessments, a)
	}
	return out, nil
}
