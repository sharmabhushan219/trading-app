// tgstockresearch creates an explainable offline stock-research report.
// It reads local completed-candle CSV files and performs no network or order actions.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/stockath"
	"trading-gate-offline-data-proof/internal/stockdecision"
	"trading-gate-offline-data-proof/internal/stockresearch"
)

func main() {
	instrument := flag.String("instrument", "RELIANCE", "instrument symbol (single-instrument mode)")
	batchInput := flag.String("batch-input", "", "optional JSON file containing an array of stockdecision snapshots for multi-stock research")
	dailyPath := flag.String("daily", "testdata/stock_ath_daily.csv", "completed daily history CSV")
	weeklyPath := flag.String("weekly", "testdata/stock_ath_weekly.csv", "completed weekly history CSV")
	monthlyPath := flag.String("monthly", "testdata/stock_ath_monthly.csv", "completed monthly history CSV")
	observedAt := flag.String("observed-at", "2026-12-18T15:10:05+05:30", "decision snapshot timestamp; must be in 15:10 IST minute")
	price := flag.Float64("price", 106, "decision snapshot price")
	previousHigh := flag.Float64("previous-day-high", 105, "previous completed trading day's high")
	previousLow := flag.Float64("previous-day-low", 99, "previous completed trading day's low")
	positionOpen := flag.Bool("position-open", false, "whether a paper position is already open")
	output := flag.String("output", "output/research/stock-report.json", "JSON report output")
	flag.Parse()

	if strings.TrimSpace(*batchInput) != "" {
		buildBatch(*batchInput, *output)
		return
	}

	ts, err := time.Parse(time.RFC3339Nano, *observedAt)
	if err != nil {
		log.Fatalf("parse --observed-at: %v", err)
	}
	daily := readBars(*dailyPath, *instrument, "1d")
	weekly := readBars(*weeklyPath, *instrument, "1w")
	monthly := readBars(*monthlyPath, *instrument, "1mo")
	snapshot := stockdecision.Snapshot{
		ObservedAt: ts, Instrument: *instrument, CurrentPrice: *price,
		PreviousDayHigh: *previousHigh, PreviousDayLow: *previousLow,
		PositionOpen: *positionOpen,
		ATHHistory:   stockath.History{Instrument: *instrument, Daily: daily, Weekly: weekly, Monthly: monthly},
	}
	report, err := stockresearch.Evaluate(stockresearch.Input{Snapshot: snapshot})
	if err != nil {
		log.Fatalf("build research report: %v", err)
	}
	if dir := filepath.Dir(*output); dir != "." {
		if err := os.MkdirAll(dir, 0750); err != nil {
			log.Fatalf("create output directory: %v", err)
		}
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatalf("encode report: %v", err)
	}
	if err := os.WriteFile(*output, append(data, '\n'), 0600); err != nil {
		log.Fatalf("write report: %v", err)
	}
	fmt.Printf("Stock research: BUILT | %s | action=%s | ATH scope=%s | strict_eligible=%t\n",
		report.Instrument, report.DecisionAction, report.ATHScope, report.StrictStrategyEligible)
	fmt.Printf("Daily high %.2f (%d bars) | Weekly high %.2f (%d bars) | Monthly high %.2f (%d bars)\n",
		report.Daily.HistoricalHigh, report.Daily.BarsChecked, report.Weekly.HistoricalHigh, report.Weekly.BarsChecked, report.Monthly.HistoricalHigh, report.Monthly.BarsChecked)
	fmt.Printf("Report: %s\n", *output)
	fmt.Println("OFFLINE HISTORICAL RESEARCH ONLY — no broker connection, credentials, or orders.")
}

func readBars(path, symbol, interval string) []marketdata.Candle {
	rows, quality, err := marketdata.ReadCSV(path)
	if err != nil {
		log.Fatalf("read %s: %v", path, err)
	}
	if len(quality.Issues) > 0 {
		log.Fatalf("%s has %d quality issue(s)", path, len(quality.Issues))
	}
	out := make([]marketdata.Candle, 0)
	for _, row := range rows {
		if strings.EqualFold(strings.TrimSpace(row.Instrument), strings.TrimSpace(symbol)) {
			if !strings.EqualFold(strings.TrimSpace(row.Interval), interval) {
				log.Fatalf("%s contains unexpected interval %q", path, row.Interval)
			}
			out = append(out, row)
		}
	}
	if len(out) == 0 {
		log.Fatalf("%s contains no %s bars for %s", path, interval, symbol)
	}
	return out
}

// buildBatch reads caller-supplied 15:10 snapshots and their completed
// historical bars. The JSON input is local and contains no account credentials.
func buildBatch(inputPath, outputPath string) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		log.Fatalf("read batch input: %v", err)
	}
	var snapshots []stockdecision.Snapshot
	if err := json.Unmarshal(data, &snapshots); err != nil {
		log.Fatalf("decode batch snapshots: %v", err)
	}
	inputs := make([]stockresearch.Input, 0, len(snapshots))
	for _, snapshot := range snapshots {
		inputs = append(inputs, stockresearch.Input{Snapshot: snapshot})
	}
	report := stockresearch.EvaluateMany(inputs)
	if dir := filepath.Dir(outputPath); dir != "." {
		if err := os.MkdirAll(dir, 0750); err != nil {
			log.Fatalf("create output directory: %v", err)
		}
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatalf("encode batch report: %v", err)
	}
	if err := os.WriteFile(outputPath, append(encoded, '\n'), 0600); err != nil {
		log.Fatalf("write batch report: %v", err)
	}
	fmt.Printf("Multi-stock research: BUILT | instruments=%d | reports=%d | errors=%d\n", report.ItemCount, report.BuiltCount, report.ErrorCount)
	fmt.Printf("Ordering: %s\n", report.Ordering)
	fmt.Printf("Report: %s\n", outputPath)
	fmt.Println("OFFLINE HISTORICAL RESEARCH ONLY — no broker connection, credentials, or orders.")
}
