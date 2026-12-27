package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"trading-gate-offline-data-proof/internal/aggregation"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "aggregation failed:", err)
		os.Exit(1)
	}
}

func run() error {
	fs := flag.NewFlagSet("tgaggregate", flag.ContinueOnError)
	input := fs.String("input", "testdata/sample_1m_series.csv", "input 1m candle CSV")
	target := fs.String("target", "5m", "target interval: 5m or 15m")
	convention := fs.String("timestamp-convention", "start", "source timestamp convention: start or end")
	output := fs.String("output", "", "optional path for aggregated CSV output")
	reportJSON := fs.String("report-json", "", "optional path for aggregation report JSON")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	candles, validation, err := marketdata.ReadCSVWithOptions(*input, marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampConvention(*convention)})
	if err != nil {
		return err
	}
	if len(validation.Issues) > 0 {
		return fmt.Errorf("input contains %d data-quality issue(s); review them before aggregation", len(validation.Issues))
	}

	result, err := aggregation.Aggregate1m(candles, aggregation.Config{
		TargetInterval:      *target,
		TimestampConvention: aggregation.TimestampAtStart,
	})
	if err != nil {
		return err
	}

	fmt.Printf("Aggregating %s into %s candles (source timestamps: %s; canonical output: start)\n", *input, *target, *convention)
	for i, candle := range result.Candles {
		fmt.Printf("%04d  %s  %-20s %-4s  O=%g H=%g L=%g C=%g V=%g\n",
			i+1,
			candle.Timestamp.Format(time.RFC3339),
			candle.Instrument,
			candle.Interval,
			candle.Open, candle.High, candle.Low, candle.Close, candle.Volume,
		)
	}

	encoded, err := json.MarshalIndent(result.Report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode aggregation report: %w", err)
	}
	fmt.Printf("\nAggregation report:\n%s\n", encoded)

	if *output != "" {
		if err := writeCandlesCSV(*output, result.Candles); err != nil {
			return err
		}
		fmt.Printf("\nWrote aggregated candles to %s\n", *output)
	}
	if *reportJSON != "" {
		if err := os.WriteFile(*reportJSON, append(encoded, '\n'), 0600); err != nil {
			return fmt.Errorf("write aggregation report: %w", err)
		}
		fmt.Printf("Wrote aggregation report to %s\n", *reportJSON)
	}
	return nil
}

func writeCandlesCSV(path string, candles []marketdata.Candle) error {
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create output CSV: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"instrument", "interval", "timestamp", "open", "high", "low", "close", "volume"}); err != nil {
		return fmt.Errorf("write output CSV header: %w", err)
	}
	for _, c := range candles {
		record := []string{
			c.Instrument,
			c.Interval,
			c.Timestamp.Format(time.RFC3339Nano),
			strconv.FormatFloat(c.Open, 'f', -1, 64),
			strconv.FormatFloat(c.High, 'f', -1, 64),
			strconv.FormatFloat(c.Low, 'f', -1, 64),
			strconv.FormatFloat(c.Close, 'f', -1, 64),
			strconv.FormatFloat(c.Volume, 'f', -1, 64),
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("write output CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush output CSV: %w", err)
	}
	return nil
}
