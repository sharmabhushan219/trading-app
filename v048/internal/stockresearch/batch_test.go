package stockresearch

import (
	"testing"

	"trading-gate-offline-data-proof/internal/marketdata"

	"trading-gate-offline-data-proof/internal/stockdecision"
)

func TestEvaluateManyKeepsIndependentResultsAndOrdersByExplicitAction(t *testing.T) {
	entry := validInput(false, 106)
	entry.Snapshot.Instrument = "TCS"
	entry.Snapshot.ATHHistory.Instrument = "TCS"
	setHistoryInstrument(&entry, "TCS")
	exit := validInput(true, 98)
	exit.Snapshot.Instrument = "INFY"
	setHistoryInstrument(&exit, "INFY")
	invalid := validInput(false, 106)
	invalid.Snapshot.Instrument = "BAD"
	invalid.Snapshot.ATHHistory.Instrument = "BAD"
	setHistoryInstrument(&invalid, "BAD")
	invalid.Snapshot.ATHHistory.Monthly = nil

	got := EvaluateMany([]Input{entry, invalid, exit})
	if got.ItemCount != 3 || got.BuiltCount != 2 || got.ErrorCount != 1 {
		t.Fatalf("counts: %+v", got)
	}
	if got.Items[0].Status != string(stockdecision.ActionExitCandidate) || got.Items[0].Instrument != "INFY" {
		t.Fatalf("first item should be exit candidate: %+v", got.Items[0])
	}
	if got.Items[1].Status != string(stockdecision.ActionEntryCandidate) || got.Items[1].Instrument != "TCS" {
		t.Fatalf("second item should be entry candidate: %+v", got.Items[1])
	}
	if got.Items[2].Status != "ERROR" || got.Items[2].Instrument != "BAD" || got.Items[2].Error == "" {
		t.Fatalf("failed instrument should remain visible: %+v", got.Items[2])
	}
	if got.Items[1].Report.StrictStrategyEligible {
		t.Fatal("available-history report must not become strictly eligible")
	}
}

func TestEvaluateManyUsesAlphabeticalOrderWithinAction(t *testing.T) {
	a := validInput(true, 100)
	a.Snapshot.Instrument = "TCS"
	setHistoryInstrument(&a, "TCS")
	b := validInput(true, 100)
	b.Snapshot.Instrument = "INFY"
	setHistoryInstrument(&b, "INFY")
	got := EvaluateMany([]Input{a, b})
	if got.Items[0].Instrument != "INFY" || got.Items[1].Instrument != "TCS" {
		t.Fatalf("unexpected deterministic order: %+v", got.Items)
	}
}

func setHistoryInstrument(input *Input, instrument string) {
	input.Snapshot.ATHHistory.Instrument = instrument
	for _, bars := range [][]marketdata.Candle{input.Snapshot.ATHHistory.Daily, input.Snapshot.ATHHistory.Weekly, input.Snapshot.ATHHistory.Monthly} {
		for i := range bars {
			bars[i].Instrument = instrument
		}
	}
}
