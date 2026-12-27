package sessioncalendar

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func loadFixture(t *testing.T) (*Calendar, *time.Location) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	cal, err := LoadJSON(filepath.Join("..", "..", "testdata", "session_calendar_fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	return cal, loc
}

func candle(interval, timestamp string, loc *time.Location) marketdata.Candle {
	ts, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		panic(err)
	}
	return marketdata.Candle{Instrument: "NIFTY50", Interval: interval, Timestamp: ts.In(loc), Open: 100, High: 102, Low: 99, Close: 101, Volume: 10}
}

func TestIntradayAvailabilityUsesSessionOpenAndDuration(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	got, err := resolver.Resolve(candle("15m", "2026-12-18T09:15:00+05:30", loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 18, 9, 30, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestShortenedSpecialSessionAllowsConfiguredPartialFinalBar(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	got, err := resolver.Resolve(candle("30m", "2026-12-24T12:45:00+05:30", loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 24, 13, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestRejectsUnalignedIntradayCandle(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	_, err := resolver.Resolve(candle("15m", "2026-12-18T09:16:00+05:30", loc), loc)
	if !errors.Is(err, ErrInvalidCandleStart) {
		t.Fatalf("expected ErrInvalidCandleStart, got %v", err)
	}
}

func TestRejectsNonTradingDate(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	_, err := resolver.Resolve(candle("1m", "2026-12-25T09:15:00+05:30", loc), loc)
	if !errors.Is(err, ErrNoSession) {
		t.Fatalf("expected ErrNoSession, got %v", err)
	}
}

func TestDailyCandleAvailableAtSessionClose(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	got, err := resolver.Resolve(candle("1d", "2026-12-18T09:15:00+05:30", loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 18, 15, 30, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestWeeklyCandleAvailableAtLastSessionClose(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	got, err := resolver.Resolve(candle("1w", "2026-12-14T09:15:00+05:30", loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 18, 15, 30, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestMonthlyCandleAvailableAtLastSessionClose(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	got, err := resolver.Resolve(candle("1mo", "2026-12-01T09:15:00+05:30", loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 31, 15, 30, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestPeriodResolverRejectsInsufficientCalendarCoverage(t *testing.T) {
	cal, loc := loadFixture(t)
	cal.CoverageEnd = time.Date(2026, 12, 20, 0, 0, 0, 0, loc)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	_, err := resolver.Resolve(candle("1mo", "2026-12-01T09:15:00+05:30", loc), loc)
	if !errors.Is(err, ErrCalendarCoverage) {
		t.Fatalf("expected ErrCalendarCoverage, got %v", err)
	}
}

func TestSessionSegmentsMustNotOverlap(t *testing.T) {
	_, err := New(CalendarConfig{Exchange: "NSE", Timezone: "Asia/Kolkata", CoverageStart: "2026-12-18", CoverageEnd: "2026-12-18", Sessions: []SessionDefinition{{
		Date:     "2026-12-18",
		Segments: []SegmentDefinition{{Open: "09:15", Close: "12:00"}, {Open: "11:45", Close: "15:30"}},
	}}})
	if err == nil {
		t.Fatal("expected overlapping session segments to be rejected")
	}
}

func TestCalendarRequiresEveryCoveredDateToBeClassified(t *testing.T) {
	_, err := New(CalendarConfig{
		Exchange: "NSE", Timezone: "Asia/Kolkata",
		CoverageStart: "2026-12-18", CoverageEnd: "2026-12-21",
		WeekendDays: []string{"Saturday", "Sunday"},
		Sessions:    []SessionDefinition{{Date: "2026-12-18", Segments: []SegmentDefinition{{Open: "09:15", Close: "15:30"}}}},
	})
	if err == nil {
		t.Fatal("expected missing Monday classification to be rejected")
	}
}

func TestDailyCandleOutsideCalendarCoverageIsRejected(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	_, err := resolver.Resolve(candle("1d", "2027-01-04T09:15:00+05:30", loc), loc)
	if !errors.Is(err, ErrCalendarCoverage) {
		t.Fatalf("expected ErrCalendarCoverage, got %v", err)
	}
}

func TestWeeklyAvailabilityUsesLastSessionBeforeDeclaredClosure(t *testing.T) {
	cal, loc := loadFixture(t)
	resolver := SessionAwareAvailabilityResolver{Calendar: cal}
	got, err := resolver.Resolve(candle("1w", "2026-12-21T09:15:00+05:30", loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 24, 13, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
}
