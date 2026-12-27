package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/instrumentreplay"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
	"trading-gate-offline-data-proof/internal/simulation"
)

func main() {
	masterPath := flag.String("master", "testdata/instrument_master.csv", "normalized instrument-master CSV")
	provider := flag.String("provider", "fixture", "provider namespace from normalized instrument master")
	inputPath := flag.String("input", "testdata/complete_intraday_candles.csv", "historical candle CSV")
	dateText := flag.String("date", "2026-12-18", "exchange session date (YYYY-MM-DD)")
	windowStart := flag.String("from", "09:15", "inclusive candle-start boundary (Asia/Kolkata HH:MM)")
	windowEnd := flag.String("to", "09:45", "exclusive session boundary (Asia/Kolkata HH:MM)")
	timestampConvention := flag.String("timestamp-convention", "start", "source candle timestamp convention: start or end")
	seriesText := flag.String("series", "NIFTY50:15m,SYNTH_NIFTY_20261222_26000_CE:1m,SYNTH_NIFTY_20261222_26000_PE:5m", "required series as SYMBOL:INTERVAL comma-separated")
	reportPath := flag.String("report-json", "output/simulation-report.json", "combined audit and replay JSON report")
	holidaysText := flag.String("holidays", "", "optional comma-separated exchange holidays (YYYY-MM-DD)")
	causal := flag.Bool("causal", false, "replay candles by availability time and deliver same-time batches")
	calendarPath := flag.String("calendar", "", "optional offline session-calendar JSON for session-aware causal availability")
	flag.Parse()

	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		fatal("load Asia/Kolkata timezone: %v", err)
	}
	date, err := time.ParseInLocation("2006-01-02", *dateText, location)
	if err != nil {
		fatal("parse --date: %v", err)
	}
	series, err := parseSeries(*seriesText)
	if err != nil {
		fatal("parse --series: %v", err)
	}
	holidays, err := parseHolidays(*holidaysText)
	if err != nil {
		fatal("parse --holidays: %v", err)
	}

	master, err := instruments.LoadCSV(*masterPath, location)
	if err != nil {
		fatal("load instrument master: %v", err)
	}
	candles, sourceReport, err := marketdata.ReadCSVWithOptions(*inputPath, marketdata.CSVReadOptions{Location: location, TimestampConvention: marketdata.TimestampConvention(*timestampConvention)})
	if err != nil {
		fatal("read candle dataset: %v", err)
	}

	config := simulation.Config{
		Provider:     *provider,
		Master:       master,
		Candles:      candles,
		SourceReport: sourceReport,
		Audit: datasetaudit.Config{
			Provider:       *provider,
			SessionDate:    date,
			WindowStart:    *windowStart,
			WindowEnd:      *windowEnd,
			Location:       location,
			ExpectedSeries: series,
			Holidays:       holidays,
		},
	}
	var result simulation.Result
	var runErr error
	if *causal {
		var resolver replay.AvailabilityResolver = replay.FixedIntradayAvailabilityResolver{}
		if strings.TrimSpace(*calendarPath) != "" {
			calendar, loadErr := sessioncalendar.LoadJSON(*calendarPath)
			if loadErr != nil {
				fatal("load session calendar: %v", loadErr)
			}
			resolver = sessioncalendar.SessionAwareAvailabilityResolver{Calendar: calendar}
			fmt.Printf("Session-aware calendar: %s (%s), coverage %s through %s\n", calendar.Exchange, calendar.Timezone, calendar.CoverageStart.Format("2006-01-02"), calendar.CoverageEnd.Format("2006-01-02"))
		}
		result, runErr = simulation.RunCausal(context.Background(), config, resolver, func(_ context.Context, batch replay.EventBatch) error {
			fmt.Printf("BATCH %03d available_at=%s events=%d\n", batch.Sequence, batch.AvailableAt.Format(time.RFC3339), len(batch.Events))
			for _, event := range batch.Events {
				fmt.Printf("  event=%03d start=%s %-38s %-6s %-4s O=%.2f H=%.2f L=%.2f C=%.2f V=%.0f\n",
					event.Sequence, event.Timestamp.Format(time.RFC3339), event.Instrument.TradingSymbol,
					event.Instrument.Type, event.Candle.Interval,
					event.Candle.Open, event.Candle.High, event.Candle.Low, event.Candle.Close, event.Candle.Volume)
			}
			return nil
		})
	} else {
		result, runErr = simulation.Run(context.Background(), config, func(_ context.Context, event instrumentreplay.Event) error {
			fmt.Printf("%04d  %s  %-38s %-6s %-4s O=%.2f H=%.2f L=%.2f C=%.2f V=%.0f\n",
				event.Sequence,
				event.Timestamp.Format(time.RFC3339),
				event.Instrument.TradingSymbol,
				event.Instrument.Type,
				event.Candle.Interval,
				event.Candle.Open, event.Candle.High, event.Candle.Low, event.Candle.Close, event.Candle.Volume)
			return nil
		})
	}

	fmt.Printf("Simulation pipeline status: %s\n", result.Status)
	fmt.Printf("Dataset audit: %s | Valid candles: %d | Missing bars: %d | Errors: %d | Warnings: %d\n",
		result.Audit.Status, result.Audit.ValidCandles, result.Audit.MissingBarsTotal, result.Audit.ErrorCount, result.Audit.WarningCount)
	if result.CausalReplay != nil {
		fmt.Printf("Causal replay: %d events in %d availability batches | first=%s | last=%s\n",
			result.CausalReplay.EventCount, result.CausalReplay.BatchCount,
			result.CausalReplay.FirstAvailableAt.Format(time.RFC3339),
			result.CausalReplay.LastAvailableAt.Format(time.RFC3339))
	} else if result.Replay != nil {
		fmt.Printf("Replay: %d events | Instruments: %s | Intervals: %s\n",
			result.Replay.EventCount, strings.Join(result.Replay.Instruments, ","), strings.Join(result.Replay.Intervals, ","))
	} else {
		fmt.Println("Replay not started because dataset did not pass the integrity gate.")
	}

	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fatal("encode result: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(*reportPath), 0755); err != nil {
		fatal("create report directory: %v", err)
	}
	if err := os.WriteFile(*reportPath, append(encoded, '\n'), 0644); err != nil {
		fatal("write report: %v", err)
	}
	fmt.Printf("Wrote combined report: %s\n", *reportPath)
	fmt.Println("Offline educational simulation only: synthetic fixtures; no broker, live feed, or order functionality.")
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "simulation stopped: %v\n", runErr)
		if result.Audit.Status == "INCOMPLETE" {
			os.Exit(2)
		}
		os.Exit(1)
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
	fmt.Fprintf(os.Stderr, "error: "+format+"\\n", args...)
	os.Exit(1)
}
