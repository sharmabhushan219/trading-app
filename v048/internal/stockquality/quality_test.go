package stockquality

import (
	"testing"
	"time"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

func fixtureCandles() []marketdata.Candle {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	out := []marketdata.Candle{}
	for _, d := range []string{"2026-12-14", "2026-12-15", "2026-12-18"} {
		ts, _ := time.ParseInLocation("2006-01-02 15:00", d+" 15:00", loc)
		out = append(out, marketdata.Candle{Instrument: "abc", Interval: "1d", Timestamp: ts, Open: 10, High: 11, Low: 9, Close: 10, Volume: 100})
	}
	return out
}
func fixtureCalendar(t *testing.T) *sessioncalendar.Calendar {
	t.Helper()
	c, e := sessioncalendar.New(sessioncalendar.CalendarConfig{Exchange: "SYNTHETIC", Timezone: "Asia/Kolkata", CoverageStart: "2026-12-14", CoverageEnd: "2026-12-18", WeekendDays: []string{"Saturday", "Sunday"}, Sessions: []sessioncalendar.SessionDefinition{{Date: "2026-12-14", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "15:30"}}}, {Date: "2026-12-15", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "15:30"}}}, {Date: "2026-12-16", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "15:30"}}}, {Date: "2026-12-17", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "15:30"}}}, {Date: "2026-12-18", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "15:30"}}}}})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestAssessSeparatesDepthCalendarAndProvenance(t *testing.T) {
	r, e := Assess(fixtureCandles(), fixtureCalendar(t), nil, Config{MinimumDailyBars: 3})
	if e != nil {
		t.Fatal(e)
	}
	a := r.Assessments[0]
	if a.CalendarStatus != "INCOMPLETE" || len(a.MissingSessions) != 2 {
		t.Fatalf("calendar assessment: %+v", a)
	}
	if a.HistoricalDepthStatus != "SUFFICIENT_BY_CONFIGURED_BAR_COUNT" {
		t.Fatal(a.HistoricalDepthStatus)
	}
	if a.ProvenanceStatus != "UNVERIFIED" || a.LifetimeATHStatus != "UNVERIFIED" || a.StrategyEligibility != "INELIGIBLE" {
		t.Fatalf("unsafe promotion: %+v", a)
	}
}
func TestNoCalendarNeverClaimsEligibility(t *testing.T) {
	r, e := Assess(fixtureCandles(), nil, nil, Config{MinimumDailyBars: 2})
	if e != nil {
		t.Fatal(e)
	}
	a := r.Assessments[0]
	if a.CalendarStatus != "NOT_ASSESSED" || a.StrategyEligibility != "NOT_ASSESSED" {
		t.Fatalf("unexpected status: %+v", a)
	}
}
func TestShortHistoryIsIneligible(t *testing.T) {
	r, e := Assess(fixtureCandles(), nil, nil, Config{MinimumDailyBars: 10})
	if e != nil {
		t.Fatal(e)
	}
	if r.Assessments[0].StrategyEligibility != "INELIGIBLE" {
		t.Fatal(r.Assessments[0].StrategyEligibility)
	}
}
