// tgproviderreplay demonstrates provider-backed historical replay using an
// offline CSV fixture. It does not connect to brokers or place orders.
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
	"trading-gate-offline-data-proof/internal/marketdata/fixtureprovider"
	"trading-gate-offline-data-proof/internal/providerreplay"
	"trading-gate-offline-data-proof/internal/replay"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "provider replay failed:", err)
		os.Exit(1)
	}
}

func run() error {
	fs := flag.NewFlagSet("tgproviderreplay", flag.ContinueOnError)
	input := fs.String("input", "testdata/sample_candles.csv", "offline candle CSV fixture")
	instrument := fs.String("instrument", "NIFTY50", "instrument to replay")
	interval := fs.String("interval", "15m", "candle interval to replay")
	fromText := fs.String("from", "", "optional inclusive RFC3339 start timestamp")
	toText := fs.String("to", "", "optional exclusive RFC3339 end timestamp")
	summaryPath := fs.String("summary-json", "", "optional output path for replay summary JSON")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(*instrument) == "" || strings.TrimSpace(*interval) == "" {
		return errors.New("--instrument and --interval must not be empty")
	}

	candles, validation, err := marketdata.ReadCSV(*input)
	if err != nil {
		return err
	}
	if len(validation.Issues) > 0 {
		return fmt.Errorf("input contains %d data-quality issue(s); review them before replay", len(validation.Issues))
	}

	matching := make([]marketdata.Candle, 0)
	for _, candle := range candles {
		if strings.EqualFold(strings.TrimSpace(candle.Instrument), strings.TrimSpace(*instrument)) && strings.EqualFold(strings.TrimSpace(candle.Interval), strings.TrimSpace(*interval)) {
			matching = append(matching, candle)
		}
	}
	if len(matching) == 0 {
		return fmt.Errorf("no %s candles found for instrument %s", *interval, *instrument)
	}

	from := matching[0].Timestamp
	to := matching[0].Timestamp
	for _, candle := range matching[1:] {
		if candle.Timestamp.Before(from) {
			from = candle.Timestamp
		}
		if candle.Timestamp.After(to) {
			to = candle.Timestamp
		}
	}
	to = to.Add(time.Nanosecond) // Make the inferred upper bound exclusive.
	if *fromText != "" {
		from, err = time.Parse(time.RFC3339Nano, *fromText)
		if err != nil {
			return fmt.Errorf("parse --from as RFC3339: %w", err)
		}
	}
	if *toText != "" {
		to, err = time.Parse(time.RFC3339Nano, *toText)
		if err != nil {
			return fmt.Errorf("parse --to as RFC3339: %w", err)
		}
	}

	request := marketdata.HistoricalRequest{Instrument: *instrument, Interval: *interval, From: from, To: to}
	provider, err := fixtureprovider.New("offline-csv-fixture", nil, candles)
	if err != nil {
		return fmt.Errorf("create fixture provider: %w", err)
	}

	fmt.Printf("Provider-backed replay: %s (offline fixture; read-only)\n", provider.Name())
	fmt.Printf("Request: %s %s [%s, %s)\n", request.Instrument, request.Interval, request.From.Format(time.RFC3339Nano), request.To.Format(time.RFC3339Nano))

	result, err := providerreplay.Run(context.Background(), provider, request, func(_ context.Context, event replay.Event) error {
		c := event.Candle
		fmt.Printf("%04d  %s  %-20s %-4s  O=%g H=%g L=%g C=%g V=%g\n",
			event.Sequence, event.Timestamp.Format(time.RFC3339), c.Instrument, c.Interval,
			c.Open, c.High, c.Low, c.Close, c.Volume)
		return nil
	})
	if err != nil {
		return err
	}

	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("encode replay result: %w", err)
	}
	fmt.Printf("\nProvider replay summary:\n%s\n", encoded)
	if *summaryPath != "" {
		if err := os.WriteFile(*summaryPath, append(encoded, '\n'), 0600); err != nil {
			return fmt.Errorf("write replay summary: %w", err)
		}
		fmt.Printf("Wrote summary to %s\n", *summaryPath)
	}
	fmt.Println("No broker credentials, live connections, or order functionality are present.")
	return nil
}
