// Package paperanalytics calculates descriptive, offline-only paper-backtest metrics.
package paperanalytics

import (
	"math"
	"time"
)

type EquityPoint struct {
	Timestamp       time.Time `json:"timestamp"`
	EquityPaise     int64     `json:"equity_paise"`
	CashPaise       int64     `json:"cash_paise"`
	DrawdownPercent float64   `json:"drawdown_percent"`
}

type Report struct {
	StartingEquityPaise             int64         `json:"starting_equity_paise"`
	EndingEquityPaise               int64         `json:"ending_equity_paise"`
	NetProfitPaise                  int64         `json:"net_profit_paise"`
	TotalReturnPercent              float64       `json:"total_return_percent"`
	MaxDrawdownPercent              float64       `json:"max_drawdown_percent"`
	PerObservationVolatilityPercent float64       `json:"per_observation_volatility_percent"`
	MetricBasis                     string        `json:"metric_basis"`
	SharpeRatio                     float64       `json:"sharpe_ratio"`
	SortinoRatio                    float64       `json:"sortino_ratio"`
	TradeCount                      int           `json:"trade_count"`
	Points                          []EquityPoint `json:"equity_curve"`
}

func Calculate(startingEquity, endingEquity int64, tradeCount int, points []EquityPoint) Report {
	result := Report{
		StartingEquityPaise: startingEquity,
		EndingEquityPaise:   endingEquity,
		NetProfitPaise:      endingEquity - startingEquity,
		TradeCount:          tradeCount,
		Points:              append([]EquityPoint(nil), points...),
		MetricBasis:         "per_event_batch; not annualised because event intervals are not uniform",
	}
	if startingEquity > 0 {
		result.TotalReturnPercent = round2(float64(result.NetProfitPaise) / float64(startingEquity) * 100)
	}

	peak := float64(startingEquity)
	if peak < 0 {
		peak = 0
	}
	returns := make([]float64, 0, len(points))
	previous := float64(startingEquity)
	maxDrawdown := 0.0
	for i := range result.Points {
		equity := float64(result.Points[i].EquityPaise)
		if equity > peak {
			peak = equity
		}
		drawdown := 0.0
		if peak > 0 {
			drawdown = (peak - equity) / peak * 100
			if drawdown > maxDrawdown {
				maxDrawdown = drawdown
			}
		}
		result.Points[i].DrawdownPercent = round2(drawdown)
		if i > 0 || previous > 0 {
			if previous > 0 {
				returns = append(returns, (equity-previous)/previous)
			}
		}
		previous = equity
	}
	result.MaxDrawdownPercent = round2(maxDrawdown)
	if len(returns) > 0 {
		mean, stddev, downside := returnStats(returns)
		result.PerObservationVolatilityPercent = round2(stddev * 100)
		if stddev > 0 {
			result.SharpeRatio = round4(mean / stddev)
		}
		if downside > 0 {
			result.SortinoRatio = round4(mean / downside)
		}
	}
	return result
}

func returnStats(values []float64) (mean, stddev, downside float64) {
	if len(values) == 0 {
		return 0, 0, 0
	}
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	mean = sum / float64(len(values))
	variance := 0.0
	downsideVariance := 0.0
	for _, value := range values {
		delta := value - mean
		variance += delta * delta
		if value < 0 {
			downsideVariance += value * value
		}
	}
	stddev = math.Sqrt(variance / float64(len(values)))
	downside = math.Sqrt(downsideVariance / float64(len(values)))
	return
}

func round2(value float64) float64 { return math.Round(value*100) / 100 }
func round4(value float64) float64 { return math.Round(value*10000) / 10000 }
