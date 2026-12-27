package paperanalytics

import (
	"testing"
	"time"
)

func TestCalculateDrawdownAndReturns(t *testing.T) {
	points := []EquityPoint{
		{Timestamp: time.Unix(1, 0), EquityPaise: 11000, CashPaise: 11000},
		{Timestamp: time.Unix(2, 0), EquityPaise: 9000, CashPaise: 9000},
		{Timestamp: time.Unix(3, 0), EquityPaise: 10500, CashPaise: 10500},
	}
	result := Calculate(10000, 10500, 2, points)
	if result.NetProfitPaise != 500 {
		t.Fatalf("net profit=%d, want 500", result.NetProfitPaise)
	}
	if result.TotalReturnPercent != 5 {
		t.Fatalf("return=%f, want 5", result.TotalReturnPercent)
	}
	if result.MaxDrawdownPercent != 18.18 {
		t.Fatalf("max drawdown=%f, want 18.18", result.MaxDrawdownPercent)
	}
	if len(result.Points) != 3 || result.Points[1].DrawdownPercent != 18.18 {
		t.Fatalf("unexpected equity curve: %+v", result.Points)
	}
	if result.MetricBasis == "" || result.PerObservationVolatilityPercent <= 0 {
		t.Fatalf("expected explicitly per-observation metrics: %+v", result)
	}
}
