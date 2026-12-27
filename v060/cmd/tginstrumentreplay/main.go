package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"trading-gate-offline-data-proof/internal/instrumentreplay"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

type output struct {
	Summary instrumentreplay.Summary `json:"summary"`
}

func main() {
	masterPath := flag.String("master", "testdata/instrument_master.csv", "normalized instrument-master CSV")
	inputPath := flag.String("input", "testdata/instrument_replay_candles.csv", "historical candle CSV")
	provider := flag.String("provider", "fixture", "provider namespace in normalized master")
	timezone := flag.String("timezone", "Asia/Kolkata", "exchange IANA timezone")
	jsonPath := flag.String("json", "", "optional JSON summary output path")
	flag.Parse()

	location, err := time.LoadLocation(*timezone)
	if err != nil {
		fail("load timezone: %v", err)
	}
	master, err := instruments.LoadCSV(*masterPath, location)
	if err != nil {
		fail("load normalized instrument master: %v", err)
	}
	candles, report, err := marketdata.ReadCSV(*inputPath)
	if err != nil {
		fail("read candle CSV: %v", err)
	}
	if len(report.Issues) != 0 {
		fail("candle file has %d data-quality issues; refusing to replay (first issue: row %d: %s)", len(report.Issues), report.Issues[0].Row, report.Issues[0].Message)
	}

	fmt.Printf("Instrument-aware replay: provider=%s (offline fixtures only)\n", *provider)
	fmt.Printf("Instrument master: %s (%d instruments)\n", *masterPath, len(master.Instruments()))
	fmt.Printf("Candle file: %s (%d valid candles)\n", *inputPath, len(candles))

	summary, err := instrumentreplay.Run(context.Background(), master, *provider, candles, location, func(_ context.Context, event instrumentreplay.Event) error {
		fmt.Printf("%04d  %s  %-34s %-6s %-6s token=%s O=%.2f H=%.2f L=%.2f C=%.2f V=%.0f\n",
			event.Sequence,
			event.Timestamp.Format(time.RFC3339),
			event.Instrument.TradingSymbol,
			event.Instrument.Type,
			event.Candle.Interval,
			event.Instrument.Token,
			event.Candle.Open,
			event.Candle.High,
			event.Candle.Low,
			event.Candle.Close,
			event.Candle.Volume,
		)
		return nil
	})
	if err != nil {
		fail("instrument-aware replay failed: %v", err)
	}

	fmt.Println("\nInstrument-aware replay summary:")
	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		fail("encode summary: %v", err)
	}
	fmt.Println(string(encoded))
	if *jsonPath != "" {
		if err := os.MkdirAll(filepath.Dir(*jsonPath), 0755); err != nil {
			fail("create JSON output directory: %v", err)
		}
		if err := os.WriteFile(*jsonPath, append(encoded, '\n'), 0600); err != nil {
			fail("write JSON summary: %v", err)
		}
		fmt.Printf("Wrote summary to %s\n", *jsonPath)
	}
	fmt.Println("Offline educational replay only: no broker connections, accounts, live feeds, or order functionality.")
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
