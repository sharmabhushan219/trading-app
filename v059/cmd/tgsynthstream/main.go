// tgsynthstream persists deterministic synthetic quote events to PostgreSQL.
// It exercises the stream-to-storage path without contacting an external feed.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketstream/synthetic"
	"trading-gate-offline-data-proof/internal/persistence"
)

func main() {
	symbolsFlag := flag.String("symbols", "INFY,RELIANCE,TCS", "comma-separated synthetic instrument symbols")
	ticks := flag.Int("ticks", 5, "synthetic quotes per instrument")
	interval := flag.Duration("interval", 250*time.Millisecond, "delay between ticks; use 0 for immediate replay")
	flag.Parse()

	symbols := splitSymbols(*symbolsFlag)
	prices := map[string]float64{"INFY": 1500, "RELIANCE": 2900, "TCS": 4000}
	selected := make(map[string]float64, len(symbols))
	for _, symbol := range symbols {
		price, ok := prices[symbol]
		if !ok {
			log.Fatalf("no synthetic base fixture for %s", symbol)
		}
		selected[symbol] = price
	}
	provider, err := synthetic.New(synthetic.Config{Ticks: *ticks, Interval: *interval, BasePrices: selected, PriceStep: 0.25})
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := persistence.OpenFromEnvironment(ctx)
	if err != nil {
		log.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()
	repo, err := persistence.NewRepository(db)
	if err != nil {
		log.Fatal(err)
	}
	count := 0
	err = provider.Stream(ctx, symbols, func(q marketdata.Quote) error {
		if err := repo.SaveQuoteEvent(ctx, provider.Name(), q); err != nil {
			return err
		}
		count++
		fmt.Printf("SYNTHETIC | %s | %.4f | %s\n", q.Instrument, q.LastPrice, q.ExchangeTime.Format(time.RFC3339Nano))
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Persisted %d synthetic quote events. No external market feed or order API was contacted.\n", count)
}

func splitSymbols(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		part = strings.ToUpper(strings.TrimSpace(part))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
