package researchpipeline

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papersimulation"
	"trading-gate-offline-data-proof/internal/researchapproval"
)

func TestPaperEvaluatorRechecksDatasetIdentityBeforeFactory(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.csv")
	dataset := filepath.Join(root, "dataset")
	content := "instrument,interval,timestamp,open,high,low,close,volume\nINFY,1d,2026-12-15T09:15:00+05:30,100,110,95,108,1000\n"
	if err := os.WriteFile(source, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: dataset, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	evaluator, err := NewPaperEvaluator(func(_ researchapproval.DatasetDecision, candles []marketdata.Candle, _ marketdata.Report) (papersimulation.Config, error) {
		called = true
		if len(candles) != 1 {
			t.Fatalf("candles=%d", len(candles))
		}
		return papersimulation.Config{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	decision := researchapproval.DatasetDecision{Status: researchapproval.StatusApproved, DatasetPath: dataset, DatasetID: result.Manifest.DatasetID, DatasetSHA256: result.Manifest.DatasetSHA256}
	// Tampering after approval must stop execution before the strategy factory.
	f, err := os.OpenFile(filepath.Join(dataset, "candles.csv"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := evaluator(context.Background(), decision); err == nil {
		t.Fatal("expected changed dataset to be rejected")
	}
	if called {
		t.Fatal("factory was called after dataset identity changed")
	}
}
