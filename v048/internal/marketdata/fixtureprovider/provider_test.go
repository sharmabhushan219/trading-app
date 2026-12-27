package fixtureprovider

import (
	"context"
	"errors"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func TestProviderQuoteAndHistoricalRange(t *testing.T) {
	ts := time.Date(2026, 12, 18, 9, 15, 0, 0, time.FixedZone("IST", 19800))
	bid, ask := 99.5, 100.5
	quote := marketdata.Quote{Instrument: "NIFTY50", LastPrice: 100, Bid: &bid, Ask: &ask, ExchangeTime: ts, ReceivedAt: ts.Add(time.Second)}
	candles := []marketdata.Candle{
		{Instrument: "NIFTY50", Interval: "1m", Timestamp: ts, Open: 99, High: 101, Low: 98, Close: 100, Volume: 10},
		{Instrument: "NIFTY50", Interval: "1m", Timestamp: ts.Add(time.Minute), Open: 100, High: 102, Low: 99, Close: 101, Volume: 12},
		{Instrument: "NIFTY50", Interval: "5m", Timestamp: ts, Open: 99, High: 102, Low: 98, Close: 101, Volume: 22},
	}
	p, err := New("fixture", []marketdata.Quote{quote}, candles)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.GetQuote(context.Background(), " nifty50 ")
	if err != nil {
		t.Fatal(err)
	}
	if got.LastPrice != 100 {
		t.Fatalf("last price = %v", got.LastPrice)
	}
	req := marketdata.HistoricalRequest{Instrument: "NIFTY50", Interval: "1m", From: ts, To: ts.Add(time.Minute)}
	rows, err := p.GetHistoricalCandles(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows; want 1", len(rows))
	}
}

func TestProviderRejectsInvalidFixtureAndMissingQuote(t *testing.T) {
	_, err := New("fixture", []marketdata.Quote{{Instrument: "X", LastPrice: 0, ExchangeTime: time.Now(), ReceivedAt: time.Now()}}, nil)
	if err == nil {
		t.Fatal("expected invalid quote to be rejected")
	}
	p, err := New("fixture", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.GetQuote(context.Background(), "MISSING")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v; want ErrNotFound", err)
	}
}

func TestProviderHonorsCanceledContext(t *testing.T) {
	p, err := New("fixture", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = p.GetQuote(ctx, "NIFTY50")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v; want context.Canceled", err)
	}
}
