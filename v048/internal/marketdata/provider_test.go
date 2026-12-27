package marketdata

import (
	"testing"
	"time"
)

func TestQuoteValidationAndFreshness(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 10, 0, 0, time.FixedZone("IST", 19800))
	q := Quote{Instrument: "NIFTY50", LastPrice: 26000, ExchangeTime: now.Add(-time.Second), ReceivedAt: now}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	if !q.IsFresh(now, 2*time.Second) {
		t.Fatal("expected quote to be fresh")
	}
	if q.IsFresh(now, 500*time.Millisecond) {
		t.Fatal("expected quote to be stale")
	}
	if q.IsFresh(now.Add(-2*time.Second), time.Second) {
		t.Fatal("future-dated quote must not be fresh")
	}
	futureReceipt := q
	futureReceipt.ReceivedAt = now.Add(time.Second)
	if futureReceipt.IsFresh(now, 2*time.Second) {
		t.Fatal("future-dated local receipt time must not be fresh")
	}
	oldReceipt := q
	oldReceipt.ReceivedAt = now.Add(-3 * time.Second)
	if oldReceipt.IsFresh(now, 2*time.Second) {
		t.Fatal("stale local receipt time must not be fresh")
	}
}

func TestQuoteRejectsCrossedBook(t *testing.T) {
	bid, ask := 101.0, 100.0
	q := Quote{Instrument: "NIFTY-OPT", LastPrice: 100, Bid: &bid, Ask: &ask, ExchangeTime: time.Now(), ReceivedAt: time.Now()}
	if err := q.Validate(); err == nil {
		t.Fatal("expected crossed bid/ask to be rejected")
	}
}

func TestHistoricalRequestRequiresHalfOpenRange(t *testing.T) {
	from := time.Date(2026, 12, 18, 9, 15, 0, 0, time.FixedZone("IST", 19800))
	req := HistoricalRequest{Instrument: "NIFTY50", Interval: "15m", From: from, To: from.Add(15 * time.Minute)}
	if err := req.Validate(); err != nil {
		t.Fatal(err)
	}
	req.To = req.From
	if err := req.Validate(); err == nil {
		t.Fatal("expected empty range to be rejected")
	}
}
