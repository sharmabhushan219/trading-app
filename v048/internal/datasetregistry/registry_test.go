package datasetregistry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func makeDataset(t *testing.T, root, name, source string) string {
	t.Helper()
	path := filepath.Join(root, name)
	_, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: path, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatalf("ingest fixture: %v", err)
	}
	return path
}

func TestInspectValidAndTamperedDataset(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "testdata", "sample_candles.csv")
	dataset := makeDataset(t, root, "valid", source)
	got := Inspect(dataset)
	if got.Status != StatusValid || got.RowCount != 8 || len(got.Errors) != 0 {
		t.Fatalf("unexpected inspection: %+v", got)
	}
	data := filepath.Join(dataset, "candles.csv")
	f, err := os.OpenFile(data, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got = Inspect(dataset)
	if got.Status != StatusRejected {
		t.Fatalf("tampered dataset status = %q, want rejected", got.Status)
	}
}

func TestListAndCompare(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "testdata", "sample_candles.csv")
	a := makeDataset(t, root, "a", source)
	b := makeDataset(t, root, "b", source)
	comparison := Compare(a, b)
	if !comparison.SameDataset || len(comparison.ChangedFields) != 0 {
		t.Fatalf("identical datasets differ: %+v", comparison)
	}
	listed, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].Status != StatusValid || listed[1].Status != StatusValid {
		t.Fatalf("unexpected listing: %+v", listed)
	}
}

func TestReferenceRoundTripAndNoOverwrite(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "testdata", "sample_candles.csv")
	dataset := makeDataset(t, root, "dataset", source)
	refPath := filepath.Join(root, "runs", "sample.ref.json")
	if _, err := CreateReference(dataset, refPath); err != nil {
		t.Fatal(err)
	}
	got, err := VerifyReference(refPath)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusValid {
		t.Fatalf("reference verification status = %q; errors=%v", got.Status, got.Errors)
	}
	if _, err := CreateReference(dataset, refPath); err == nil {
		t.Fatal("expected existing reference to be protected")
	}
}

func TestRejectsSymlinkDatasetDirectory(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	got := Inspect(link)
	if got.Status != StatusRejected {
		t.Fatalf("symlink status = %q, want rejected", got.Status)
	}
}

func TestIssueCountProducesWarningStatus(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "testdata", "sample_candles.csv")
	dataset := makeDataset(t, root, "dataset", source)
	manifestPath := filepath.Join(dataset, "manifest.json")
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["issue_count"] = float64(1)
	b, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(b, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	got := Inspect(dataset)
	if got.Status != StatusWarnings {
		t.Fatalf("status = %q, want warnings", got.Status)
	}
}
