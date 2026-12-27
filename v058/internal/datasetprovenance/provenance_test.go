package datasetprovenance

import (
	"os"
	"path/filepath"
	"testing"
	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func fixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "source.csv")
	b := "instrument,interval,timestamp,open,high,low,close,volume\nABC,1m,2026-12-18 09:15,10,11,9,10,1\n"
	if err := os.WriteFile(src, []byte(b), 0600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dataset")
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: src, DatasetPath: dst, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}
	return dst, src
}
func TestVerifyMatchesSourceAndRecordsTransformations(t *testing.T) {
	dst, src := fixture(t)
	r, err := Verify(dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if r.Integrity != "PASS" || r.SourceCheck != "MATCH" || r.VerifiedRows != 1 || len(r.Transformations) == 0 || r.ManifestSHA256 == "" {
		t.Fatalf("unexpected report: %+v", r)
	}
}
func TestVerifyDetectsChangedSource(t *testing.T) {
	dst, src := fixture(t)
	f, _ := os.OpenFile(src, os.O_APPEND|os.O_WRONLY, 0)
	_, _ = f.WriteString("\n")
	_ = f.Close()
	r, err := Verify(dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if r.Integrity != "REJECTED" || r.SourceCheck != "MISMATCH" {
		t.Fatalf("expected mismatch: %+v", r)
	}
}
func TestVerifyDetectsChangedDataset(t *testing.T) {
	dst, src := fixture(t)
	f, _ := os.OpenFile(filepath.Join(dst, "candles.csv"), os.O_APPEND|os.O_WRONLY, 0)
	_, _ = f.WriteString("\n")
	_ = f.Close()
	r, err := Verify(dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if r.Integrity != "REJECTED" {
		t.Fatalf("expected rejected: %+v", r)
	}
}
