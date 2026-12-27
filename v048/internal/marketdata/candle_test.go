package marketdata

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadSampleCSV(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "sample_candles.csv")
	rows, report, err := ReadCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 8 {
		t.Fatalf("expected 8 candles, got %d", len(rows))
	}
	if report.ValidRows != 8 {
		t.Fatalf("expected 8 valid rows, got %d", report.ValidRows)
	}
	if len(report.Issues) != 0 {
		t.Fatalf("expected no issues, got %+v", report.Issues)
	}
}

func TestFindGapsOnlyWithinSameDate(t *testing.T) {
	base := time.Date(2026, 12, 17, 9, 15, 0, 0, time.FixedZone("IST", 19800))
	rows := []Candle{
		{Instrument: "X", Interval: "1m", Timestamp: base},
		{Instrument: "X", Interval: "1m", Timestamp: base.Add(2 * time.Minute)},
		{Instrument: "X", Interval: "1m", Timestamp: base.AddDate(0, 0, 1)},
	}
	gaps := FindGaps(rows)
	if len(gaps) != 1 || gaps[0].Missing != 1 {
		t.Fatalf("expected one missing interval, got %+v", gaps)
	}
}

func TestRejectsInvalidOHLC(t *testing.T) {
	c := Candle{Instrument: "X", Interval: "1m", Timestamp: time.Now(), Open: 100, High: 99, Low: 95, Close: 98, Volume: 1}
	if validateCandle(c) == "" {
		t.Fatal("expected invalid high to be rejected")
	}
}

func TestMissingColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte("instrument,interval,timestamp,open,high,low,close\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadCSV(path); err == nil {
		t.Fatal("expected missing volume column error")
	}
}

func TestOptionalBidAskColumnsCanBeAbsent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "without_optional_quotes.csv")
	content := "instrument,interval,timestamp,open,high,low,close,volume\n" +
		"SAMPLE,1m,2026-12-17T09:15:00+05:30,100,102,99,101,10\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	rows, _, err := ReadCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one candle, got %d", len(rows))
	}
	if rows[0].Bid != nil || rows[0].Ask != nil {
		t.Fatalf("expected absent bid/ask values to remain nil, got bid=%v ask=%v", rows[0].Bid, rows[0].Ask)
	}
}

func TestNaiveTimestampIsInterpretedInAsiaKolkata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "naive_timestamp.csv")
	content := "instrument,interval,timestamp,open,high,low,close,volume\n" +
		"NIFTY50,15m,2026-12-18 09:15:00,100,102,99,101,10\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	rows, report, err := ReadCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one candle, got %d", len(rows))
	}
	got := rows[0].Timestamp
	if got.Location().String() != "Asia/Kolkata" {
		t.Fatalf("location = %q, want Asia/Kolkata", got.Location())
	}
	if got.Hour() != 9 || got.Minute() != 15 {
		t.Fatalf("local timestamp = %s, want 09:15 Asia/Kolkata", got.Format(time.RFC3339))
	}
	_, offset := got.Zone()
	if offset != 5*60*60+30*60 {
		t.Fatalf("UTC offset = %d, want +05:30", offset)
	}
	if report.SourceTimestampConvention != TimestampAtStart || report.CanonicalTimestampConvention != TimestampAtStart {
		t.Fatalf("unexpected timestamp conventions: %+v", report)
	}
}

func TestExplicitTimezoneTimestampIsConvertedToExchangeLocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zoned_timestamp.csv")
	content := "instrument,interval,timestamp,open,high,low,close,volume\n" +
		"NIFTY50,15m,2026-12-18T03:45:00Z,100,102,99,101,10\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	rows, _, err := ReadCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 18, 9, 15, 0, 0, mustLoadLocation(t, "Asia/Kolkata"))
	if !rows[0].Timestamp.Equal(want) {
		t.Fatalf("timestamp = %s, want same instant as %s", rows[0].Timestamp.Format(time.RFC3339), want.Format(time.RFC3339))
	}
	if rows[0].Timestamp.Location().String() != "Asia/Kolkata" {
		t.Fatalf("timestamp location = %q, want Asia/Kolkata", rows[0].Timestamp.Location())
	}
}

func TestReadCSVWithEndTimestampNormalizesToCandleStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "end_timestamp.csv")
	content := "instrument,interval,timestamp,open,high,low,close,volume\n" +
		"NIFTY50,1m,2026-12-18 09:16:00,100,102,99,101,10\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	rows, report, err := ReadCSVWithOptions(path, CSVReadOptions{TimestampConvention: TimestampAtEnd})
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 18, 9, 15, 0, 0, mustLoadLocation(t, "Asia/Kolkata"))
	if !rows[0].Timestamp.Equal(want) {
		t.Fatalf("normalized timestamp = %s, want %s", rows[0].Timestamp.Format(time.RFC3339), want.Format(time.RFC3339))
	}
	if report.SourceTimestampConvention != TimestampAtEnd || report.CanonicalTimestampConvention != TimestampAtStart {
		t.Fatalf("unexpected timestamp provenance: %+v", report)
	}
}

func TestValidateRejectsNonFiniteNumericFields(t *testing.T) {
	valid := Candle{Instrument: "X", Interval: "1m", Timestamp: time.Date(2026, 12, 18, 9, 15, 0, 0, time.FixedZone("IST", 19800)), Open: 100, High: 102, Low: 99, Close: 101, Volume: 10}
	tests := []struct {
		name string
		edit func(*Candle)
	}{
		{name: "open_nan", edit: func(c *Candle) { c.Open = math.NaN() }},
		{name: "high_positive_infinity", edit: func(c *Candle) { c.High = math.Inf(1) }},
		{name: "low_negative_infinity", edit: func(c *Candle) { c.Low = math.Inf(-1) }},
		{name: "close_nan", edit: func(c *Candle) { c.Close = math.NaN() }},
		{name: "volume_infinity", edit: func(c *Candle) { c.Volume = math.Inf(1) }},
		{name: "bid_nan", edit: func(c *Candle) { v := math.NaN(); c.Bid = &v }},
		{name: "ask_infinity", edit: func(c *Candle) { v := math.Inf(1); c.Ask = &v }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candle := valid
			test.edit(&candle)
			if err := ValidateCandle(candle); err == nil {
				t.Fatal("expected non-finite value to be rejected")
			}
		})
	}
}

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	location, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return location
}

func TestReadCSVWithEndConventionRejectsCalendarIntervalWithoutSessionCalendar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daily_end.csv")
	content := "instrument,interval,timestamp,open,high,low,close,volume\n" +
		"RELIANCE,1d,2026-12-18 15:30:00,100,102,99,101,10\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	rows, report, err := ReadCSVWithOptions(path, CSVReadOptions{TimestampConvention: TimestampAtEnd})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 || len(report.Issues) != 1 {
		t.Fatalf("expected the daily end-timestamp row to be rejected, rows=%d issues=%+v", len(rows), report.Issues)
	}
	if !strings.Contains(report.Issues[0].Message, "session-aware source adapter") {
		t.Fatalf("unexpected normalization issue: %+v", report.Issues[0])
	}
}
