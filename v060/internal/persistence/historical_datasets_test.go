package persistence

import (
	"strings"
	"testing"
	"time"
)

func TestHistoricalDatasetAndImportRunUseExplicitTables(t *testing.T) {
	if got := (HistoricalDataset{}).TableName(); got != "historical_datasets" {
		t.Fatalf("dataset table = %q", got)
	}
	if got := (HistoricalImportRun{}).TableName(); got != "historical_import_runs" {
		t.Fatalf("import run table = %q", got)
	}
}

func TestNormalizeHistoricalDatasetFilter(t *testing.T) {
	got, err := NormalizeHistoricalDatasetFilter(HistoricalDatasetFilter{Provider: " offline-csv-v0601 ", Instrument: " nifty50 ", Interval: "15M"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "offline-csv-v0601" || got.Instrument != "NIFTY50" || got.Interval != "15m" || got.Limit != 25 || got.Offset != 0 {
		t.Fatalf("unexpected filter: %+v", got)
	}
	for _, input := range []HistoricalDatasetFilter{{Limit: 101}, {Offset: -1}, {Provider: "bad\nprovider"}, {Instrument: strings.Repeat("A", 101)}} {
		if _, err := NormalizeHistoricalDatasetFilter(input); err == nil {
			t.Errorf("expected invalid filter: %+v", input)
		}
	}
}

func TestNormalizeHistoricalImportRunFilter(t *testing.T) {
	got, err := NormalizeHistoricalImportRunFilter(HistoricalImportRunFilter{Instrument: " nifty50 ", Status: "rejected"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Instrument != "NIFTY50" || got.Status != HistoricalImportRejected || got.Limit != 25 {
		t.Fatalf("unexpected filter: %+v", got)
	}
	if _, err := NormalizeHistoricalImportRunFilter(HistoricalImportRunFilter{Status: "SUCCESS"}); err == nil {
		t.Fatal("unknown status accepted")
	}
}

func TestNormalizeHistoricalImportStart(t *testing.T) {
	from := time.Date(2026, 12, 17, 3, 45, 0, 0, time.UTC)
	valid := HistoricalImportStart{
		RunKey: "0123456789abcdef0123456789abcdef", Provider: "offline-csv-v0601",
		Instrument: " nifty50 ", Interval: "15M", SourceFilename: "sample_candles.csv",
		SourceSHA256: strings.Repeat("a", 64), RequestedFrom: from, RequestedTo: from.Add(time.Hour), CSVValidRows: 8,
	}
	got, err := normalizeHistoricalImportStart(valid)
	if err != nil {
		t.Fatal(err)
	}
	if got.Instrument != "NIFTY50" || got.Interval != "15m" || got.Status != HistoricalImportStarted || got.StartedAt.IsZero() {
		t.Fatalf("unexpected import run: %+v", got)
	}
	invalid := valid
	invalid.SourceSHA256 = "not-a-checksum"
	if _, err := normalizeHistoricalImportStart(invalid); err == nil {
		t.Fatal("invalid checksum accepted")
	}
	invalid = valid
	invalid.RequestedTo = invalid.RequestedFrom
	if _, err := normalizeHistoricalImportStart(invalid); err == nil {
		t.Fatal("invalid request range accepted")
	}
	invalid = valid
	invalid.CSVValidRows = -1
	if _, err := normalizeHistoricalImportStart(invalid); err == nil {
		t.Fatal("negative CSV row count accepted")
	}
}

func TestHistoricalImportCompletionRequiresPublishedCoverage(t *testing.T) {
	from := time.Date(2026, 12, 17, 3, 45, 0, 0, time.UTC)
	valid := HistoricalImportCompletion{EventsRead: 3, EventsPublished: 3, CoverageStart: from, CoverageEnd: from.Add(30 * time.Minute)}
	if err := validateHistoricalImportCompletion(valid); err != nil {
		t.Fatalf("valid completion rejected: %v", err)
	}
	for _, input := range []HistoricalImportCompletion{
		{},
		{EventsRead: 2, EventsPublished: 0, CoverageStart: from, CoverageEnd: from},
		{EventsRead: 1, EventsPublished: 2, CoverageStart: from, CoverageEnd: from},
		{EventsRead: 1, EventsPublished: 1, CoverageStart: from.Add(time.Minute), CoverageEnd: from},
	} {
		if err := validateHistoricalImportCompletion(input); err == nil {
			t.Errorf("invalid completion accepted: %+v", input)
		}
	}
}
