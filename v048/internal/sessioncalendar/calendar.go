// Package sessioncalendar provides an explicit, offline exchange-session
// calendar and candle-availability resolver. Calendar data must come from a
// trusted source before it is used for any real-market interpretation.
package sessioncalendar

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

var (
	ErrNoSession          = errors.New("no trading session for date")
	ErrCalendarCoverage   = errors.New("calendar does not cover the full candle period")
	ErrInvalidCandleStart = errors.New("candle timestamp does not align with a session boundary")
)

const dateLayout = "2006-01-02"

type Segment struct {
	Open                 time.Time `json:"open"`
	Close                time.Time `json:"close"`
	AllowPartialFinalBar bool      `json:"allow_partial_final_bar"`
}

type Session struct {
	Date     time.Time `json:"date"`
	Segments []Segment `json:"segments"`
}

func (s Session) FirstOpen() time.Time {
	if len(s.Segments) == 0 {
		return time.Time{}
	}
	return s.Segments[0].Open
}

func (s Session) LastClose() time.Time {
	if len(s.Segments) == 0 {
		return time.Time{}
	}
	return s.Segments[len(s.Segments)-1].Close
}

type Calendar struct {
	Exchange      string
	Timezone      string
	Location      *time.Location
	CoverageStart time.Time // inclusive date coverage
	CoverageEnd   time.Time // inclusive date coverage
	sessions      map[string]Session
	closures      map[string]string
	weekendDays   map[time.Weekday]bool
	dates         []time.Time
}

type CalendarConfig struct {
	Exchange      string              `json:"exchange"`
	Timezone      string              `json:"timezone"`
	CoverageStart string              `json:"coverage_start"`
	CoverageEnd   string              `json:"coverage_end"`
	Sessions      []SessionDefinition `json:"sessions"`
	WeekendDays   []string            `json:"weekend_days"`
	Closures      []ClosureDefinition `json:"closures"`
}

type SessionDefinition struct {
	Date     string              `json:"date"`
	Segments []SegmentDefinition `json:"segments"`
}

type ClosureDefinition struct {
	Date   string `json:"date"`
	Reason string `json:"reason"`
}

type SegmentDefinition struct {
	Open                 string `json:"open"`
	Close                string `json:"close"`
	AllowPartialFinalBar bool   `json:"allow_partial_final_bar"`
}

func LoadJSON(path string) (*Calendar, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read calendar: %w", err)
	}
	var raw CalendarConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode calendar JSON: %w", err)
	}
	return New(raw)
}

func New(config CalendarConfig) (*Calendar, error) {
	exchange := strings.ToUpper(strings.TrimSpace(config.Exchange))
	timezone := strings.TrimSpace(config.Timezone)
	coverageStart := config.CoverageStart
	coverageEnd := config.CoverageEnd
	rows := config.Sessions
	if exchange == "" {
		return nil, errors.New("exchange must not be empty")
	}
	if timezone == "" {
		return nil, errors.New("timezone must not be empty")
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("load timezone %q: %w", timezone, err)
	}
	start, err := time.ParseInLocation(dateLayout, coverageStart, loc)
	if err != nil {
		return nil, fmt.Errorf("parse coverage_start: %w", err)
	}
	end, err := time.ParseInLocation(dateLayout, coverageEnd, loc)
	if err != nil {
		return nil, fmt.Errorf("parse coverage_end: %w", err)
	}
	if end.Before(start) {
		return nil, errors.New("calendar coverage_end must not be before coverage_start")
	}

	c := &Calendar{Exchange: exchange, Timezone: timezone, Location: loc, CoverageStart: start, CoverageEnd: end,
		sessions: make(map[string]Session), closures: make(map[string]string), weekendDays: make(map[time.Weekday]bool)}
	for _, name := range config.WeekendDays {
		weekday, ok := parseWeekday(name)
		if !ok {
			return nil, fmt.Errorf("unknown weekend day %q", name)
		}
		c.weekendDays[weekday] = true
	}
	for i, closure := range config.Closures {
		date, parseErr := time.ParseInLocation(dateLayout, closure.Date, loc)
		if parseErr != nil {
			return nil, fmt.Errorf("closure row %d date: %w", i+1, parseErr)
		}
		y, m, d := date.Date()
		date = time.Date(y, m, d, 0, 0, 0, 0, loc)
		if date.Before(start) || date.After(end) {
			return nil, fmt.Errorf("closure %s is outside declared calendar coverage", closure.Date)
		}
		key := date.Format(dateLayout)
		if _, exists := c.closures[key]; exists {
			return nil, fmt.Errorf("duplicate closure date %s", key)
		}
		if strings.TrimSpace(closure.Reason) == "" {
			return nil, fmt.Errorf("closure %s must have a reason", key)
		}
		c.closures[key] = closure.Reason
	}
	for rowIndex, row := range rows {
		date, err := time.ParseInLocation(dateLayout, row.Date, loc)
		if err != nil {
			return nil, fmt.Errorf("session row %d date: %w", rowIndex+1, err)
		}
		y, m, d := date.In(loc).Date()
		date = time.Date(y, m, d, 0, 0, 0, 0, loc)
		if date.Before(start) || date.After(end) {
			return nil, fmt.Errorf("session %s is outside declared calendar coverage", row.Date)
		}
		key := date.Format(dateLayout)
		if _, exists := c.sessions[key]; exists {
			return nil, fmt.Errorf("duplicate session date %s", key)
		}
		if len(row.Segments) == 0 {
			return nil, fmt.Errorf("session %s must contain at least one segment", key)
		}
		session := Session{Date: date}
		for segmentIndex, rawSegment := range row.Segments {
			open, err := parseClock(date, rawSegment.Open, loc)
			if err != nil {
				return nil, fmt.Errorf("session %s segment %d open: %w", key, segmentIndex+1, err)
			}
			close, err := parseClock(date, rawSegment.Close, loc)
			if err != nil {
				return nil, fmt.Errorf("session %s segment %d close: %w", key, segmentIndex+1, err)
			}
			if !open.Before(close) {
				return nil, fmt.Errorf("session %s segment %d must open before close", key, segmentIndex+1)
			}
			if len(session.Segments) > 0 && open.Before(session.Segments[len(session.Segments)-1].Close) {
				return nil, fmt.Errorf("session %s segments overlap or are out of order", key)
			}
			session.Segments = append(session.Segments, Segment{Open: open, Close: close, AllowPartialFinalBar: rawSegment.AllowPartialFinalBar})
		}
		if _, isClosed := c.closures[key]; isClosed {
			return nil, fmt.Errorf("date %s cannot be both a session and a closure", key)
		}
		c.sessions[key] = session
		c.dates = append(c.dates, date)
	}
	if len(c.sessions) == 0 {
		return nil, errors.New("calendar must contain at least one trading session")
	}
	// Every date in declared coverage must be accounted for as a session,
	// configured weekend, or explicit closure. Otherwise the calendar itself
	// may be incomplete and weekly/monthly completion could be wrong.
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		key := day.Format(dateLayout)
		if _, ok := c.sessions[key]; ok {
			continue
		}
		if _, ok := c.closures[key]; ok {
			continue
		}
		if c.weekendDays[day.Weekday()] {
			continue
		}
		return nil, fmt.Errorf("calendar coverage is unclassified for %s; add a session, weekend rule, or explicit closure", key)
	}
	sort.Slice(c.dates, func(i, j int) bool { return c.dates[i].Before(c.dates[j]) })
	return c, nil
}

func parseWeekday(value string) (time.Weekday, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sunday":
		return time.Sunday, true
	case "monday":
		return time.Monday, true
	case "tuesday":
		return time.Tuesday, true
	case "wednesday":
		return time.Wednesday, true
	case "thursday":
		return time.Thursday, true
	case "friday":
		return time.Friday, true
	case "saturday":
		return time.Saturday, true
	default:
		return 0, false
	}
}

func parseClock(date time.Time, value string, loc *time.Location) (time.Time, error) {
	parsed, err := time.Parse("15:04", strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, err
	}
	y, m, d := date.In(loc).Date()
	return time.Date(y, m, d, parsed.Hour(), parsed.Minute(), 0, 0, loc), nil
}

func dateKey(t time.Time, loc *time.Location) string { return t.In(loc).Format(dateLayout) }

func (c *Calendar) IsCovered(date time.Time) bool {
	if c == nil || c.Location == nil {
		return false
	}
	local := date.In(c.Location)
	y, m, d := local.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, c.Location)
	return !day.Before(c.CoverageStart) && !day.After(c.CoverageEnd)
}

func (c *Calendar) IsClosed(date time.Time) (bool, string) {
	if c == nil || c.Location == nil {
		return false, ""
	}
	key := dateKey(date, c.Location)
	reason, ok := c.closures[key]
	return ok, reason
}

func (c *Calendar) SessionFor(date time.Time) (Session, bool) {
	if c == nil || c.Location == nil {
		return Session{}, false
	}
	s, ok := c.sessions[dateKey(date, c.Location)]
	return s, ok
}

func (c *Calendar) SessionsBetween(start, end time.Time) []Session {
	if c == nil {
		return nil
	}
	var result []Session
	startLocal := start.In(c.Location)
	sy, sm, sd := startLocal.Date()
	startDate := time.Date(sy, sm, sd, 0, 0, 0, 0, c.Location)
	endLocal := end.In(c.Location)
	ey, em, ed := endLocal.Date()
	endDate := time.Date(ey, em, ed, 0, 0, 0, 0, c.Location)
	for _, date := range c.dates {
		if date.Before(startDate) || date.After(endDate) {
			continue
		}
		if s, ok := c.sessions[dateKey(date, c.Location)]; ok {
			result = append(result, s)
		}
	}
	return result
}

func (c *Calendar) covers(start, end time.Time) bool {
	return c != nil && !start.In(c.Location).Before(c.CoverageStart) && !end.In(c.Location).After(c.CoverageEnd)
}

func (c *Calendar) firstAndLast(start, end time.Time) (Session, Session, error) {
	if !c.covers(start, end) {
		return Session{}, Session{}, fmt.Errorf("%w: need %s through %s", ErrCalendarCoverage, start.Format(dateLayout), end.Format(dateLayout))
	}
	sessions := c.SessionsBetween(start, end)
	if len(sessions) == 0 {
		return Session{}, Session{}, fmt.Errorf("%w within %s through %s", ErrNoSession, start.Format(dateLayout), end.Format(dateLayout))
	}
	return sessions[0], sessions[len(sessions)-1], nil
}

// SessionAwareAvailabilityResolver resolves intraday, daily, weekly and monthly
// candle availability using an explicit exchange calendar. Candle timestamps
// must use canonical candle-start semantics.
type SessionAwareAvailabilityResolver struct{ Calendar *Calendar }

func (r SessionAwareAvailabilityResolver) Resolve(candle marketdata.Candle, _ *time.Location) (time.Time, error) {
	if r.Calendar == nil || r.Calendar.Location == nil {
		return time.Time{}, errors.New("session calendar must not be nil")
	}
	if candle.Timestamp.IsZero() {
		return time.Time{}, errors.New("candle timestamp must not be zero")
	}
	// The calendar timezone is authoritative. Convert the timestamp instant
	// to that location rather than reinterpreting its wall-clock fields.
	loc := r.Calendar.Location
	start := candle.Timestamp.In(loc)
	interval := strings.ToLower(strings.TrimSpace(candle.Interval))
	if duration, ok := intradayDuration(interval); ok {
		return r.resolveIntraday(start, duration)
	}
	switch interval {
	case "1d", "1day", "daily", "day":
		return r.resolveDaily(start)
	case "1w", "1week", "weekly", "week":
		return r.resolveWeekly(start)
	case "1mo", "1month", "monthly", "month":
		return r.resolveMonthly(start)
	default:
		return time.Time{}, fmt.Errorf("unsupported session-aware interval %q", candle.Interval)
	}
}

func intradayDuration(interval string) (time.Duration, bool) {
	switch interval {
	case "1m", "1minute", "minute":
		return time.Minute, true
	case "3m", "3minute":
		return 3 * time.Minute, true
	case "5m", "5minute":
		return 5 * time.Minute, true
	case "15m", "15minute":
		return 15 * time.Minute, true
	case "30m", "30minute":
		return 30 * time.Minute, true
	case "1h", "60m", "60minute":
		return time.Hour, true
	default:
		return 0, false
	}
}

func (r SessionAwareAvailabilityResolver) resolveIntraday(start time.Time, duration time.Duration) (time.Time, error) {
	if !r.Calendar.IsCovered(start) {
		return time.Time{}, fmt.Errorf("%w: %s", ErrCalendarCoverage, dateKey(start, r.Calendar.Location))
	}
	session, ok := r.Calendar.SessionFor(start)
	if !ok {
		return time.Time{}, fmt.Errorf("%w: %s", ErrNoSession, dateKey(start, r.Calendar.Location))
	}
	for _, segment := range session.Segments {
		if start.Before(segment.Open) || !start.Before(segment.Close) {
			continue
		}
		elapsed := start.Sub(segment.Open)
		if elapsed%duration != 0 {
			return time.Time{}, fmt.Errorf("%w: %s is not aligned to %s bars from segment open", ErrInvalidCandleStart, start.Format(time.RFC3339), duration)
		}
		available := start.Add(duration)
		if available.After(segment.Close) {
			if !segment.AllowPartialFinalBar {
				return time.Time{}, fmt.Errorf("candle starting %s extends beyond session segment close %s", start.Format(time.RFC3339), segment.Close.Format(time.RFC3339))
			}
			available = segment.Close
		}
		return available, nil
	}
	return time.Time{}, fmt.Errorf("candle start %s is outside all trading-session segments", start.Format(time.RFC3339))
}

func (r SessionAwareAvailabilityResolver) resolveDaily(start time.Time) (time.Time, error) {
	if !r.Calendar.IsCovered(start) {
		return time.Time{}, fmt.Errorf("%w: %s", ErrCalendarCoverage, dateKey(start, r.Calendar.Location))
	}
	session, ok := r.Calendar.SessionFor(start)
	if !ok {
		return time.Time{}, fmt.Errorf("%w: %s", ErrNoSession, dateKey(start, r.Calendar.Location))
	}
	if !start.Equal(session.FirstOpen()) {
		return time.Time{}, fmt.Errorf("%w: daily candle must start at first session open %s", ErrInvalidCandleStart, session.FirstOpen().Format(time.RFC3339))
	}
	return session.LastClose(), nil
}

func weekBounds(date time.Time, loc *time.Location) (time.Time, time.Time) {
	local := date.In(loc)
	y, m, d := local.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, loc)
	weekday := int(midnight.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	monday := midnight.AddDate(0, 0, -(weekday - 1))
	return monday, monday.AddDate(0, 0, 6)
}

func monthBounds(date time.Time, loc *time.Location) (time.Time, time.Time) {
	local := date.In(loc)
	y, m, _ := local.Date()
	first := time.Date(y, m, 1, 0, 0, 0, 0, loc)
	return first, first.AddDate(0, 1, -1)
}

func (r SessionAwareAvailabilityResolver) resolveWeekly(start time.Time) (time.Time, error) {
	periodStart, periodEnd := weekBounds(start, r.Calendar.Location)
	first, last, err := r.Calendar.firstAndLast(periodStart, periodEnd)
	if err != nil {
		return time.Time{}, fmt.Errorf("weekly candle: %w", err)
	}
	if !start.Equal(first.FirstOpen()) {
		return time.Time{}, fmt.Errorf("%w: weekly candle must start at first session open %s", ErrInvalidCandleStart, first.FirstOpen().Format(time.RFC3339))
	}
	return last.LastClose(), nil
}

func (r SessionAwareAvailabilityResolver) resolveMonthly(start time.Time) (time.Time, error) {
	periodStart, periodEnd := monthBounds(start, r.Calendar.Location)
	first, last, err := r.Calendar.firstAndLast(periodStart, periodEnd)
	if err != nil {
		return time.Time{}, fmt.Errorf("monthly candle: %w", err)
	}
	if !start.Equal(first.FirstOpen()) {
		return time.Time{}, fmt.Errorf("%w: monthly candle must start at first session open %s", ErrInvalidCandleStart, first.FirstOpen().Format(time.RFC3339))
	}
	return last.LastClose(), nil
}
