// tgresearchdataset produces a read-only readiness assessment for one
// PostgreSQL-registered historical dataset. It does not run a strategy.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"trading-gate-offline-data-proof/internal/datasetselection"
	"trading-gate-offline-data-proof/internal/persistence"
)

func main() {
	flags := flag.NewFlagSet("tgresearchdataset", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	datasetID := flags.Uint64("dataset-id", 0, "registered historical dataset ID (required)")
	minimumDailyBars := flags.Int("minimum-daily-bars", datasetselection.DefaultMinimumDailyBars, "minimum daily candles for exploratory review")
	if err := flags.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if flags.NArg() != 0 || *datasetID == 0 {
		fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgresearchdataset --dataset-id ID [--minimum-daily-bars 200]")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := persistence.ConfigFromEnvironment()
	if err != nil {
		fatal(err)
	}
	db, err := persistence.Open(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()
	repository, err := persistence.NewRepository(db)
	if err != nil {
		fatal(err)
	}
	snapshot, err := repository.GetHistoricalDatasetResearchSnapshot(ctx, *datasetID)
	if err != nil {
		fatal(err)
	}
	d := snapshot.Dataset
	report, err := datasetselection.Assess(datasetselection.Evidence{
		DatasetID: d.ID, DatasetKey: d.DatasetKey, Provider: d.Provider,
		Instrument: d.Instrument, Interval: d.Interval, DatasetStatus: d.Status,
		SourceKind: d.SourceKind, VolumeStatus: d.VolumeStatus,
		RegisteredCandleCount: d.CandleCount, StoredCandleCount: snapshot.StoredCandleCount,
		FinalCandleCount:      snapshot.FinalCandleCount,
		HistoricalSourceCount: snapshot.HistoricalSourceCount, ProvidedVolumeCount: snapshot.ProvidedVolumeCount,
		CoverageStart: d.CoverageStart,
		CoverageEnd:   d.CoverageEnd, ObservedFirstCandle: snapshot.FirstCandle,
		ObservedLastCandle: snapshot.LastCandle, CompletedImportRunCount: snapshot.CompletedImportRunCount,
	}, *minimumDailyBars)
	if err != nil {
		fatal(err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		fatal(err)
	}
	fmt.Fprintln(os.Stderr, "READ-ONLY DATASET ASSESSMENT — no backtest, strategy evaluation, broker connection, or order API was invoked.")
}

func fatal(err error) {
	log.Printf("historical dataset assessment failed: %v", err)
	os.Exit(1)
}
