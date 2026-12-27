// tgcandles builds immutable, closed quote-snapshot candles from persisted
// PostgreSQL market events. It does not connect to a feed or place orders.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"trading-gate-offline-data-proof/internal/persistence"
)

func main() {
	if len(os.Args) < 2 || os.Args[1] != "build" {
		usage()
		os.Exit(2)
	}
	flags := flag.NewFlagSet("build", flag.ExitOnError)
	provider := flags.String("provider", "synthetic-stream", "persisted market-event provider")
	instrument := flags.String("instrument", "", "instrument symbol, for example INFY")
	interval := flags.String("interval", "1m", "target interval: 1m, 5m, or 15m")
	fromText := flags.String("from", "", "inclusive RFC3339 range start")
	toText := flags.String("to", "", "exclusive RFC3339 range end")
	asOfText := flags.String("as-of", "", "optional RFC3339 finalization watermark; defaults to current time")
	if err := flags.Parse(os.Args[2:]); err != nil {
		log.Fatal(err)
	}
	from, err := time.Parse(time.RFC3339Nano, *fromText)
	if err != nil {
		fatal(fmt.Errorf("--from must be RFC3339: %w", err))
	}
	to, err := time.Parse(time.RFC3339Nano, *toText)
	if err != nil {
		fatal(fmt.Errorf("--to must be RFC3339: %w", err))
	}
	var asOf time.Time
	if *asOfText != "" {
		asOf, err = time.Parse(time.RFC3339Nano, *asOfText)
		if err != nil {
			fatal(fmt.Errorf("--as-of must be RFC3339: %w", err))
		}
	}

	request, err := persistence.NormalizeQuoteCandleBuildRequest(persistence.QuoteCandleBuildRequest{
		Provider: *provider, Instrument: *instrument, Interval: *interval,
		From: from, To: to, AsOf: asOf,
	})
	if err != nil {
		fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := persistence.OpenFromEnvironment(ctx)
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
	report, err := repository.BuildQuoteCandles(ctx, request)
	if err != nil {
		encoded, _ := json.MarshalIndent(report, "", "  ")
		fmt.Fprintln(os.Stderr, string(encoded))
		fatal(err)
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fatal(err)
	}
	fmt.Println(string(encoded))
	fmt.Println("QUOTE SNAPSHOT AGGREGATION ONLY — volume unavailable; no external feed or order API was contacted.")
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgcandles build --provider synthetic-stream --instrument INFY --interval 1m --from 2026-12-27T18:27:00+05:30 --to 2026-12-27T18:28:00+05:30")
	fmt.Fprintln(os.Stderr, "Requires TRADING_GATE_DATABASE_URL and migration 000002. Builds closed, immutable quote-snapshot candles only.")
}

func fatal(err error) {
	log.Fatal(err)
}
