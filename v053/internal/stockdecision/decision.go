// Package stockdecision evaluates the stock strategy at the configured 15:10 IST
// decision minute. It produces paper-only candidates; it never places orders.
package stockdecision

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/stockath"
)

const (
	DecisionHour   = 15
	DecisionMinute = 10
	MarketTimezone = "Asia/Kolkata"
)

type Action string

const (
	ActionNoAction       Action = "NO_ACTION"
	ActionEntryCandidate Action = "ENTRY_CANDIDATE"
	ActionExitCandidate  Action = "EXIT_CANDIDATE"
	ActionHold           Action = "HOLD"
)

// Snapshot is the market/account state captured during 15:10:00-15:10:59 IST.
// PositionOpen is supplied by the caller's portfolio state. When a position is
// open, exit evaluation takes precedence and ATH history is not needed.
type Snapshot struct {
	ObservedAt      time.Time
	Instrument      string
	CurrentPrice    float64
	PreviousDayHigh float64
	PreviousDayLow  float64
	PositionOpen    bool
	ATHHistory      stockath.History
}

type Decision struct {
	DecisionKey     string    `json:"decision_key"`
	ObservedAt      time.Time `json:"observed_at"`
	Instrument      string    `json:"instrument"`
	Action          Action    `json:"action"`
	CurrentPrice    float64   `json:"current_price"`
	PreviousDayHigh float64   `json:"previous_day_high"`
	PreviousDayLow  float64   `json:"previous_day_low"`
	PositionOpen    bool      `json:"position_open"`
	ATHEligible     *bool     `json:"ath_eligible,omitempty"`
	Reasons         []string  `json:"reasons"`
}

// Evaluate applies the confirmed stock decision rules to a single snapshot.
// The snapshot must be captured during the 15:10 IST minute. A flat account can
// receive an entry candidate only when all ATH checks pass and price is
// strictly above the previous trading day's high. An open position receives
// an exit candidate only when live price is strictly below the previous day's
// low at the same decision minute.
func Evaluate(snapshot Snapshot) (Decision, error) {
	instrument := strings.TrimSpace(snapshot.Instrument)
	if instrument == "" {
		return Decision{}, errors.New("instrument must not be empty")
	}
	if snapshot.ObservedAt.IsZero() {
		return Decision{}, errors.New("observed_at must be supplied")
	}
	if !finitePositive(snapshot.CurrentPrice) {
		return Decision{}, errors.New("current price must be a finite positive number")
	}
	if !finitePositive(snapshot.PreviousDayHigh) || !finitePositive(snapshot.PreviousDayLow) {
		return Decision{}, errors.New("previous trading day's high and low must be finite positive numbers")
	}
	if snapshot.PreviousDayLow > snapshot.PreviousDayHigh {
		return Decision{}, errors.New("previous trading day's low cannot exceed its high")
	}

	marketLocation, err := time.LoadLocation(MarketTimezone)
	if err != nil {
		return Decision{}, fmt.Errorf("load market timezone: %w", err)
	}
	localTime := snapshot.ObservedAt.In(marketLocation)
	if localTime.Hour() != DecisionHour || localTime.Minute() != DecisionMinute {
		return Decision{}, fmt.Errorf("snapshot must be observed during %02d:%02d-%02d:%02d %s",
			DecisionHour, DecisionMinute, DecisionHour, DecisionMinute+1, MarketTimezone)
	}

	date := localTime.Format("2006-01-02")
	result := Decision{
		DecisionKey:     fmt.Sprintf("%s|%s|%02d:%02d", instrument, date, DecisionHour, DecisionMinute),
		ObservedAt:      snapshot.ObservedAt,
		Instrument:      instrument,
		Action:          ActionNoAction,
		CurrentPrice:    snapshot.CurrentPrice,
		PreviousDayHigh: snapshot.PreviousDayHigh,
		PreviousDayLow:  snapshot.PreviousDayLow,
		PositionOpen:    snapshot.PositionOpen,
		Reasons:         make([]string, 0, 3),
	}

	// For an existing position, evaluate the selected live-price exit rule
	// first. Do not evaluate a fresh entry while already holding the stock.
	if snapshot.PositionOpen {
		if snapshot.CurrentPrice < snapshot.PreviousDayLow {
			result.Action = ActionExitCandidate
			result.Reasons = append(result.Reasons,
				"live price at the 15:10 IST decision snapshot is below the previous trading day's low")
		} else {
			result.Action = ActionHold
			result.Reasons = append(result.Reasons,
				"live price at the 15:10 IST decision snapshot is not below the previous trading day's low")
		}
		return result, nil
	}

	historyInstrument := strings.TrimSpace(snapshot.ATHHistory.Instrument)
	if historyInstrument == "" {
		return Decision{}, errors.New("ATH history instrument must be supplied when no position is open")
	}
	if historyInstrument != instrument {
		return Decision{}, fmt.Errorf("ATH history instrument %q does not match snapshot instrument %q", historyInstrument, instrument)
	}

	// The decision snapshot is authoritative for the completed-period cutoff.
	// Do not let a caller accidentally evaluate against history prepared for a
	// different date or timezone.
	history := snapshot.ATHHistory
	history.AsOf = snapshot.ObservedAt
	history.Location = marketLocation
	ath, err := stockath.Evaluate(snapshot.CurrentPrice, history)
	if err != nil {
		return Decision{}, fmt.Errorf("evaluate ATH eligibility: %w", err)
	}
	entry, err := stockath.EvaluateEntry(ath, snapshot.PreviousDayHigh)
	if err != nil {
		return Decision{}, fmt.Errorf("evaluate stock entry: %w", err)
	}
	eligible := ath.Eligible
	result.ATHEligible = &eligible

	if entry.Candidate {
		result.Action = ActionEntryCandidate
		result.Reasons = append(result.Reasons, "all daily, weekly, and monthly ATH checks pass")
		result.Reasons = append(result.Reasons, "live price at the 15:10 IST decision snapshot is strictly above the previous trading day's high")
	} else {
		result.Action = ActionNoAction
		result.Reasons = append(result.Reasons, entry.Reasons...)
	}
	return result, nil
}

func finitePositive(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}
