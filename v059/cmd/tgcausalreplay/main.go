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
	"trading-gate-offline-data-proof/internal/replay"
)

func main() {
	masterPath := flag.String("master", "testdata/instrument_master.csv", "normalized instrument master CSV")
	provider := flag.String("provider", "fixture", "provider namespace in the instrument master")
	inputPath := flag.String("input", "testdata/complete_intraday_candles.csv", "canonical candle-start CSV")
	jsonPath := flag.String("json", "", "optional path for causal replay summary JSON")
	flag.Parse()

	if err := run(*masterPath, *provider, *inputPath, *jsonPath); err != nil {
		fmt.Fprintf(os.Stderr, "causal replay failed: %v\n", err)
		os.Exit(1)
	}
}

func run(masterPath, provider, inputPath, jsonPath string) error {
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return fmt.Errorf("load exchange timezone: %w", err)
	}
	master, err := instruments.LoadCSV(masterPath, location)
	if err != nil {
		return fmt.Errorf("load instrument master: %w", err)
	}
	candles, sourceReport, err := marketdata.ReadCSVWithOptions(inputPath, marketdata.CSVReadOptions{
		Location: location, TimestampConvention: marketdata.TimestampAtStart,
	})
	if err != nil {
		return fmt.Errorf("read candles: %w", err)
	}
	if len(sourceReport.Issues) > 0 {
		return fmt.Errorf("source CSV contains %d parsing or validation issues; fix them before replay", len(sourceReport.Issues))
	}

	fmt.Printf("Causal event-time replay: provider=%s (offline fixture)\n", provider)
	fmt.Println("Availability rule: candle-start + fixed intraday interval")
	fmt.Println("Same-time completions are delivered together; batch order is not arrival order.")
	fmt.Printf("Instrument master: %s (%d instruments)\n", masterPath, len(master.Instruments()))
	fmt.Printf("Candle source: %s (%d valid candles)\n", inputPath, len(candles))

	summary, err := instrumentreplay.RunCausalBatches(
		context.Background(), master, provider, candles, location,
		replay.FixedIntradayAvailabilityResolver{},
		func(_ context.Context, batch replay.EventBatch) error {
			fmt.Printf("\nBATCH %03d | available_at=%s | events=%d\n", batch.Sequence, batch.AvailableAt.Format(time.RFC3339), len(batch.Events))
			for _, event := range batch.Events {
				instrumentType := "UNKNOWN"
				token := ""
				if event.Instrument != nil {
					instrumentType = string(event.Instrument.Type)
					token = event.Instrument.Token
				}
				fmt.Printf("  event=%03d start=%s %-36s %-6s %-4s token=%s O=%.2f H=%.2f L=%.2f C=%.2f V=%.0f\n",
					event.Sequence,
					event.Timestamp.Format("15:04:05"),
					event.Candle.Instrument,
					instrumentType,
					event.Candle.Interval,
					token,
					event.Candle.Open, event.Candle.High, event.Candle.Low, event.Candle.Close, event.Candle.Volume,
				)
			}
			return nil
		},
	)
	if err != nil {
		return err
	}

	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return fmt.Errorf("encode summary: %w", err)
	}
	fmt.Printf("\nCausal replay summary:\n%s\n", encoded)
	if jsonPath != "" {
		if err := writeJSON(jsonPath, encoded); err != nil {
			return err
		}
		fmt.Printf("Wrote summary: %s\n", jsonPath)
	}
	fmt.Println("Offline educational replay only: fixture data; no broker connection, live feed, or order functionality.")
	return nil
}

func writeJSON(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
