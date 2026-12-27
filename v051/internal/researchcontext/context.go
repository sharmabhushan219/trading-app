// Package researchcontext builds completed daily, weekly, and monthly context
// from verified daily cash-equity candles. It deliberately excludes the
// currently forming day/week/month to prevent higher-timeframe look-ahead.
package researchcontext

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

var ErrInvalidInput = errors.New("invalid research-context input")

type Bar struct {
	Instrument  string    `json:"instrument"`
	Interval    string    `json:"interval"`
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end_exclusive"`
	Open        float64   `json:"open"`
	High        float64   `json:"high"`
	Low         float64   `json:"low"`
	Close       float64   `json:"close"`
	Volume      float64   `json:"volume"`
	SourceDays  int       `json:"source_days"`
}

type InstrumentContext struct {
	Instrument    string           `json:"instrument"`
	Daily         []Bar            `json:"completed_daily"`
	Weekly        []Bar            `json:"completed_weekly"`
	Monthly       []Bar            `json:"completed_monthly"`
	LatestDaily   *Bar             `json:"latest_completed_daily,omitempty"`
	LatestWeekly  *Bar             `json:"latest_completed_weekly,omitempty"`
	LatestMonthly *Bar             `json:"latest_completed_monthly,omitempty"`
	Readiness     HistoryReadiness `json:"history_readiness"`
}

// HistoryReadiness separates exploratory calculations over supplied history
// from strict strategy eligibility. A short sample can be inspected, but it
// cannot establish lifetime ATH or pass the strict calendar gate.
type HistoryReadiness struct {
	HistoryStart           string   `json:"history_start,omitempty"`
	HistoryEnd             string   `json:"history_end,omitempty"`
	DailyBars              int      `json:"daily_bars"`
	WeeklyBars             int      `json:"weekly_bars"`
	MonthlyBars            int      `json:"monthly_bars"`
	CalendarStatus         string   `json:"calendar_status"`
	ResearchStatus         string   `json:"research_status"`
	ATHScope               string   `json:"ath_scope"`
	LifetimeATHEstablished bool     `json:"lifetime_ath_established"`
	StrictStrategyEligible bool     `json:"strict_strategy_eligible"`
	Limitations            []string `json:"limitations"`
}

type CalendarCoverage struct {
	Status        string               `json:"status"`
	Exchange      string               `json:"exchange,omitempty"`
	CoverageStart string               `json:"coverage_start,omitempty"`
	CoverageEnd   string               `json:"coverage_end,omitempty"`
	Instruments   []InstrumentCoverage `json:"instruments,omitempty"`
	Note          string               `json:"note,omitempty"`
}

type InstrumentCoverage struct {
	Instrument       string   `json:"instrument"`
	ExpectedSessions int      `json:"expected_sessions"`
	ObservedSessions int      `json:"observed_sessions"`
	MissingSessions  []string `json:"missing_sessions"`
	UnexpectedDates  []string `json:"unexpected_dates"`
	Complete         bool     `json:"complete"`
}

type Report struct {
	AsOf                   time.Time           `json:"as_of"`
	Timezone               string              `json:"timezone"`
	Instruments            []InstrumentContext `json:"instruments"`
	ExcludedCurrentPeriods bool                `json:"excluded_current_periods"`
	CalendarCoverage       *CalendarCoverage   `json:"calendar_coverage,omitempty"`
}

// Build derives completed higher-timeframe bars from canonical 1d candles.
// A period is considered complete only once its next calendar boundary has
// been reached in the exchange timezone. Exchange holidays are not inferred;
// SourceDays records observed daily candles in each aggregate.
func Build(candles []marketdata.Candle, asOf time.Time, location *time.Location) (Report, error) {
	if asOf.IsZero() || location == nil || len(candles) == 0 {
		return Report{}, fmt.Errorf("%w: candles, as-of timestamp, and exchange timezone are required", ErrInvalidInput)
	}
	asOf = asOf.In(location)
	cutoffY, cutoffM, cutoffD := asOf.Date()
	cutoff := time.Date(cutoffY, cutoffM, cutoffD, 0, 0, 0, 0, location)
	byInstrument := make(map[string][]marketdata.Candle)
	seen := make(map[string]struct{})
	for i, c := range candles {
		if !strings.EqualFold(strings.TrimSpace(c.Interval), "1d") && !strings.EqualFold(strings.TrimSpace(c.Interval), "day") {
			return Report{}, fmt.Errorf("%w: candle %d has interval %q; only 1d source candles are accepted", ErrInvalidInput, i, c.Interval)
		}
		if err := marketdata.ValidateCandle(c); err != nil {
			return Report{}, fmt.Errorf("%w: candle %d: %v", ErrInvalidInput, i, err)
		}
		name := strings.ToUpper(strings.TrimSpace(c.Instrument))
		if name == "" {
			return Report{}, fmt.Errorf("%w: candle %d has empty instrument", ErrInvalidInput, i)
		}
		local := c.Timestamp.In(location)
		y, m, d := local.Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, location)
		if !day.Before(cutoff) {
			continue
		} // today's candle is not yet known complete
		key := fmt.Sprintf("%s|%s", name, day.Format("2006-01-02"))
		if _, ok := seen[key]; ok {
			return Report{}, fmt.Errorf("%w: duplicate daily candle %s", ErrInvalidInput, key)
		}
		seen[key] = struct{}{}
		c.Instrument, c.Interval, c.Timestamp = name, "1d", day
		byInstrument[name] = append(byInstrument[name], c)
	}
	if len(byInstrument) == 0 {
		return Report{}, fmt.Errorf("%w: no completed daily candles before %s", ErrInvalidInput, cutoff.Format("2006-01-02"))
	}

	names := make([]string, 0, len(byInstrument))
	for name := range byInstrument {
		names = append(names, name)
	}
	sort.Strings(names)
	report := Report{AsOf: asOf, Timezone: location.String(), ExcludedCurrentPeriods: true}
	for _, name := range names {
		rows := byInstrument[name]
		sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.Before(rows[j].Timestamp) })
		ctx := InstrumentContext{Instrument: name, Daily: make([]Bar, 0, len(rows))}
		for _, c := range rows {
			ctx.Daily = append(ctx.Daily, Bar{Instrument: name, Interval: "1d", PeriodStart: c.Timestamp, PeriodEnd: c.Timestamp.AddDate(0, 0, 1), Open: c.Open, High: c.High, Low: c.Low, Close: c.Close, Volume: c.Volume, SourceDays: 1})
		}
		ctx.Weekly = aggregate(rows, location, cutoff, "1w")
		ctx.Monthly = aggregate(rows, location, cutoff, "1mo")
		if n := len(ctx.Daily); n > 0 {
			v := ctx.Daily[n-1]
			ctx.LatestDaily = &v
		}
		if n := len(ctx.Weekly); n > 0 {
			v := ctx.Weekly[n-1]
			ctx.LatestWeekly = &v
		}
		if n := len(ctx.Monthly); n > 0 {
			v := ctx.Monthly[n-1]
			ctx.LatestMonthly = &v
		}
		ctx.Readiness = HistoryReadiness{
			HistoryStart: rows[0].Timestamp.Format("2006-01-02"),
			HistoryEnd:   rows[len(rows)-1].Timestamp.Format("2006-01-02"),
			DailyBars:    len(ctx.Daily), WeeklyBars: len(ctx.Weekly), MonthlyBars: len(ctx.Monthly),
			CalendarStatus: "NOT_ASSESSED", ResearchStatus: "LIMITED_HISTORY",
			ATHScope: "AVAILABLE_HISTORY_ONLY", LifetimeATHEstablished: false,
			StrictStrategyEligible: false, Limitations: []string{},
		}
		if len(ctx.Daily) == 0 || len(ctx.Weekly) == 0 || len(ctx.Monthly) == 0 {
			ctx.Readiness.Limitations = append(ctx.Readiness.Limitations, "one or more required timeframes have no completed bars")
		}
		ctx.Readiness.Limitations = append(ctx.Readiness.Limitations, "available candles do not establish complete listing-to-date history or lifetime ATH")
		report.Instruments = append(report.Instruments, ctx)
	}
	return report, nil
}

func aggregate(rows []marketdata.Candle, loc *time.Location, cutoff time.Time, interval string) []Bar {
	groups := make(map[time.Time][]marketdata.Candle)
	for _, c := range rows {
		start := periodStart(c.Timestamp.In(loc), interval, loc)
		end := nextPeriod(start, interval)
		if end.After(cutoff) {
			continue
		} // forming week/month is excluded
		groups[start] = append(groups[start], c)
	}
	starts := make([]time.Time, 0, len(groups))
	for start := range groups {
		starts = append(starts, start)
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })
	out := make([]Bar, 0, len(starts))
	for _, start := range starts {
		items := groups[start]
		sort.Slice(items, func(i, j int) bool { return items[i].Timestamp.Before(items[j].Timestamp) })
		first := items[0]
		b := Bar{Instrument: first.Instrument, Interval: interval, PeriodStart: start, PeriodEnd: nextPeriod(start, interval), Open: first.Open, High: first.High, Low: first.Low, Close: items[len(items)-1].Close, SourceDays: len(items)}
		for _, c := range items {
			if c.High > b.High {
				b.High = c.High
			}
			if c.Low < b.Low {
				b.Low = c.Low
			}
			b.Volume += c.Volume
		}
		out = append(out, b)
	}
	return out
}

func periodStart(t time.Time, interval string, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	if interval == "1mo" {
		return time.Date(y, m, 1, 0, 0, 0, 0, loc)
	}
	day := time.Date(y, m, d, 0, 0, 0, 0, loc)
	weekday := (int(day.Weekday()) + 6) % 7 // Monday = 0
	return day.AddDate(0, 0, -weekday)
}
func nextPeriod(start time.Time, interval string) time.Time {
	if interval == "1mo" {
		return start.AddDate(0, 1, 0)
	}
	return start.AddDate(0, 0, 7)
}

// AuditCalendar compares each instrument's completed daily observations with
// the explicitly supplied exchange calendar. It never guesses holidays or
// treats weekdays as trading sessions. The audit range begins at each symbol's
// first supplied candle and ends on the last calendar date before asOf.
func AuditCalendar(candles []marketdata.Candle, asOf time.Time, calendar *sessioncalendar.Calendar) (CalendarCoverage, error) {
	if calendar == nil || calendar.Location == nil || asOf.IsZero() {
		return CalendarCoverage{}, fmt.Errorf("calendar and as-of timestamp are required")
	}
	loc := calendar.Location
	asOfLocal := asOf.In(loc)
	cutoff := time.Date(asOfLocal.Year(), asOfLocal.Month(), asOfLocal.Day(), 0, 0, 0, 0, loc)
	bySymbol := make(map[string]map[string]struct{})
	firstBySymbol := make(map[string]time.Time)
	unexpected := make(map[string][]string)
	for i, candle := range candles {
		if !strings.EqualFold(strings.TrimSpace(candle.Interval), "1d") && !strings.EqualFold(strings.TrimSpace(candle.Interval), "day") {
			continue
		}
		symbol := strings.ToUpper(strings.TrimSpace(candle.Instrument))
		if symbol == "" {
			return CalendarCoverage{}, fmt.Errorf("candle %d has empty instrument", i)
		}
		day := candle.Timestamp.In(loc)
		y, m, d := day.Date()
		day = time.Date(y, m, d, 0, 0, 0, 0, loc)
		if !day.Before(cutoff) {
			continue
		}
		if !calendar.IsCovered(day) {
			return CalendarCoverage{}, fmt.Errorf("calendar does not cover observed candle date %s for %s", day.Format("2006-01-02"), symbol)
		}
		if bySymbol[symbol] == nil {
			bySymbol[symbol] = make(map[string]struct{})
		}
		key := day.Format("2006-01-02")
		bySymbol[symbol][key] = struct{}{}
		if firstBySymbol[symbol].IsZero() || day.Before(firstBySymbol[symbol]) {
			firstBySymbol[symbol] = day
		}
		if _, ok := calendar.SessionFor(day); !ok {
			unexpected[symbol] = append(unexpected[symbol], key)
		}
	}
	if len(bySymbol) == 0 {
		return CalendarCoverage{}, fmt.Errorf("no completed daily candles available for calendar audit")
	}
	report := CalendarCoverage{Status: "PASS", Exchange: calendar.Exchange, CoverageStart: calendar.CoverageStart.Format("2006-01-02"), CoverageEnd: calendar.CoverageEnd.Format("2006-01-02"), Instruments: make([]InstrumentCoverage, 0, len(bySymbol)), Note: "Calendar completeness is assessed only within the supplied calendar's declared coverage; calendar authenticity is the dataset owner's responsibility."}
	names := make([]string, 0, len(bySymbol))
	for name := range bySymbol {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		start := firstBySymbol[name]
		end := cutoff.AddDate(0, 0, -1)
		if !calendar.IsCovered(start) || !calendar.IsCovered(end) {
			return CalendarCoverage{}, fmt.Errorf("calendar coverage for %s does not span %s through %s", name, start.Format("2006-01-02"), end.Format("2006-01-02"))
		}
		coverage := InstrumentCoverage{Instrument: name, MissingSessions: []string{}, UnexpectedDates: append([]string{}, unexpected[name]...)}
		for _, session := range calendar.SessionsBetween(start, end) {
			key := session.Date.In(loc).Format("2006-01-02")
			coverage.ExpectedSessions++
			if _, ok := bySymbol[name][key]; ok {
				coverage.ObservedSessions++
			} else {
				coverage.MissingSessions = append(coverage.MissingSessions, key)
			}
		}
		coverage.Complete = len(coverage.MissingSessions) == 0 && len(coverage.UnexpectedDates) == 0 && coverage.ExpectedSessions > 0
		if !coverage.Complete {
			report.Status = "INCOMPLETE"
		}
		report.Instruments = append(report.Instruments, coverage)
	}
	return report, nil
}

// ApplyReadiness applies the calendar audit to each instrument. Exploratory
// context remains available even when strict strategy eligibility is denied.
func ApplyReadiness(report *Report) {
	if report == nil {
		return
	}
	coverageBySymbol := make(map[string]InstrumentCoverage)
	calendarStatus := "NOT_ASSESSED"
	if report.CalendarCoverage != nil {
		calendarStatus = report.CalendarCoverage.Status
		for _, item := range report.CalendarCoverage.Instruments {
			coverageBySymbol[item.Instrument] = item
		}
	}
	for i := range report.Instruments {
		item := &report.Instruments[i]
		item.Readiness.CalendarStatus = calendarStatus
		item.Readiness.ATHScope = "AVAILABLE_HISTORY_ONLY"
		item.Readiness.LifetimeATHEstablished = false
		complete := false
		if coverage, ok := coverageBySymbol[item.Instrument]; ok {
			complete = coverage.Complete
		}
		allFrames := item.Readiness.DailyBars > 0 && item.Readiness.WeeklyBars > 0 && item.Readiness.MonthlyBars > 0
		item.Readiness.StrictStrategyEligible = allFrames && complete
		item.Readiness.ResearchStatus = "LIMITED_HISTORY"
		if allFrames && complete {
			item.Readiness.ResearchStatus = "COMPLETE_WITHIN_DECLARED_CALENDAR"
		}
		if !allFrames {
			item.Readiness.Limitations = append(item.Readiness.Limitations, "daily, weekly, and monthly history are not all available")
		}
		if calendarStatus != "PASS" || !complete {
			item.Readiness.Limitations = append(item.Readiness.Limitations, "calendar completeness is not confirmed for the observed history range")
		}
	}
}
