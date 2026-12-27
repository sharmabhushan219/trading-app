// tghistorycapture imports an explicit offline CSV candle range through the
// unified market pipeline and atomically stores it in PostgreSQL.
// It does not connect to a broker, fetch external data, or place orders.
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
	"trading-gate-offline-data-proof/internal/marketpipe"
	marketpostgres "trading-gate-offline-data-proof/internal/marketpipe/postgres"
	"trading-gate-offline-data-proof/internal/persistence"
)

type report struct {
	Provider string                       `json:"provider"`
	Request  marketdata.HistoricalRequest `json:"request"`
	CSVRows  int                          `json:"csv_valid_rows"`
	Pipeline marketpipe.Result            `json:"pipeline"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "historical capture failed:", err)
		os.Exit(1)
	}
}

func run() error {
	fs := flag.NewFlagSet("tghistorycapture", flag.ContinueOnError)
	input := fs.String("input", "testdata/sample_candles.csv", "offline CSV candle source")
	providerName := fs.String("provider", "offline-csv-fixture", "provider label stored with imported candles (max 32 characters)")
	instrument := fs.String("instrument", "", "instrument symbol to capture")
	interval := fs.String("interval", "", "candle interval to capture")
	fromText := fs.String("from", "", "inclusive RFC3339 start timestamp")
	toText := fs.String("to", "", "exclusive RFC3339 end timestamp")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if strings.TrimSpace(*input) == "" || strings.TrimSpace(*providerName) == "" || strings.TrimSpace(*instrument) == "" || strings.TrimSpace(*interval) == "" || strings.TrimSpace(*fromText) == "" || strings.TrimSpace(*toText) == "" {
		return errors.New("--input, --provider, --instrument, --interval, --from, and --to are required")
	}

	from, err := time.Parse(time.RFC3339Nano, *fromText)
	if err != nil {
		return fmt.Errorf("parse --from as RFC3339: %w", err)
	}
	to, err := time.Parse(time.RFC3339Nano, *toText)
	if err != nil {
		return fmt.Errorf("parse --to as RFC3339: %w", err)
	}
	request := marketdata.HistoricalRequest{Instrument: *instrument, Interval: *interval, From: from, To: to}
	if err := request.Validate(); err != nil {
		return fmt.Errorf("invalid historical request: %w", err)
	}
	if len(strings.TrimSpace(*providerName)) > 32 {
		return errors.New("--provider must be at most 32 characters")
	}

	candles, csvReport, err := marketdata.ReadCSV(*input)
	if err != nil {
		return err
	}
	if len(csvReport.Issues) != 0 {
		return fmt.Errorf("CSV contains %d quality issue(s); review the file before capture", len(csvReport.Issues))
	}
	source, err := fixtureprovider.New(*providerName, nil, candles)
	if err != nil {
		return fmt.Errorf("create offline CSV source: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := persistence.OpenFromEnvironment(ctx)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get PostgreSQL connection pool: %w", err)
	}
	defer sqlDB.Close()

	repository, err := persistence.NewRepository(db)
	if err != nil {
		return err
	}
	sink, err := marketpostgres.New(repository)
	if err != nil {
		return err
	}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		return err
	}
	result, err := pipeline.CaptureHistoricalCandles(ctx, source, request)
	if err != nil {
		return err
	}

	output := report{Provider: source.Name(), Request: request, CSVRows: csvReport.ValidRows, Pipeline: result}
	encoded, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Errorf("encode capture report: %w", err)
	}
	fmt.Println(string(encoded))
	fmt.Println("OFFLINE CSV CAPTURE ONLY — historical candles were stored through the unified pipeline; no external feed, broker connection, or order API was contacted.")
	return nil
}
