package ingestion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func TestIngestCSVPublishesNormalizedImmutableDataset(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.csv")
	body := "instrument,interval,timestamp,open,high,low,close,volume\nRELIANCE,1m,2026-12-18 09:15,100,102,99,101,10\nRELIANCE,1m,2026-12-18 09:16,101,103,100,102,12\n"
	if err := os.WriteFile(source, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "datasets", "reliance-1m")
	result, err := IngestCSV(Config{SourcePath: source, DatasetPath: destination})
	if err != nil {
		t.Fatal(err)
	}
	if result.Manifest.ValidRows != 2 || result.Manifest.IssueCount != 0 || result.Manifest.GapCount != 0 {
		t.Fatalf("unexpected manifest: %+v", result.Manifest)
	}
	if !strings.HasPrefix(result.Manifest.DatasetID, "sha256:") || len(result.Manifest.SourceSHA256) != 64 || len(result.Manifest.DatasetSHA256) != 64 {
		t.Fatalf("missing hashes: %+v", result.Manifest)
	}
	if result.Manifest.HashAlgorithm != "SHA-256" || result.Manifest.SourceSizeBytes <= 0 || len(result.Manifest.Transformations) == 0 {
		t.Fatalf("missing provenance metadata: %+v", result.Manifest)
	}
	data, err := os.ReadFile(filepath.Join(destination, "candles.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "2026-12-18T09:15:00+05:30") {
		t.Fatalf("expected normalized timestamp in %s", data)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(destination, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.DatasetID != result.Manifest.DatasetID {
		t.Fatal("manifest does not match result")
	}
	if _, err := IngestCSV(Config{SourcePath: source, DatasetPath: destination}); err == nil {
		t.Fatal("expected existing destination to be rejected")
	}
}

func TestIngestCSVRecordsQualityIssuesAndGaps(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.csv")
	body := "instrument,interval,timestamp,open,high,low,close,volume\nABC,1m,2026-12-18 09:15,10,11,9,10,1\nABC,1m,2026-12-18 09:17,10,11,9,10,1\nABC,1m,2026-12-18 09:17,10,11,9,10,1\n"
	if err := os.WriteFile(source, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := IngestCSV(Config{SourcePath: source, DatasetPath: filepath.Join(root, "dataset"), TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	if result.Manifest.DuplicateCandles != 1 || result.Manifest.GapCount != 1 || result.Manifest.IssueCount != 1 {
		t.Fatalf("quality metrics not recorded: %+v", result.Manifest)
	}
}

func TestIngestCSVRejectsEmptyOrInvalidInput(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "bad.csv")
	if err := os.WriteFile(source, []byte("instrument,interval,timestamp,open,high,low,close,volume\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := IngestCSV(Config{SourcePath: source, DatasetPath: filepath.Join(root, "dataset")}); err == nil {
		t.Fatal("expected empty dataset rejection")
	}
	if _, err := IngestCSV(Config{SourcePath: source}); err == nil {
		t.Fatal("expected missing destination rejection")
	}
}

func TestPreviewCSVDoesNotPublishAndExplainsWarnings(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "preview.csv")
	body := "instrument,interval,timestamp,open,high,low,close,volume\nABC,1m,2026-12-18 09:15,10,11,9,10,1\nABC,1m,2026-12-18 09:17,10,11,9,10,1\nABC,1m,2026-12-18 09:17,10,11,9,10,1\n"
	if err := os.WriteFile(source, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewCSV(Config{SourcePath: source, TimestampConvention: marketdata.TimestampAtStart}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.ReadyToPublish || preview.SourceReport.ValidRows != 2 || preview.SourceReport.DuplicateCandles != 1 || len(preview.PublishWarnings) == 0 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if preview.SourceFile != "preview.csv" || len(preview.SourceSHA256) != 64 || len(preview.Sample) != 2 {
		t.Fatalf("missing preview metadata: %+v", preview)
	}
	if _, err := os.Stat(filepath.Join(root, "dataset")); !os.IsNotExist(err) {
		t.Fatal("preview unexpectedly created a dataset")
	}
}

func TestPreviewCSVRejectsEmptyDataset(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "empty.csv")
	if err := os.WriteFile(source, []byte("instrument,interval,timestamp,open,high,low,close,volume\n"), 0600); err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewCSV(Config{SourcePath: source}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if preview.ReadyToPublish || len(preview.BlockingReasons) == 0 {
		t.Fatalf("empty input should be blocked: %+v", preview)
	}
}
