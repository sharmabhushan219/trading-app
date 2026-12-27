package researchcontext

import (
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

func daily(t *testing.T, loc *time.Location, date string, open, high, low, close, volume float64) marketdata.Candle {
	t.Helper()
	stamp, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		t.Fatal(err)
	}
	return marketdata.Candle{Instrument: "RELIANCE", Interval: "1d", Timestamp: stamp, Open: open, High: high, Low: low, Close: close, Volume: volume}
}

func TestBuildExcludesCurrentDayWeekAndMonth(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	rows := []marketdata.Candle{
		daily(t, loc, "2026-01-26", 100, 105, 99, 104, 10),
		daily(t, loc, "2026-01-27", 104, 108, 103, 107, 20),
		daily(t, loc, "2026-01-28", 107, 109, 105, 106, 30),
		daily(t, loc, "2026-02-02", 106, 112, 105, 111, 40),
		daily(t, loc, "2026-02-03", 111, 114, 110, 113, 50),
		daily(t, loc, "2026-02-04", 113, 120, 112, 119, 60),
		daily(t, loc, "2026-02-05", 119, 125, 118, 124, 70), // as-of day: excluded
	}
	asOf := time.Date(2026, 2, 5, 9, 15, 0, 0, loc)
	report, err := Build(rows, asOf, loc)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Instruments) != 1 {
		t.Fatalf("instruments=%d", len(report.Instruments))
	}
	got := report.Instruments[0]
	if len(got.Daily) != 6 {
		t.Fatalf("daily bars=%d, want 6", len(got.Daily))
	}
	if got.LatestDaily == nil || got.LatestDaily.Close != 119 {
		t.Fatalf("latest daily=%+v", got.LatestDaily)
	}
	if len(got.Monthly) != 1 {
		t.Fatalf("monthly bars=%d, want completed January only", len(got.Monthly))
	}
	jan := got.Monthly[0]
	if jan.PeriodStart.Format("2006-01-02") != "2026-01-01" || jan.Open != 100 || jan.High != 109 || jan.Low != 99 || jan.Close != 106 || jan.Volume != 60 || jan.SourceDays != 3 {
		t.Fatalf("unexpected January aggregate: %+v", jan)
	}
	if got.LatestWeekly == nil || got.LatestWeekly.PeriodStart.Format("2006-01-02") != "2026-01-26" {
		t.Fatalf("latest completed weekly=%+v", got.LatestWeekly)
	}
	if !report.ExcludedCurrentPeriods {
		t.Fatal("current periods should be explicitly excluded")
	}
}

func TestBuildRejectsIntradayAndDuplicateDailyCandles(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	base := daily(t, loc, "2026-01-01", 100, 101, 99, 100, 1)
	intraday := base
	intraday.Interval = "1m"
	if _, err := Build([]marketdata.Candle{intraday}, time.Date(2026, 1, 3, 0, 0, 0, 0, loc), loc); err == nil {
		t.Fatal("expected intraday rejection")
	}
	if _, err := Build([]marketdata.Candle{base, base}, time.Date(2026, 1, 3, 0, 0, 0, 0, loc), loc); err == nil {
		t.Fatal("expected duplicate rejection")
	}
}

func TestBuildDoesNotUseFutureOrCurrentCandles(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	rows := []marketdata.Candle{daily(t, loc, "2026-01-01", 100, 101, 99, 100, 1), daily(t, loc, "2026-01-03", 200, 201, 199, 200, 1)}
	report, err := Build(rows, time.Date(2026, 1, 3, 12, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(report.Instruments[0].Daily); got != 1 {
		t.Fatalf("daily bars=%d, want only prior completed day", got)
	}
}

func TestAuditCalendarReportsMissingExchangeSessions(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	calendar, err := sessioncalendar.LoadJSON("../../testdata/session_calendar_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	rows := []marketdata.Candle{
		daily(t, loc, "2026-12-14", 100, 101, 99, 100, 1),
		daily(t, loc, "2026-12-15", 100, 102, 99, 101, 1),
		daily(t, loc, "2026-12-18", 101, 103, 100, 102, 1),
	}
	report, err := AuditCalendar(rows, time.Date(2026, 12, 25, 0, 0, 0, 0, loc), calendar)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "INCOMPLETE" {
		t.Fatalf("status=%s, want INCOMPLETE", report.Status)
	}
	coverage := report.Instruments[0]
	if coverage.ExpectedSessions != 9 || coverage.ObservedSessions != 3 {
		t.Fatalf("unexpected coverage: %+v", coverage)
	}
	if len(coverage.MissingSessions) != 6 {
		t.Fatalf("missing=%v, want 6 sessions", coverage.MissingSessions)
	}
}

func TestAuditCalendarPassesCompleteDeclaredRange(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	calendar, err := sessioncalendar.New(sessioncalendar.CalendarConfig{
		Exchange: "TEST", Timezone: "Asia/Kolkata", CoverageStart: "2026-01-05", CoverageEnd: "2026-01-06",
		WeekendDays: []string{"saturday", "sunday"},
		Sessions: []sessioncalendar.SessionDefinition{
			{Date: "2026-01-05", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "15:30"}}},
			{Date: "2026-01-06", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "15:30"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := []marketdata.Candle{
		daily(t, loc, "2026-01-05", 100, 101, 99, 100, 1),
	}
	report, err := AuditCalendar(rows, time.Date(2026, 1, 6, 0, 0, 0, 0, loc), calendar)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "PASS" || !report.Instruments[0].Complete {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestApplyReadinessNeverClaimsLifetimeATHFromShortHistory(t *testing.T) {
	report := Report{CalendarCoverage: &CalendarCoverage{Status: "INCOMPLETE"}, Instruments: []InstrumentContext{{
		Instrument: "RELIANCE",
		Readiness:  HistoryReadiness{DailyBars: 3, WeeklyBars: 1, MonthlyBars: 0, Limitations: []string{}},
	}}}
	ApplyReadiness(&report)
	got := report.Instruments[0].Readiness
	if got.LifetimeATHEstablished {
		t.Fatal("short history must not establish lifetime ATH")
	}
	if got.StrictStrategyEligible {
		t.Fatal("incomplete calendar and missing monthly bars must not pass strict eligibility")
	}
	if got.ResearchStatus != "LIMITED_HISTORY" {
		t.Fatalf("status=%q", got.ResearchStatus)
	}
	if got.CalendarStatus != "INCOMPLETE" {
		t.Fatalf("calendar status=%q", got.CalendarStatus)
	}
}

func TestApplyReadinessAllowsStrictStatusOnlyWithinCompleteDeclaredCalendar(t *testing.T) {
	report := Report{CalendarCoverage: &CalendarCoverage{Status: "PASS", Instruments: []InstrumentCoverage{{Instrument: "RELIANCE", Complete: true}}}, Instruments: []InstrumentContext{{
		Instrument: "RELIANCE",
		Readiness:  HistoryReadiness{DailyBars: 20, WeeklyBars: 4, MonthlyBars: 2, Limitations: []string{}},
	}}}
	ApplyReadiness(&report)
	got := report.Instruments[0].Readiness
	if !got.StrictStrategyEligible {
		t.Fatal("expected complete declared-range readiness")
	}
	if got.LifetimeATHEstablished {
		t.Fatal("calendar pass must not imply listing-to-date history")
	}
	if got.ATHScope != "AVAILABLE_HISTORY_ONLY" {
		t.Fatalf("ATH scope=%q", got.ATHScope)
	}
}
