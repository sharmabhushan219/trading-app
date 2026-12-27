// Package stockath evaluates whether a stock's current price is at or above
// historical all-time-high levels on the daily, weekly, and monthly charts.
// It produces diagnostics and entry candidates only; it never places orders.
package stockath

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

// History contains completed bars that precede the current decision period.
// AsOf is the decision snapshot time. Location defaults to Asia/Kolkata.
// Daily history must exclude the current session date; weekly history must
// exclude the current ISO week; monthly history must exclude the current month.
// Every candle timestamp uses canonical candle-start semantics.
type History struct {
	Instrument string
	AsOf       time.Time
	Location   *time.Location
	Daily      []marketdata.Candle
	Weekly     []marketdata.Candle
	Monthly    []marketdata.Candle
}

// TimeframeResult describes the historical high-water mark for one chart.
type TimeframeResult struct {
	Timeframe           string  `json:"timeframe"`
	BarsChecked         int     `json:"bars_checked"`
	HistoricalHigh      float64 `json:"historical_high"`
	CurrentPrice        float64 `json:"current_price"`
	AtOrAboveHistorical bool    `json:"at_or_above_historical_high"`
}

// Result reports each timeframe independently. Keeping the three results
// separate helps detect differences in data coverage or aggregation.
type Result struct {
	Instrument string          `json:"instrument"`
	Current    float64         `json:"current_price"`
	Daily      TimeframeResult `json:"daily"`
	Weekly     TimeframeResult `json:"weekly"`
	Monthly    TimeframeResult `json:"monthly"`
	Eligible   bool            `json:"eligible"`
}

// EntryCheck combines the all-time-high result with the previous-day-high
// breakout rule. Candidate is informational only and is not an order.
type EntryCheck struct {
	Instrument        string   `json:"instrument"`
	CurrentPrice      float64  `json:"current_price"`
	PreviousDayHigh   float64  `json:"previous_day_high"`
	ATHEligible       bool     `json:"ath_eligible"`
	AbovePreviousHigh bool     `json:"above_previous_day_high"`
	Candidate         bool     `json:"entry_candidate"`
	Reasons           []string `json:"reasons"`
}

// Evaluate checks the current price against the maximum High in each supplied
// timeframe history. Equality counts as "at" the historical high; a price
// above it counts as a new high. All input bars must be valid, chronological,
// unique within their timeframe period, and strictly before the period
// containing AsOf.
func Evaluate(currentPrice float64, history History) (Result, error) {
	if !isFinitePositive(currentPrice) {
		return Result{}, errors.New("current price must be a finite positive number")
	}
	instrument := strings.TrimSpace(history.Instrument)
	if instrument == "" {
		return Result{}, errors.New("instrument must not be empty")
	}
	if history.AsOf.IsZero() {
		return Result{}, errors.New("history as_of decision time must be supplied")
	}
	location := history.Location
	if location == nil {
		var err error
		location, err = time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return Result{}, fmt.Errorf("load default exchange timezone: %w", err)
		}
	}
	asOf := history.AsOf.In(location)

	daily, err := evaluateTimeframe("daily", "1d", instrument, currentPrice, history.Daily, asOf, location)
	if err != nil {
		return Result{}, err
	}
	weekly, err := evaluateTimeframe("weekly", "1w", instrument, currentPrice, history.Weekly, asOf, location)
	if err != nil {
		return Result{}, err
	}
	monthly, err := evaluateTimeframe("monthly", "1mo", instrument, currentPrice, history.Monthly, asOf, location)
	if err != nil {
		return Result{}, err
	}

	return Result{
		Instrument: instrument,
		Current:    currentPrice,
		Daily:      daily,
		Weekly:     weekly,
		Monthly:    monthly,
		Eligible:   daily.AtOrAboveHistorical && weekly.AtOrAboveHistorical && monthly.AtOrAboveHistorical,
	}, nil
}

// EvaluateEntry checks the confirmed stock-entry conditions: all three ATH
// checks must pass, and the current price at the decision time must be strictly
// above the previous trading day's High. The caller controls scheduling (for
// Trading Gate, the configured decision time is 15:10 Asia/Kolkata).
func EvaluateEntry(ath Result, previousDayHigh float64) (EntryCheck, error) {
	if !isFinitePositive(ath.Current) {
		return EntryCheck{}, errors.New("ATH result has an invalid current price")
	}
	if strings.TrimSpace(ath.Instrument) == "" {
		return EntryCheck{}, errors.New("ATH result has an empty instrument")
	}
	if !isFinitePositive(previousDayHigh) {
		return EntryCheck{}, errors.New("previous trading day's high must be a finite positive number")
	}

	abovePrevious := ath.Current > previousDayHigh
	check := EntryCheck{
		Instrument:        ath.Instrument,
		CurrentPrice:      ath.Current,
		PreviousDayHigh:   previousDayHigh,
		ATHEligible:       ath.Eligible,
		AbovePreviousHigh: abovePrevious,
		Candidate:         ath.Eligible && abovePrevious,
		Reasons:           make([]string, 0, 2),
	}
	if !ath.Eligible {
		check.Reasons = append(check.Reasons, "current price is not at or above the historical high on all three timeframes")
	}
	if !abovePrevious {
		check.Reasons = append(check.Reasons, "current price is not strictly above the previous trading day's high")
	}
	if check.Candidate {
		check.Reasons = append(check.Reasons, "all ATH checks pass and current price is above the previous trading day's high")
	}
	return check, nil
}

func evaluateTimeframe(
	name, expectedInterval, instrument string,
	currentPrice float64,
	bars []marketdata.Candle,
	asOf time.Time,
	location *time.Location,
) (TimeframeResult, error) {
	if len(bars) == 0 {
		return TimeframeResult{}, fmt.Errorf("%s history must contain at least one completed bar", name)
	}

	var highest float64
	seenPeriods := make(map[string]struct{}, len(bars))
	var previousTimestamp time.Time
	for i, sourceBar := range bars {
		bar := sourceBar
		if got := strings.TrimSpace(bar.Instrument); got == "" || got != instrument {
			return TimeframeResult{}, fmt.Errorf("%s bar %d has instrument %q; expected %q", name, i+1, bar.Instrument, instrument)
		}
		if got := normalizeInterval(bar.Interval); got != expectedInterval {
			return TimeframeResult{}, fmt.Errorf("%s bar %d has interval %q; expected %q", name, i+1, bar.Interval, expectedInterval)
		}
		if err := marketdata.ValidateCandle(bar); err != nil {
			return TimeframeResult{}, fmt.Errorf("%s bar %d is invalid: %w", name, i+1, err)
		}
		bar.Timestamp = bar.Timestamp.In(location)
		if !previousTimestamp.IsZero() && !bar.Timestamp.After(previousTimestamp) {
			return TimeframeResult{}, fmt.Errorf("%s bars must be strictly chronological; bar %d timestamp %s is not after %s", name, i+1, bar.Timestamp.Format(time.RFC3339Nano), previousTimestamp.Format(time.RFC3339Nano))
		}
		previousTimestamp = bar.Timestamp

		periodKey, periodDescription := periodIdentity(name, bar.Timestamp)
		if _, exists := seenPeriods[periodKey]; exists {
			return TimeframeResult{}, fmt.Errorf("%s history contains more than one candle for %s", name, periodDescription)
		}
		seenPeriods[periodKey] = struct{}{}

		if !isCompletedPeriod(name, bar.Timestamp, asOf) {
			return TimeframeResult{}, fmt.Errorf("%s bar %d at %s is in the current or a future period; only completed periods before the decision time are allowed", name, i+1, bar.Timestamp.Format(time.RFC3339Nano))
		}
		if i == 0 || bar.High > highest {
			highest = bar.High
		}
	}

	return TimeframeResult{
		Timeframe:           name,
		BarsChecked:         len(bars),
		HistoricalHigh:      highest,
		CurrentPrice:        currentPrice,
		AtOrAboveHistorical: currentPrice >= highest,
	}, nil
}

func normalizeInterval(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1d", "day", "daily":
		return "1d"
	case "1w", "1wk", "week", "weekly":
		return "1w"
	case "1mo", "month", "monthly":
		return "1mo"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func periodIdentity(timeframe string, timestamp time.Time) (key, description string) {
	year, month, day := timestamp.Date()
	switch timeframe {
	case "daily":
		return timestamp.Format("2006-01-02"), timestamp.Format("2006-01-02")
	case "weekly":
		isoYear, isoWeek := timestamp.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", isoYear, isoWeek), fmt.Sprintf("ISO week %04d-W%02d", isoYear, isoWeek)
	case "monthly":
		return fmt.Sprintf("%04d-%02d", year, month), timestamp.Format("January 2006")
	default:
		return timestamp.Format(time.RFC3339Nano), fmt.Sprintf("period containing %04d-%02d-%02d", year, month, day)
	}
}

func isCompletedPeriod(timeframe string, barTime, asOf time.Time) bool {
	barTime = barTime.In(asOf.Location())
	switch timeframe {
	case "daily":
		return dateKey(barTime) < dateKey(asOf)
	case "weekly":
		barYear, barWeek := barTime.ISOWeek()
		asOfYear, asOfWeek := asOf.ISOWeek()
		if barYear != asOfYear {
			return barYear < asOfYear
		}
		return barWeek < asOfWeek
	case "monthly":
		barYear, barMonth, _ := barTime.Date()
		asOfYear, asOfMonth, _ := asOf.Date()
		if barYear != asOfYear {
			return barYear < asOfYear
		}
		return barMonth < asOfMonth
	default:
		return false
	}
}

func dateKey(value time.Time) string {
	return value.Format("2006-01-02")
}

func isFinitePositive(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}
