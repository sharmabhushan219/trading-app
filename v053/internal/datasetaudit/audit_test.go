package datasetaudit

import (
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func testMaster(t *testing.T) *instruments.Master {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	items := []instruments.Instrument{
		{Provider: "fixture", Exchange: "NSE", Segment: "NSE-INDEX", TradingSymbol: "NIFTY50", Token: "NIFTY", Type: instruments.TypeIndex, LotSize: 1, TickSize: 0.05},
		{Provider: "fixture", Exchange: "NFO", Segment: "NFO-OPT", TradingSymbol: "SYNTH_CE", Token: "CE", Type: instruments.TypeOption, Underlying: "NIFTY", Expiry: time.Date(2026, 12, 22, 0, 0, 0, 0, loc), Strike: 26000, OptionType: instruments.Call, LotSize: 1, TickSize: 0.05},
	}
	master, err := instruments.NewMaster(items, loc)
	if err != nil {
		t.Fatal(err)
	}
	return master
}

func TestAuditReportsMissingBarsPerExpectedSeries(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc) // Friday
	candles := []marketdata.Candle{
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 100, High: 102, Low: 99, Close: 101, Volume: 10},
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 30*time.Minute), Open: 101, High: 103, Low: 100, Close: 102, Volume: 11},
		{Instrument: "SYNTH_CE", Interval: "1m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 20},
	}
	cfg := Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}, {Instrument: "SYNTH_CE", Interval: "1m"}}}
	report, err := Audit(testMaster(t), "fixture", candles, marketdata.Report{RowsRead: 3}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "INCOMPLETE" {
		t.Fatalf("expected INCOMPLETE, got %s", report.Status)
	}
	if report.Series[0].Instrument != "NIFTY50" || report.Series[0].ExpectedBars != 2 || report.Series[0].ActualBars != 2 {
		t.Fatalf("unexpected NIFTY coverage: %+v", report.Series[0])
	}
	if report.Series[1].ExpectedBars != 30 || report.Series[1].ActualBars != 1 || report.Series[1].MissingBars != 29 {
		t.Fatalf("unexpected option coverage: %+v", report.Series[1])
	}
}

func TestAuditPassesCompleteWindow(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	candles := []marketdata.Candle{
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 100, High: 102, Low: 99, Close: 101, Volume: 10},
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 30*time.Minute), Open: 101, High: 103, Low: 100, Close: 102, Volume: 11},
	}
	cfg := Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}}}
	report, err := Audit(testMaster(t), "fixture", candles, marketdata.Report{RowsRead: 2, SourceTimestampConvention: marketdata.TimestampAtEnd, CanonicalTimestampConvention: marketdata.TimestampAtStart}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "PASS" || report.MissingBarsTotal != 0 {
		t.Fatalf("expected complete PASS, got %+v", report)
	}
	if report.TimestampConvention != marketdata.TimestampAtStart || report.CanonicalTimestampConvention != marketdata.TimestampAtStart || report.SourceTimestampConvention != marketdata.TimestampAtEnd {
		t.Fatalf("timestamp provenance is not explicit: %+v", report)
	}
}

func TestAuditRejectsMisalignedCandle(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	candles := []marketdata.Candle{{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 16*time.Minute), Open: 100, High: 102, Low: 99, Close: 101, Volume: 10}}
	cfg := Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}}}
	report, err := Audit(testMaster(t), "fixture", candles, marketdata.Report{RowsRead: 1}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.ErrorCount == 0 || report.Status != "FAIL" {
		t.Fatalf("expected FAIL for misaligned candle, got %+v", report)
	}
}

func TestAuditRejectsWeekend(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 19, 0, 0, 0, 0, loc) // Saturday
	cfg := Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}}}
	report, err := Audit(testMaster(t), "fixture", nil, marketdata.Report{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "FAIL" {
		t.Fatalf("expected weekend to fail, got %s", report.Status)
	}
}

func TestAuditRejectsUnexpectedSeries(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	candles := []marketdata.Candle{{Instrument: "SYNTH_CE", Interval: "1m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 10, High: 11, Low: 9, Close: 10, Volume: 10}}
	cfg := Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}}}
	report, err := Audit(testMaster(t), "fixture", candles, marketdata.Report{RowsRead: 1}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "FAIL" {
		t.Fatalf("expected unexpected series to fail, got %s", report.Status)
	}
}

func TestAuditReportsSourceDuplicatesAsErrors(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	cfg := Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}}}
	source := marketdata.Report{RowsRead: 2, DuplicateCandles: 1, Issues: []marketdata.Issue{{Row: 3, Code: "duplicate", Message: "duplicate candle"}}}
	report, err := Audit(testMaster(t), "fixture", nil, source, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.ErrorCount == 0 {
		t.Fatal("expected source duplicate to be reported")
	}
}

func TestAuditRejectsDuplicateNormalizedCandles(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	date := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	candle := marketdata.Candle{Instrument: "NIFTY50", Interval: "15m", Timestamp: date.Add(9*time.Hour + 15*time.Minute), Open: 100, High: 102, Low: 99, Close: 101, Volume: 10}
	candles := []marketdata.Candle{candle, candle}
	cfg := Config{Provider: "fixture", SessionDate: date, WindowStart: "09:15", WindowEnd: "09:45", Location: loc,
		ExpectedSeries: []SeriesKey{{Instrument: "NIFTY50", Interval: "15m"}}}
	report, err := Audit(testMaster(t), "fixture", candles, marketdata.Report{RowsRead: 2}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "FAIL" {
		t.Fatalf("expected duplicate candle to fail audit, got %s", report.Status)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == "duplicate_candle" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected duplicate_candle finding, got %+v", report.Findings)
	}
}
