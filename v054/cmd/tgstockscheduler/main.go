// tgstockscheduler is a paper-only scheduler-core diagnostic. It runs one
// deterministic 15:10 IST evaluation using a synthetic snapshot and a local
// JSONL decision ledger. It does not wait for wall-clock time or connect to a
// broker; production adapters are intentionally not included in this milestone.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/stockath"
	"trading-gate-offline-data-proof/internal/stockdecision"
	"trading-gate-offline-data-proof/internal/stockscheduler"
)

type demoProvider struct {
	instrument string
	price      float64
	prevHigh   float64
	prevLow    float64
	position   bool
	history    stockath.History
}

func (p demoProvider) Snapshot(ctx context.Context, instrument string, at time.Time) (stockdecision.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return stockdecision.Snapshot{}, err
	}
	if instrument != p.instrument {
		return stockdecision.Snapshot{}, fmt.Errorf("no demo snapshot configured for %s", instrument)
	}
	return stockdecision.Snapshot{
		ObservedAt: at, Instrument: instrument, CurrentPrice: p.price,
		PreviousDayHigh: p.prevHigh, PreviousDayLow: p.prevLow,
		PositionOpen: p.position, ATHHistory: p.history,
	}, nil
}

func main() {
	instrument := flag.String("instrument", "RELIANCE", "instrument symbol")
	observedAt := flag.String("observed-at", "2026-12-18T15:10:05+05:30", "synthetic observation timestamp (RFC3339; must be during 15:10 IST minute)")
	price := flag.Float64("price", 106, "synthetic observed live price")
	previousHigh := flag.Float64("previous-day-high", 105, "previous trading day's high")
	previousLow := flag.Float64("previous-day-low", 99, "previous trading day's low")
	positionOpen := flag.Bool("position-open", false, "whether the paper position is already open")
	dailyPath := flag.String("daily", "testdata/stock_ath_daily.csv", "completed daily history CSV")
	weeklyPath := flag.String("weekly", "testdata/stock_ath_weekly.csv", "completed weekly history CSV")
	monthlyPath := flag.String("monthly", "testdata/stock_ath_monthly.csv", "completed monthly history CSV")
	ledgerPath := flag.String("ledger", "output/stock-decisions.jsonl", "persistent local JSONL decision ledger")
	flag.Parse()

	at, err := time.Parse(time.RFC3339, *observedAt)
	if err != nil {
		log.Fatalf("parse --observed-at: %v", err)
	}
	if at.IsZero() {
		log.Fatal("observed-at is required")
	}

	var history stockath.History
	if !*positionOpen {
		history = stockath.History{
			Instrument: *instrument,
			Daily:      readHistory(*dailyPath, *instrument, "daily"),
			Weekly:     readHistory(*weeklyPath, *instrument, "weekly"),
			Monthly:    readHistory(*monthlyPath, *instrument, "monthly"),
		}
	}
	provider := demoProvider{instrument: *instrument, price: *price, prevHigh: *previousHigh, prevLow: *previousLow, position: *positionOpen, history: history}
	store, err := stockscheduler.OpenJSONLStore(*ledgerPath)
	if err != nil {
		log.Fatalf("open decision ledger: %v", err)
	}

	// This calendar is intentionally synthetic and always returns true. It is
	// suitable only for demonstrating scheduler behaviour; production must use
	// an authoritative exchange calendar.
	runner, err := stockscheduler.NewRunner([]string{*instrument}, provider, stockscheduler.AlwaysTradingDay{}, store)
	if err != nil {
		log.Fatalf("create scheduler: %v", err)
	}
	result, err := runner.RunAt(context.Background(), at)
	if err != nil {
		log.Fatalf("run scheduler: %v", err)
	}

	fmt.Println("Stock scheduler diagnostic: PAPER-ONLY / SYNTHETIC INPUT")
	fmt.Printf("Observed at: %s\n", result.ObservedAt.Format(time.RFC3339))
	fmt.Println("Calendar: synthetic always-trading-day calendar (demo only)")
	for _, item := range result.Results {
		fmt.Printf("Instrument: %s | Status: %s\n", item.Instrument, item.Status)
		if item.Error != "" {
			fmt.Printf("Error: %s\n", item.Error)
		}
		if item.Decision != nil {
			fmt.Printf("Action: %s\n", item.Decision.Action)
			for _, reason := range item.Decision.Reasons {
				fmt.Printf("- %s\n", reason)
			}
		}
	}
	fmt.Printf("Decision ledger: %s\n", *ledgerPath)
	fmt.Println("No live feed, wall-clock waiting, broker authentication, or order placement is included.")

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
