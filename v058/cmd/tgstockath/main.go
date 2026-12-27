// tgstockath is a paper-only diagnostic command for the stock ATH eligibility
// and previous-day-high breakout checks. It does not schedule 15:10 decisions
// and does not place or simulate broker orders.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/stockath"
)

func main() {
	instrument := flag.String("instrument", "RELIANCE", "instrument symbol present in all history CSV files")
	dailyPath := flag.String("daily", "testdata/stock_ath_daily.csv", "completed daily history CSV")
	weeklyPath := flag.String("weekly", "testdata/stock_ath_weekly.csv", "completed weekly history CSV")
	monthlyPath := flag.String("monthly", "testdata/stock_ath_monthly.csv", "completed monthly history CSV")
	price := flag.Float64("price", 106, "current price at the configured decision time")
	asOfText := flag.String("as-of", "2026-12-18T15:10:05+05:30", "decision snapshot time (RFC3339); history must contain only completed earlier periods")
	previousHigh := flag.Float64("previous-day-high", 105, "previous trading day's high")
	jsonPath := flag.String("json", "", "optional path for JSON diagnostic output")
	flag.Parse()

	asOf, err := time.Parse(time.RFC3339Nano, *asOfText)
	if err != nil {
		log.Fatalf("parse --as-of: %v", err)
	}
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		log.Fatalf("load exchange timezone: %v", err)
	}
	daily := readHistory(*dailyPath, *instrument, "daily")
	weekly := readHistory(*weeklyPath, *instrument, "weekly")
	monthly := readHistory(*monthlyPath, *instrument, "monthly")

	ath, err := stockath.Evaluate(*price, stockath.History{
		Instrument: *instrument,
		AsOf:       asOf,
		Location:   location,
		Daily:      daily,
		Weekly:     weekly,
		Monthly:    monthly,
	})
	if err != nil {
		log.Fatalf("evaluate ATH: %v", err)
	}
	entry, err := stockath.EvaluateEntry(ath, *previousHigh)
	if err != nil {
		log.Fatalf("evaluate breakout: %v", err)
	}

	fmt.Printf("Stock ATH diagnostic: %s\n", entry.Instrument)
	fmt.Printf("Current price: %.2f | Previous day's high: %.2f\n", entry.CurrentPrice, entry.PreviousDayHigh)
	printTimeframe(ath.Daily)
	printTimeframe(ath.Weekly)
	printTimeframe(ath.Monthly)
	fmt.Printf("ATH eligible on all timeframes: %t\n", entry.ATHEligible)
	fmt.Printf("Above previous day's high: %t\n", entry.AbovePreviousHigh)
	fmt.Printf("Entry candidate: %t\n", entry.Candidate)
	for _, reason := range entry.Reasons {
		fmt.Printf("- %s\n", reason)
	}
	fmt.Println("Note: diagnostic candidate only; no scheduler, order placement, or real-money execution is included.")

	if *jsonPath != "" {
		payload := struct {
			ATH   stockath.Result     `json:"ath"`
			Entry stockath.EntryCheck `json:"entry_check"`
		}{ATH: ath, Entry: entry}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			log.Fatalf("encode JSON: %v", err)
		}
		if dir := filepath.Dir(*jsonPath); dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				log.Fatalf("create output directory: %v", err)
			}
		}
		if err := os.WriteFile(*jsonPath, append(data, '\n'), 0600); err != nil {
			log.Fatalf("write JSON output: %v", err)
		}
		fmt.Printf("Wrote diagnostic JSON to %s\n", *jsonPath)
	}
}

func readHistory(path, instrument, label string) []marketdata.Candle {
	rows, report, err := marketdata.ReadCSV(path)
	if err != nil {
		log.Fatalf("read %s history: %v", label, err)
	}
	if len(report.Issues) > 0 {
		log.Fatalf("%s history has %d data-quality issue(s); refusing to continue", label, len(report.Issues))
	}
	if len(rows) == 0 {
		log.Fatalf("%s history is empty", label)
	}
	for _, row := range rows {
		if row.Instrument != instrument {
			log.Fatalf("%s history contains instrument %q; expected %q", label, row.Instrument, instrument)
		}
	}
	return rows
}

func printTimeframe(value stockath.TimeframeResult) {
	fmt.Printf("%-7s bars=%d historical_high=%.2f current=%.2f at_or_above=%t\n",
		value.Timeframe, value.BarsChecked, value.HistoricalHigh, value.CurrentPrice, value.AtOrAboveHistorical)
}
