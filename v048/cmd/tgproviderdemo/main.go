// tgproviderdemo demonstrates provider-neutral read-only data contracts with
// synthetic fixtures. It never authenticates with a broker or places orders.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketdata/fixtureprovider"
)

func main() {
	at := time.Date(2026, 12, 18, 9, 15, 0, 0, time.FixedZone("IST", 19800))
	bid, ask := 25999.5, 26000.5
	quote := marketdata.Quote{Instrument: "NIFTY50", LastPrice: 26000, Bid: &bid, Ask: &ask, ExchangeTime: at, ReceivedAt: at.Add(200 * time.Millisecond)}
	candle := marketdata.Candle{Instrument: "NIFTY50", Interval: "1m", Timestamp: at, Open: 25995, High: 26005, Low: 25990, Close: 26000, Volume: 1200}
	provider, err := fixtureprovider.New("synthetic-fixture", []marketdata.Quote{quote}, []marketdata.Candle{candle})
	if err != nil {
		log.Fatal(err)
	}

	q, err := provider.GetQuote(context.Background(), "NIFTY50")
	if err != nil {
		log.Fatal(err)
	}
	rows, err := provider.GetHistoricalCandles(context.Background(), marketdata.HistoricalRequest{Instrument: "NIFTY50", Interval: "1m", From: at, To: at.Add(time.Minute)})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Provider: %s (synthetic; read-only)\n", provider.Name())
	fmt.Printf("Quote: %s LTP=%.2f Bid=%.2f Ask=%.2f\n", q.Instrument, q.LastPrice, *q.Bid, *q.Ask)
	fmt.Printf("Quote fresh within 2s: %t\n", q.IsFresh(q.ReceivedAt, 2*time.Second))
	fmt.Printf("Historical candles returned: %d\n", len(rows))
	fmt.Println("No broker credentials, live connection, or order functionality is present.")
}
