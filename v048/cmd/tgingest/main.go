package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func main() {
	fs := flag.NewFlagSet("tgingest", flag.ExitOnError)
	source := fs.String("input", "testdata/sample_candles.csv", "local source candle CSV")
	destination := fs.String("dataset", "output/datasets/sample", "new immutable dataset directory; must not already exist")
	convention := fs.String("timestamp-convention", "start", "source timestamp convention: start or end")
	_ = fs.Parse(os.Args[1:])
	result, err := ingestion.IngestCSV(ingestion.Config{
		SourcePath: *source, DatasetPath: *destination,
		TimestampConvention: marketdata.TimestampConvention(*convention),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "ingestion failed:", err)
		os.Exit(1)
	}
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(encoded))
	if result.Manifest.IssueCount > 0 || result.Manifest.GapCount > 0 {
		fmt.Fprintln(os.Stderr, "dataset published with quality warnings; inspect source_report before using it")
		os.Exit(2)
	}
}
