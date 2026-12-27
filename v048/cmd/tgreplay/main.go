package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "replay failed:", err)
		os.Exit(1)
	}
}

func run() error {
	fs := flag.NewFlagSet("tgreplay", flag.ContinueOnError)
	input := fs.String("input", "testdata/sample_candles.csv", "input candle CSV")
	instrument := fs.String("instrument", "", "optional exact instrument filter")
	interval := fs.String("interval", "", "optional interval filter, e.g. 1m or 15m")
	fromText := fs.String("from", "", "optional inclusive RFC3339 start timestamp")
	toText := fs.String("to", "", "optional exclusive RFC3339 end timestamp")
	summaryJSON := fs.String("summary-json", "", "optional path for replay summary JSON")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	candles, validation, err := marketdata.ReadCSV(*input)
	if err != nil {
		return err
	}
	if len(validation.Issues) > 0 {
		return fmt.Errorf("input contains %d data-quality issue(s); fix or review them before replay", len(validation.Issues))
	}

	cfg := replay.Config{}
	if strings.TrimSpace(*instrument) != "" {
		cfg.Instruments = []string{strings.TrimSpace(*instrument)}
	}
	if strings.TrimSpace(*interval) != "" {
		cfg.Intervals = []string{strings.TrimSpace(*interval)}
	}
	if *fromText != "" {
		cfg.From, err = time.Parse(time.RFC3339, *fromText)
		if err != nil {
			return fmt.Errorf("parse --from as RFC3339: %w", err)
		}
	}
	if *toText != "" {
		cfg.To, err = time.Parse(time.RFC3339, *toText)
		if err != nil {
			return fmt.Errorf("parse --to as RFC3339: %w", err)
		}
	}

	fmt.Printf("Replaying %s\n", *input)
	summary, err := replay.Run(context.Background(), candles, cfg, func(_ context.Context, event replay.Event) error {
		c := event.Candle
		fmt.Printf("%04d  %s  %-20s %-4s  O=%g H=%g L=%g C=%g V=%g\n",
			event.Sequence,
			event.Timestamp.Format(time.RFC3339),
			c.Instrument,
			c.Interval,
			c.Open, c.High, c.Low, c.Close, c.Volume,
		)
		return nil
	})
	if err != nil {
		return err
	}

	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return fmt.Errorf("encode replay summary: %w", err)
	}
	fmt.Printf("\nReplay summary:\n%s\n", encoded)
	if *summaryJSON != "" {
		if err := os.WriteFile(*summaryJSON, append(encoded, '\n'), 0600); err != nil {
			return fmt.Errorf("write replay summary: %w", err)
		}
	}
	if summary.EventCount == 0 {
		return errors.New("no candles matched the replay filters")
	}
	return nil
}
