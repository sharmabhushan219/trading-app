package coverageaudit

import (
	"testing"
	"time"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

func testCal(t *testing.T) *sessioncalendar.Calendar {
	t.Helper()
	c, e := sessioncalendar.New(sessioncalendar.CalendarConfig{Exchange: "SYNTHETIC", Timezone: "Asia/Kolkata", CoverageStart: "2026-12-14", CoverageEnd: "2026-12-15", WeekendDays: []string{"Saturday", "Sunday"}, Sessions: []sessioncalendar.SessionDefinition{{Date: "2026-12-14", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "09:45"}}}, {Date: "2026-12-15", Segments: []sessioncalendar.SegmentDefinition{{Open: "09:15", Close: "09:45"}}}}})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestAuditFindsMissingDailySessionAndIntradayBars(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	mk := func(d, clock, iv string) marketdata.Candle {
		ts, e := time.ParseInLocation("2006-01-02 15:04", d+" "+clock, loc)
		if e != nil {
			t.Fatal(e)
		}
		return marketdata.Candle{Instrument: "abc", Interval: iv, Timestamp: ts, Open: 10, High: 11, Low: 9, Close: 10, Volume: 1}
	}
	rows := []marketdata.Candle{mk("2026-12-14", "09:15", "1d"), mk("2026-12-14", "09:15", "15m"), mk("2026-12-14", "09:30", "15m"), mk("2026-12-15", "09:15", "15m")}
	r, e := Audit(rows, Config{Calendar: testCal(t)})
	if e != nil {
		t.Fatal(e)
	}
	foundDaily, foundIntraday := false, false
	for _, s := range r.Series {
		if s.Interval == "1d" {
			foundDaily = true
			if s.Missing != 1 || s.Expected != 2 {
				t.Fatalf("daily coverage: %+v", s)
			}
		}
		if s.Interval == "15m" {
			foundIntraday = true
			if s.Expected != 4 || s.Missing != 1 {
				t.Fatalf("intraday coverage: %+v", s)
			}
		}
	}
	if !foundDaily || !foundIntraday {
		t.Fatalf("missing series: %+v", r.Series)
	}
}
func TestAuditRejectsMissingCalendar(t *testing.T) {
	_, e := Audit([]marketdata.Candle{{Instrument: "A", Interval: "1d", Timestamp: time.Now(), Open: 1, High: 2, Low: 1, Close: 2, Volume: 1}}, Config{})
	if e == nil {
		t.Fatal("expected explicit calendar requirement")
	}
}
func TestAuditReportsDuplicateAndInvalidOHLCV(t *testing.T) {
	cal := testCal(t)
	loc := cal.Location
	ts, _ := time.ParseInLocation("2006-01-02 15:04", "2026-12-14 09:15", loc)
	c := marketdata.Candle{Instrument: "A", Interval: "1d", Timestamp: ts, Open: 10, High: 9, Low: 8, Close: 9, Volume: 1}
	r, e := Audit([]marketdata.Candle{c, c}, Config{Calendar: cal})
	if e != nil {
		t.Fatal(e)
	}
	if r.IssueCount != 2 {
		t.Fatalf("issues=%d %+v", r.IssueCount, r.Issues)
	}
}
