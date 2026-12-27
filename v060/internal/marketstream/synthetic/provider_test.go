package synthetic

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func TestProviderEmitsNormalizedQuotesDeterministically(t *testing.T) {
	baseTime := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	provider, err := New(Config{Ticks: 3, BasePrices: map[string]float64{"INFY": 100}, PriceStep: 0.5, Clock: func() time.Time { return baseTime }})
	if err != nil {
		t.Fatal(err)
	}
	var prices []float64
	err = provider.Stream(context.Background(), []string{"infy"}, func(q marketdata.Quote) error {
		prices = append(prices, q.LastPrice)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) != 3 || prices[0] != 100 || prices[1] != 100.5 || prices[2] != 101 {
		t.Fatalf("unexpected prices: %v", prices)
	}
}

func TestProviderStopsWhenContextIsCancelled(t *testing.T) {
	provider, err := New(Config{Ticks: 5, Interval: time.Hour, BasePrices: map[string]float64{"INFY": 100}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = provider.Stream(ctx, []string{"INFY"}, func(_ marketdata.Quote) error { return nil })
	if err == nil {
		t.Fatal("expected cancellation error")
	}
}

func TestProviderRejectsUnknownInstrument(t *testing.T) {
	provider, err := New(Config{Ticks: 1, BasePrices: map[string]float64{"INFY": 100}})
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.Stream(context.Background(), []string{"TCS"}, func(_ marketdata.Quote) error { return nil }); err == nil {
		t.Fatal("expected unknown instrument error")
	}
}

func TestProviderRejectsNonFiniteConfiguration(t *testing.T) {
	if _, err := New(Config{Ticks: 1, BasePrices: map[string]float64{"INFY": math.NaN()}}); err == nil {
		t.Fatal("expected NaN base price to be rejected")
	}
	if _, err := New(Config{Ticks: 1, BasePrices: map[string]float64{"INFY": 100}, PriceStep: math.Inf(1)}); err == nil {
		t.Fatal("expected infinite price step to be rejected")
	}
}

func TestProviderRejectsDuplicateRequestedSymbols(t *testing.T) {
	provider, err := New(Config{Ticks: 1, BasePrices: map[string]float64{"INFY": 100}})
	if err != nil {
		t.Fatal(err)
	}
	err = provider.Stream(context.Background(), []string{"INFY", " infy "}, func(_ marketdata.Quote) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate symbol error, got %v", err)
	}
}

func TestProviderRejectsNilContext(t *testing.T) {
	provider, err := New(Config{Ticks: 1, BasePrices: map[string]float64{"INFY": 100}})
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.Stream(nil, []string{"INFY"}, func(_ marketdata.Quote) error { return nil }); err == nil {
		t.Fatal("expected nil context to be rejected")
	}
}

func TestProviderPropagatesCallbackFailure(t *testing.T) {
	provider, err := New(Config{Ticks: 1, BasePrices: map[string]float64{"INFY": 100}})
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("test callback failure")
	err = provider.Stream(context.Background(), []string{"INFY"}, func(_ marketdata.Quote) error { return want })
	if err == nil || !errors.Is(err, want) {
		t.Fatalf("expected wrapped callback failure, got %v", err)
	}
}
