package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func main() {
	fs := flag.NewFlagSet("validate", flag.ExitOnError)
	input := fs.String("input", "testdata/sample_candles.csv", "input candle CSV")
	normalized := fs.String("normalized", "", "optional path for normalized CSV output")
	convention := fs.String("timestamp-convention", "start", "source timestamp convention: start or end (end is normalized to candle start)")
	jsonOut := fs.String("json", "", "optional path for JSON report")
	_ = fs.Parse(os.Args[1:])
	rows, report, err := marketdata.ReadCSVWithOptions(*input, marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampConvention(*convention)})
	if err != nil {
		fmt.Fprintln(os.Stderr, "validation failed:", err)
		os.Exit(1)
	}
	if *normalized != "" {
		if err := marketdata.WriteNormalizedCSV(*normalized, rows); err != nil {
			fmt.Fprintln(os.Stderr, "write normalized CSV:", err)
			os.Exit(1)
		}
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *jsonOut != "" {
		if err := os.WriteFile(*jsonOut, encoded, 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Println(string(encoded))
	if len(report.Issues) > 0 {
		fmt.Fprintf(os.Stderr, "\nFound %d data-quality issue(s). See report above.\n", len(report.Issues))
		os.Exit(2)
	}
}
