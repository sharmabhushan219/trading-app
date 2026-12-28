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

func TestResearchRunDatasetBindingUsesExplicitTableAndNormalizesInput(t *testing.T) {
	if got := (ResearchRunDatasetBinding{}).TableName(); got != "research_run_dataset_bindings" {
		t.Fatalf("binding table = %q", got)
	}
	sha := strings.Repeat("a", 64)
	input := ResearchRunDatasetBindingInput{
		ResearchRunID:  "sha256:" + strings.Repeat("b", 64),
		ArtifactSHA256: sha, ResultSHA256: sha,
		ArtifactDatasetID: "sha256:" + sha, ArtifactDatasetSHA256: sha, ManifestSHA256: sha,
		RegisteredDatasetID: 7, DatasetKey: sha, Provider: " offline-csv ",
		Instrument: " nifty50 ", Interval: "15M", SourceSHA256: sha,
		CoverageStart: time.Date(2026, 12, 18, 3, 45, 0, 0, time.UTC),
		CoverageEnd:   time.Date(2026, 12, 18, 4, 0, 0, 0, time.UTC),
		StrategyName:  " strategy ", StrategyConfigSHA256: sha,
		Mode: " OFFLINE_PAPER ", CodeVersion: " 0.62 ",
	}
	got, err := normalizeResearchRunDatasetBinding(input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "offline-csv" || got.Instrument != "NIFTY50" || got.Interval != "15m" || got.StrategyName != "strategy" {
		t.Fatalf("binding values were not normalized: %+v", got)
	}
}

func TestNormalizeResearchRunDatasetBindingFilter(t *testing.T) {
	got, err := NormalizeResearchRunDatasetBindingFilter(ResearchRunDatasetBindingFilter{ResearchRunID: " sha256:" + strings.Repeat("a", 64) + " ", RegisteredDatasetID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if got.ResearchRunID != "sha256:"+strings.Repeat("a", 64) || got.Limit != 25 || got.RegisteredDatasetID != 7 {
		t.Fatalf("unexpected normalized filter: %+v", got)
	}
	for _, filter := range []ResearchRunDatasetBindingFilter{
		{Limit: 101}, {Offset: -1}, {Offset: 100001}, {ResearchRunID: "bad\nrun"},
	} {
		if _, err := NormalizeResearchRunDatasetBindingFilter(filter); err == nil {
			t.Errorf("invalid filter was accepted: %+v", filter)
		}
	}
}

func TestNormalizeResearchRunDatasetBindingRejectsInvalidIdentity(t *testing.T) {
	sha := strings.Repeat("a", 64)
	valid := ResearchRunDatasetBindingInput{
		ResearchRunID: "sha256:" + strings.Repeat("b", 64), ArtifactSHA256: sha, ResultSHA256: sha,
		ArtifactDatasetID: "sha256:" + sha, ArtifactDatasetSHA256: sha, ManifestSHA256: sha,
		RegisteredDatasetID: 1, DatasetKey: sha, Provider: "csv", Instrument: "NIFTY50", Interval: "15m",
		SourceSHA256: sha, CoverageStart: time.Now().UTC(), CoverageEnd: time.Now().UTC(),
		StrategyName: "offline-test", StrategyConfigSHA256: sha, Mode: "OFFLINE", CodeVersion: "0.62",
	}
	invalid := valid
	invalid.ArtifactDatasetID = "sha256:" + strings.Repeat("c", 64)
	if _, err := normalizeResearchRunDatasetBinding(invalid); err == nil {
		t.Fatal("mismatched artifact dataset ID was accepted")
	}
}
