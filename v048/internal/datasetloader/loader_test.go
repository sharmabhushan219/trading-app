package datasetloader

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func fixtureMaster(t *testing.T) *instruments.Master {
	t.Helper()
	loc, _ := time.LoadLocation("Asia/Kolkata")
	m, err := instruments.LoadCSV(filepath.Join("..", "..", "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func makeDataset(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dataset")
	_, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: path, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadVerifiedCashEquitySelection(t *testing.T) {
	root := filepath.Join("..", "..")
	path := makeDataset(t, filepath.Join(root, "testdata", "paper_equity_fixture.csv"))
	loaded, err := Load(Config{DatasetPath: path, Provider: "fixture", Symbol: "RELIANCE", Interval: "1m", Master: fixtureMaster(t)})
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Inspection.Status != "valid" || len(loaded.Candles) == 0 {
		t.Fatalf("unexpected load: %+v", loaded)
	}
	for _, c := range loaded.Candles {
		if c.Instrument != "RELIANCE" || c.Interval != "1m" {
			t.Fatalf("unexpected candle selected: %+v", c)
		}
	}
}

func TestLoadRejectsModifiedDatasetBeforeReading(t *testing.T) {
	root := filepath.Join("..", "..")
	path := makeDataset(t, filepath.Join(root, "testdata", "paper_equity_fixture.csv"))
	file := filepath.Join(path, "candles.csv")
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\n")
	_ = f.Close()
	_, err = Load(Config{DatasetPath: path, Provider: "fixture", Symbol: "RELIANCE", Interval: "1m", Master: fixtureMaster(t)})
	if err == nil {
		t.Fatal("expected modified dataset rejection")
	}
}

func TestLoadRejectsIndexAndMissingSelection(t *testing.T) {
	root := filepath.Join("..", "..")
	path := makeDataset(t, filepath.Join(root, "testdata", "paper_equity_fixture.csv"))
	_, err := Load(Config{DatasetPath: path, Provider: "fixture", Symbol: "NIFTY50", Interval: "1m", Master: fixtureMaster(t)})
	if err == nil {
		t.Fatal("expected index rejection")
	}
	_, err = Load(Config{DatasetPath: path, Provider: "fixture", Symbol: "RELIANCE", Interval: "5m", Master: fixtureMaster(t)})
	if err == nil {
		t.Fatal("expected empty selection rejection")
	}
}
