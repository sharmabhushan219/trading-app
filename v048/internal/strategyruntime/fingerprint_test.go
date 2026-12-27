package strategyruntime

import (
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

func fingerprintFixture() (ReplayIdentity, []replay.EventBatch) {
	ts := time.Date(2026, 12, 20, 9, 15, 0, 0, time.UTC)
	availableAt := ts.Add(5 * time.Minute)

	bid := 100.0
	ask := 100.5

	instrument := instruments.Instrument{
		Provider:      "angelone",
		Exchange:      "NSE",
		Segment:       "NSE",
		TradingSymbol: "RELIANCE",
		Token:         "2885",
		Name:          "Reliance Industries",
		Type:          instruments.TypeEquity,
		LotSize:       1,
		TickSize:      0.05,
	}

	candle := marketdata.Candle{
		Instrument: "RELIANCE",
		Interval:   "5m",
		Timestamp:  ts,
		Open:       100,
		High:       102,
		Low:        99,
		Close:      101,
		Volume:     1000,
		Bid:        &bid,
		Ask:        &ask,
	}

	event := replay.Event{
		Sequence:    1,
		Timestamp:   ts,
		AvailableAt: availableAt,
		Instrument:  &instrument,
		Candle:      candle,
	}

	identity := ReplayIdentity{
		Provider:           "angelone",
		ProviderConfig:     []byte(`{"exchange":"NSE"}`),
		ReplayConfig:       []byte(`{"interval":"5m"}`),
		ResolverName:       "fixed-intraday",
		ResolverVersion:    "v1",
		ResolverConfig:     []byte(`{}`),
		StrategyName:       "sma-cross",
		StateSchemaVersion: 1,
		ProcessorVersion:   "sma-cross-v1",
		ProcessorConfig:    []byte(`{"fast":10,"slow":20}`),
	}

	batches := []replay.EventBatch{
		{
			Sequence:    1,
			AvailableAt: availableAt,
			Events:      []replay.Event{event},
		},
	}

	return identity, batches
}

func TestReplayFingerprintIsDeterministic(t *testing.T) {
	identity, batches := fingerprintFixture()

	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatalf("first fingerprint: %v", err)
	}

	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatalf("second fingerprint: %v", err)
	}

	if first != second {
		t.Fatalf("same replay produced different fingerprints: %s != %s", first, second)
	}
}

func TestReplayFingerprintChangesWhenCandleChanges(t *testing.T) {
	identity, batches := fingerprintFixture()

	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	batches[0].Events[0].Candle.Close += 1

	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("changing candle close did not change replay fingerprint")
	}
}

func TestReplayFingerprintChangesWhenInstrumentChanges(t *testing.T) {
	identity, batches := fingerprintFixture()

	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	batches[0].Events[0].Instrument.Token = "9999"

	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("changing instrument token did not change replay fingerprint")
	}
}

func TestReplayFingerprintChangesWhenProcessorIdentityChanges(t *testing.T) {
	identity, batches := fingerprintFixture()

	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	identity.ProcessorVersion = "sma-cross-v2"

	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("changing processor version did not change replay fingerprint")
	}
}

func TestReplayFingerprintChangesWhenResolverConfigurationChanges(t *testing.T) {
	identity, batches := fingerprintFixture()

	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	identity.ResolverConfig = []byte(`{"calendar":"updated"}`)

	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("changing resolver configuration did not change replay fingerprint")
	}
}

func TestBatchFingerprintChangesWhenBatchSequenceChanges(t *testing.T) {
	_, batches := fingerprintFixture()

	first, err := BatchFingerprint(batches[0])
	if err != nil {
		t.Fatal(err)
	}

	batches[0].Sequence++

	second, err := BatchFingerprint(batches[0])
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("changing batch sequence did not change batch fingerprint")
	}
}

func TestReplayFingerprintCanonicalizesJSON(t *testing.T) {
	identity, batches := fingerprintFixture()

	identity.ProviderConfig = []byte(`{"exchange":"NSE","segment":"NSE"}`)
	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	identity.ProviderConfig = []byte(`{"segment":"NSE","exchange":"NSE"}`)
	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Fatal("equivalent JSON configurations produced different fingerprints")
	}
}

func TestReplayFingerprintChangesWhenBidChanges(t *testing.T) {
	identity, batches := fingerprintFixture()

	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	changedBid := 100.25
	batches[0].Events[0].Candle.Bid = &changedBid

	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("changing bid did not change replay fingerprint")
	}
}

func TestReplayFingerprintChangesWhenEventSequenceChanges(t *testing.T) {
	identity, batches := fingerprintFixture()

	first, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	batches[0].Events[0].Sequence++

	second, err := ReplayFingerprint(identity, batches)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("changing event sequence did not change replay fingerprint")
	}
}

func TestReplayFingerprintRejectsMissingInstrument(t *testing.T) {
	identity, batches := fingerprintFixture()
	batches[0].Events[0].Instrument = nil

	_, err := ReplayFingerprint(identity, batches)
	if err == nil {
		t.Fatal("expected missing instrument to be rejected")
	}
}

func TestReplayFingerprintRejectsInvalidConfiguration(t *testing.T) {
	identity, batches := fingerprintFixture()
	identity.ProviderConfig = []byte(`{"exchange":`)

	_, err := ReplayFingerprint(identity, batches)
	if err == nil {
		t.Fatal("expected invalid JSON configuration to be rejected")
	}
}
