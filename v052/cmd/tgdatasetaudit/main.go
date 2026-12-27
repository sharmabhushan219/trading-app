package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func main() {
	masterPath := flag.String("master", "testdata/instrument_master.csv", "normalized instrument-master CSV")
	provider := flag.String("provider", "fixture", "provider namespace in normalized master")
	inputPath := flag.String("input", "testdata/instrument_replay_candles.csv", "historical candle CSV")
	dateText := flag.String("date", "2026-12-18", "exchange session date (YYYY-MM-DD)")
	windowStart := flag.String("from", "09:15", "audit window start, inclusive (Asia/Kolkata HH:MM)")
	windowEnd := flag.String("to", "09:45", "audit window end, exclusive (Asia/Kolkata HH:MM)")
	convention := flag.String("timestamp-convention", "start", "source candle timestamp convention: start or end")
	seriesText := flag.String("series", "NIFTY50:15m,SYNTH_NIFTY_20261222_26000_CE:1m,SYNTH_NIFTY_20261222_26000_PE:5m", "required series as SYMBOL:INTERVAL comma-separated")
	holidayText := flag.String("holidays", "", "optional comma-separated exchange holiday dates (YYYY-MM-DD)")
	jsonPath := flag.String("json", "output/dataset-audit-report.json", "JSON report output path")
	failIncomplete := flag.Bool("fail-on-incomplete", false, "return exit code 2 when expected candles are missing")
	flag.Parse()

	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		fatal("load exchange timezone: %v", err)
	}
	date, err := time.ParseInLocation("2006-01-02", *dateText, location)
	if err != nil {
		fatal("parse --date: %v", err)
	}
	series, err := parseSeries(*seriesText)
	if err != nil {
		fatal("parse --series: %v", err)
	}
	holidays, err := parseHolidays(*holidayText)
	if err != nil {
		fatal("parse --holidays: %v", err)
	}

	master, err := instruments.LoadCSV(*masterPath, location)
	if err != nil {
		fatal("load normalized instrument master: %v", err)
	}
	candles, sourceReport, err := marketdata.ReadCSVWithOptions(*inputPath, marketdata.CSVReadOptions{Location: location, TimestampConvention: marketdata.TimestampConvention(*convention)})
	if err != nil {
		fatal("read candle CSV: %v", err)
	}

	report, err := datasetaudit.Audit(master, *provider, candles, sourceReport, datasetaudit.Config{
		Provider:       *provider,
		SessionDate:    date,
		WindowStart:    *windowStart,
		WindowEnd:      *windowEnd,
		Location:       location,
		ExpectedSeries: series,
		Holidays:       holidays,
	})
	if err != nil {
		fatal("audit dataset: %v", err)
	}

	fmt.Printf("Dataset integrity audit: %s\n", report.Status)
	fmt.Printf("Provider: %s | Session: %s | Window: [%s, %s) Asia/Kolkata\n", report.Provider, report.SessionDate, *windowStart, *windowEnd)
	fmt.Printf("Source rows: %d | Valid candles: %d | Required series: %d\n\n", report.InputRows, report.ValidCandles, report.ExpectedSeries)
	for _, item := range report.Series {
		fmt.Printf("%-38s %-4s type=%-6s actual=%-3d expected=%-3d missing=%-3d coverage=%6.2f%%\n",
			item.Instrument, item.Interval, item.InstrumentType, item.ActualBars, item.ExpectedBars, item.MissingBars, item.CoveragePercent)
	}
	fmt.Printf("\nMissing bars: %d | Errors: %d | Warnings: %d\n", report.MissingBarsTotal, report.ErrorCount, report.WarningCount)
	for _, finding := range report.Findings {
		fmt.Printf("[%s] %s", finding.Severity, finding.Code)
		if finding.Instrument != "" {
			fmt.Printf(" (%s %s)", finding.Instrument, finding.Interval)
		}
		fmt.Printf(": %s\n", finding.Message)
	}

	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fatal("encode report: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(*jsonPath), 0755); err != nil {
		fatal("create report directory: %v", err)
	}
	if err := os.WriteFile(*jsonPath, append(encoded, '\n'), 0644); err != nil {
		fatal("write report: %v", err)
	}
	fmt.Printf("\nWrote JSON report: %s\n", *jsonPath)
	fmt.Println("Offline audit only: no broker connections, accounts, live feeds, or order functionality.")

	if report.Status == "FAIL" {
		os.Exit(1)
	}
	if *failIncomplete && report.Status == "INCOMPLETE" {
		os.Exit(2)
	}
}

func parseSeries(value string) ([]datasetaudit.SeriesKey, error) {
	parts := strings.Split(value, ",")
	out := make([]datasetaudit.SeriesKey, 0, len(parts))
	for _, part := range parts {
		pair := strings.Split(strings.TrimSpace(part), ":")
		if len(pair) != 2 || strings.TrimSpace(pair[0]) == "" || strings.TrimSpace(pair[1]) == "" {
			return nil, fmt.Errorf("invalid series %q; expected SYMBOL:INTERVAL", part)
		}
		out = append(out, datasetaudit.SeriesKey{Instrument: strings.TrimSpace(pair[0]), Interval: strings.TrimSpace(pair[1])})
	}
	return out, nil
}

func parseHolidays(value string) (map[string]string, error) {
	out := make(map[string]string)
	if strings.TrimSpace(value) == "" {
		return out, nil
	}
	for _, raw := range strings.Split(value, ",") {
		date := strings.TrimSpace(raw)
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return nil, fmt.Errorf("invalid holiday date %q: %w", date, err)
		}
		out[date] = "supplied by command line"
	}
	return out, nil
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
