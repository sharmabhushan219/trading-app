// tgstockdecision evaluates one deterministic, paper-only stock decision
// snapshot. It is not a wall-clock scheduler and does not access broker APIs.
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
	"trading-gate-offline-data-proof/internal/stockdecision"
)

func main() {
	instrument := flag.String("instrument", "RELIANCE", "stock instrument symbol")
	observedAt := flag.String("observed-at", "2026-12-18T15:10:05+05:30", "snapshot timestamp (RFC3339); must be during 15:10 IST minute")
	price := flag.Float64("price", 106, "live price observed during the 15:10 IST decision minute")
	previousHigh := flag.Float64("previous-day-high", 105, "previous trading day's high")
	previousLow := flag.Float64("previous-day-low", 99, "previous trading day's low")
	positionOpen := flag.Bool("position-open", false, "whether a paper stock position is already open")
	dailyPath := flag.String("daily", "testdata/stock_ath_daily.csv", "completed daily history CSV")
	weeklyPath := flag.String("weekly", "testdata/stock_ath_weekly.csv", "completed weekly history CSV")
	monthlyPath := flag.String("monthly", "testdata/stock_ath_monthly.csv", "completed monthly history CSV")
	jsonPath := flag.String("json", "", "optional path for JSON decision output")
	flag.Parse()

	ts, err := time.Parse(time.RFC3339, *observedAt)
	if err != nil {
		log.Fatalf("parse --observed-at: %v", err)
	}

	snapshot := stockdecision.Snapshot{
		ObservedAt: ts, Instrument: *instrument, CurrentPrice: *price,
		PreviousDayHigh: *previousHigh, PreviousDayLow: *previousLow,
		PositionOpen: *positionOpen,
	}
	if !*positionOpen {
		snapshot.ATHHistory = stockath.History{
			Instrument: *instrument,
			Daily:      readHistory(*dailyPath, *instrument, "daily"),
			Weekly:     readHistory(*weeklyPath, *instrument, "weekly"),
			Monthly:    readHistory(*monthlyPath, *instrument, "monthly"),
		}
	}

	decision, err := stockdecision.Evaluate(snapshot)
	if err != nil {
		log.Fatalf("evaluate stock decision: %v", err)
	}

	fmt.Printf("Stock decision diagnostic: %s\n", decision.Instrument)
	fmt.Printf("Observed at: %s\n", decision.ObservedAt.Format(time.RFC3339))
	fmt.Printf("Current price: %.2f | Previous day high: %.2f | Previous day low: %.2f\n",
		decision.CurrentPrice, decision.PreviousDayHigh, decision.PreviousDayLow)
	fmt.Printf("Position open: %t\n", decision.PositionOpen)
	fmt.Printf("Action: %s\n", decision.Action)
	fmt.Printf("Decision key: %s\n", decision.DecisionKey)
	for _, reason := range decision.Reasons {
		fmt.Printf("- %s\n", reason)
	}
	fmt.Println("Note: paper-only decision diagnostic; no scheduler, broker connection, or order placement is included.")

	if *jsonPath != "" {
		data, err := json.MarshalIndent(decision, "", "  ")
		if err != nil {
			log.Fatalf("encode JSON: %v", err)
		}
		if dir := filepath.Dir(*jsonPath); dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				log.Fatalf("create output directory: %v", err)
			}
		}
		if err := os.WriteFile(*jsonPath, append(data, '\n'), 0600); err != nil {
			log.Fatalf("write JSON: %v", err)
		}
		fmt.Printf("Wrote decision JSON to %s\n", *jsonPath)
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
