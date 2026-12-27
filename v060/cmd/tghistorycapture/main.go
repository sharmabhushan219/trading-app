// tghistorycapture imports an explicit offline CSV candle range through the
// unified market pipeline and atomically stores it in PostgreSQL.
// It does not connect to a broker, fetch external data, or place orders.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketdata/fixtureprovider"
	"trading-gate-offline-data-proof/internal/marketpipe"
	marketpostgres "trading-gate-offline-data-proof/internal/marketpipe/postgres"
	"trading-gate-offline-data-proof/internal/persistence"
)

type report struct {
	Provider  string                          `json:"provider"`
	Request   marketdata.HistoricalRequest    `json:"request"`
	CSVRows   int                             `json:"csv_valid_rows"`
	Pipeline  marketpipe.Result               `json:"pipeline"`
	Dataset   persistence.HistoricalDataset   `json:"dataset"`
	ImportRun persistence.HistoricalImportRun `json:"import_run"`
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
	checksum, err := fileSHA256(*input)
	if err != nil {
		return fmt.Errorf("hash source CSV: %w", err)
	}
	runKey, err := newRunKey()
	if err != nil {
		return fmt.Errorf("create import run key: %w", err)
	}
	sink, err := marketpostgres.New(repository)
	if err != nil {
		return err
	}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		return err
	}
	importRun, err := repository.StartHistoricalImport(ctx, persistence.HistoricalImportStart{
		RunKey: runKey, Provider: source.Name(), Instrument: request.Instrument,
		Interval: request.Interval, SourceFilename: filepath.Base(*input), SourceSHA256: checksum,
		RequestedFrom: request.From, RequestedTo: request.To, CSVValidRows: csvReport.ValidRows,
	})
	if err != nil {
		return err
	}
	result, err := pipeline.CaptureHistoricalCandles(ctx, source, request)
	if err != nil {
		status := persistence.HistoricalImportFailed
		if strings.Contains(strings.ToLower(err.Error()), "duplicat") || strings.Contains(strings.ToLower(err.Error()), "unique constraint") {
			status = persistence.HistoricalImportRejected
		}
		if auditErr := repository.FailHistoricalImport(ctx, importRun.RunKey, status, err.Error(), result.EventsRead, result.EventsPublished); auditErr != nil {
			return fmt.Errorf("%w (also failed to record import audit: %v)", err, auditErr)
		}
		return err
	}
	if result.FirstExchangeTime == nil || result.LastExchangeTime == nil {
		message := "pipeline completed without a published coverage range"
		if auditErr := repository.FailHistoricalImport(ctx, importRun.RunKey, persistence.HistoricalImportFailed, message, result.EventsRead, result.EventsPublished); auditErr != nil {
			return fmt.Errorf("%s (also failed to record import audit: %v)", message, auditErr)
		}
		return errors.New(message)
	}
	dataset, err := repository.CompleteHistoricalImport(ctx, importRun.RunKey, persistence.HistoricalImportCompletion{
		EventsRead: result.EventsRead, EventsPublished: result.EventsPublished,
		CoverageStart: *result.FirstExchangeTime, CoverageEnd: *result.LastExchangeTime,
	})
	if err != nil {
		if auditErr := repository.FailHistoricalImport(ctx, importRun.RunKey, persistence.HistoricalImportFailed, err.Error(), result.EventsRead, result.EventsPublished); auditErr != nil {
			return fmt.Errorf("candles were stored but dataset registration failed: %w (also failed to record import failure: %v)", err, auditErr)
		}
		return fmt.Errorf("candles were stored but dataset registration failed; inspect the import audit: %w", err)
	}
	completedRun, err := repository.GetHistoricalImportRun(ctx, importRun.RunKey)
	if err != nil {
		return fmt.Errorf("dataset was registered but import audit could not be reloaded: %w", err)
	}
	output := report{Provider: source.Name(), Request: request, CSVRows: csvReport.ValidRows, Pipeline: result, Dataset: dataset, ImportRun: completedRun}
	encoded, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Errorf("encode capture report: %w", err)
	}
	fmt.Println(string(encoded))
	fmt.Println("OFFLINE CSV CAPTURE ONLY — historical candles were stored through the unified pipeline; no external feed, broker connection, or order API was contacted.")
	return nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func newRunKey() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}
