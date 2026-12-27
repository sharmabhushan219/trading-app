// Package stockresearch combines existing stock ATH and 15:10 evaluators
// into an explainable offline report. It never places orders.
package stockresearch

import (
	"fmt"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/stockath"
	"trading-gate-offline-data-proof/internal/stockdecision"
)

const (
	ATHScopeAvailableHistory = "AVAILABLE_HISTORY_ONLY"
	CoverageNotAssessed      = "NOT_ASSESSED"
)

type Input struct{ Snapshot stockdecision.Snapshot }

type TimeframeAssessment struct {
	Timeframe           string    `json:"timeframe"`
	BarsChecked         int       `json:"bars_checked"`
	HistoryStart        time.Time `json:"history_start"`
	HistoryEnd          time.Time `json:"history_end"`
	HistoricalHigh      float64   `json:"historical_high"`
	DecisionPrice       float64   `json:"decision_price"`
	AtOrAboveHigh       bool      `json:"at_or_above_available_history_high"`
	ATHScope            string    `json:"ath_scope"`
	LifetimeATHVerified bool      `json:"lifetime_ath_verified"`
	Explanation         string    `json:"explanation"`
}

type ExitAssessment struct {
	Evaluated              bool    `json:"evaluated"`
	Rule                   string  `json:"rule"`
	PreviousDayLow         float64 `json:"previous_day_low"`
	DecisionPrice          float64 `json:"decision_price"`
	BelowPreviousDayLow    bool    `json:"below_previous_day_low"`
	IntradayCandidate      bool    `json:"intraday_exit_candidate"`
	EndOfDayCloseConfirmed bool    `json:"end_of_day_close_confirmed"`
	Explanation            string  `json:"explanation"`
}

type Report struct {
	Instrument             string               `json:"instrument"`
	ObservedAt             time.Time            `json:"observed_at"`
	DecisionKey            string               `json:"decision_key"`
	DecisionAction         stockdecision.Action `json:"decision_action"`
	DecisionPrice          float64              `json:"decision_price"`
	PreviousDayHigh        float64              `json:"previous_day_high"`
	PreviousDayLow         float64              `json:"previous_day_low"`
	PositionOpen           bool                 `json:"position_open"`
	ATHScope               string               `json:"ath_scope"`
	CoverageStatus         string               `json:"coverage_status"`
	LifetimeATHVerified    bool                 `json:"lifetime_ath_verified"`
	StrictStrategyEligible bool                 `json:"strict_strategy_eligible"`
	Daily                  TimeframeAssessment  `json:"daily"`
	Weekly                 TimeframeAssessment  `json:"weekly"`
	Monthly                TimeframeAssessment  `json:"monthly"`
	Exit                   ExitAssessment       `json:"exit"`
	Reasons                []string             `json:"reasons"`
	Limitations            []string             `json:"limitations"`
}

func Evaluate(input Input) (Report, error) {
	snapshot := input.Snapshot
	history := snapshot.ATHHistory
	// The decision timestamp is authoritative for period cutoffs, matching the
	// existing stockdecision contract and preventing stale caller cutoffs.
	location, err := time.LoadLocation(stockdecision.MarketTimezone)
	if err != nil {
		return Report{}, fmt.Errorf("load exchange timezone: %w", err)
	}
	history.Instrument = snapshot.Instrument
	history.AsOf = snapshot.ObservedAt
	history.Location = location
	ath, err := stockath.Evaluate(snapshot.CurrentPrice, history)
	if err != nil {
		return Report{}, fmt.Errorf("evaluate historical highs: %w", err)
	}
	decision, err := stockdecision.Evaluate(snapshot)
	if err != nil {
		return Report{}, fmt.Errorf("evaluate 15:10 decision: %w", err)
	}

	report := Report{
		Instrument: snapshot.Instrument, ObservedAt: snapshot.ObservedAt,
		DecisionKey: decision.DecisionKey, DecisionAction: decision.Action,
		DecisionPrice: snapshot.CurrentPrice, PreviousDayHigh: snapshot.PreviousDayHigh,
		PreviousDayLow: snapshot.PreviousDayLow, PositionOpen: snapshot.PositionOpen,
		ATHScope: ATHScopeAvailableHistory, CoverageStatus: CoverageNotAssessed,
		LifetimeATHVerified: false, StrictStrategyEligible: false,
		Daily:   assess("daily", ath.Daily, history.Daily, snapshot.CurrentPrice),
		Weekly:  assess("weekly", ath.Weekly, history.Weekly, snapshot.CurrentPrice),
		Monthly: assess("monthly", ath.Monthly, history.Monthly, snapshot.CurrentPrice),
		Reasons: append([]string(nil), decision.Reasons...),
		Limitations: []string{
			"historical highs describe only the supplied candles; listing-to-date history has not been established",
			"exchange-session completeness has not been assessed by this research report",
			"strict strategy eligibility remains false until history provenance and calendar coverage are independently established",
		},
	}
	report.Exit = ExitAssessment{
		Evaluated:      snapshot.PositionOpen,
		Rule:           "15:10 IST decision price strictly below previous completed trading day's low",
		PreviousDayLow: snapshot.PreviousDayLow, DecisionPrice: snapshot.CurrentPrice,
		BelowPreviousDayLow:    snapshot.CurrentPrice < snapshot.PreviousDayLow,
		IntradayCandidate:      snapshot.PositionOpen && snapshot.CurrentPrice < snapshot.PreviousDayLow,
		EndOfDayCloseConfirmed: false,
	}
	if !snapshot.PositionOpen {
		report.Exit.Explanation = "no open paper position; exit rule was not evaluated"
	} else if report.Exit.IntradayCandidate {
		report.Exit.Explanation = "15:10 decision price is below the previous day's low; this is an intraday candidate, not an end-of-day close confirmation"
	} else {
		report.Exit.Explanation = "15:10 decision price is not below the previous day's low"
	}
	return report, nil
}

func assess(name string, result stockath.TimeframeResult, bars []marketdata.Candle, price float64) TimeframeAssessment {
	explanation := "decision price is at or above the highest high in the supplied completed bars"
	if !result.AtOrAboveHistorical {
		explanation = "decision price is below the highest high in the supplied completed bars"
	}
	return TimeframeAssessment{
		Timeframe: name, BarsChecked: result.BarsChecked,
		HistoryStart: bars[0].Timestamp, HistoryEnd: bars[len(bars)-1].Timestamp,
		HistoricalHigh: result.HistoricalHigh, DecisionPrice: price,
		AtOrAboveHigh: result.AtOrAboveHistorical, ATHScope: ATHScopeAvailableHistory,
		LifetimeATHVerified: false, Explanation: explanation,
	}
}
