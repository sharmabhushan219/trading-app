// tgsynthstream persists deterministic synthetic quotes through the same
// normalized market pipeline used by historical candle sources.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketpipe"
	marketpostgres "trading-gate-offline-data-proof/internal/marketpipe/postgres"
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
	sink, err := marketpostgres.New(repo)
	if err != nil {
		log.Fatal(err)
	}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		log.Fatal(err)
	}
	result, err := pipeline.CaptureQuoteStream(ctx, provider, symbols)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("MARKET PIPELINE | source=%s | mode=%s | read=%d | published=%d\n",
		result.Source, result.Mode, result.EventsRead, result.EventsPublished)
	fmt.Println("Synthetic data only. No external market feed, broker connection, or order API was contacted.")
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
