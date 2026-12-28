package reliability

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketpipe"
	"trading-gate-offline-data-proof/internal/marketstream/angelonefixture"
)

type memorySink struct{ events []marketpipe.Event }

func (s *memorySink) Publish(_ context.Context, event marketpipe.Event) error {
	s.events = append(s.events, event)
	return nil
}

func asOf() time.Time {
	loc := time.FixedZone("IST", 5*3600+1800)
	return time.Date(2026, 12, 28, 9, 15, 6, 0, loc)
}

func quote(instrument string, at time.Time, received time.Time, price float64) marketdata.Quote {
	bid, ask := price-0.25, price+0.25
	return marketdata.Quote{Instrument: instrument, LastPrice: price, Bid: &bid, Ask: &ask, ExchangeTime: at, ReceivedAt: received}
}

func newMonitor(t *testing.T, checkpoint *Checkpoint) *Monitor {
	t.Helper()
	monitor, err := New(Config{
		Provider: "angelone-simulated-stream-v066", MaxQuoteAge: 5 * time.Second,
		MaxFutureSkew: time.Second, Clock: asOf,
	})
	if err != nil {
		t.Fatal(err)
	}
	if checkpoint != nil {
		if err := monitor.RestoreCheckpoint(*checkpoint); err != nil {
			t.Fatal(err)
		}
	}
	return monitor
}

func TestObserveDetectsDuplicateGapOutOfOrderStaleAndTimestampRegression(t *testing.T) {
	monitor := newMonitor(t, nil)
	base := asOf()
	received := base
	observations := []struct {
		sequence uint64
		at       time.Time
		want     string
		accepted bool
	}{
		{100, base.Add(-5 * time.Second), StatusAccepted, true},
		{101, base.Add(-4 * time.Second), StatusAccepted, true},
		{101, base.Add(-4 * time.Second), StatusDuplicate, false},
		{104, base.Add(-2 * time.Second), StatusAcceptedWithGap, true},
		{103, base.Add(-3 * time.Second), StatusOutOfOrder, false},
		{105, base.Add(-15 * time.Minute), StatusTimestampRegression, false},
		{106, base.Add(-time.Second), StatusAccepted, true},
	}
	for _, item := range observations {
		decision, err := monitor.Observe(Observation{
			Sequence: item.sequence,
			Quote:    quote("RELIANCE", item.at, received, 2900),
		})
		if err != nil {
			t.Fatalf("sequence %d: %v", item.sequence, err)
		}
		if decision.Status != item.want || decision.Accepted != item.accepted {
			t.Fatalf("sequence %d: decision=%+v want status=%s accepted=%v", item.sequence, decision, item.want, item.accepted)
		}
	}
	got := monitor.Snapshot()
	if got.QuotesObserved != 7 || got.QuotesAccepted != 4 || got.Duplicates != 1 || got.OutOfOrder != 1 {
		t.Fatalf("unexpected quote counters: %+v", got)
	}
	if got.SequenceGapEvents != 1 || got.MissingSequenceCount != 2 {
		t.Fatalf("unexpected gap counters: %+v", got)
	}
	if got.StaleQuotes != 1 || got.TimestampRegressions != 1 || got.FutureDatedQuotes != 0 {
		t.Fatalf("unexpected data quality counters: %+v", got)
	}
	if got.LastSequenceByInstrument["RELIANCE"] != 106 {
		t.Fatalf("last sequence = %d, want 106", got.LastSequenceByInstrument["RELIANCE"])
	}
	if !got.LastExchangeTimeByInstrument["RELIANCE"].Equal(base.Add(-time.Second)) {
		t.Fatalf("exchange-time cursor moved backwards: %s", got.LastExchangeTimeByInstrument["RELIANCE"])
	}
}

func TestFutureDatedQuoteRejected(t *testing.T) {
	monitor := newMonitor(t, nil)
	decision, err := monitor.Observe(Observation{
		Sequence: 1,
		Quote:    quote("RELIANCE", asOf().Add(2*time.Second), asOf(), 100),
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Accepted || decision.Status != StatusFutureDated {
		t.Fatalf("unexpected decision: %+v", decision)
	}
	if got := monitor.Snapshot().FutureDatedQuotes; got != 1 {
		t.Fatalf("future-dated count = %d", got)
	}
	// The future timestamp must not poison the trusted exchange-time watermark.
	decision, err = monitor.Observe(Observation{
		Sequence: 2,
		Quote:    quote("RELIANCE", asOf().Add(-time.Second), asOf(), 101),
	})
	if err != nil || !decision.Accepted {
		t.Fatalf("valid quote after future-dated frame: decision=%+v err=%v", decision, err)
	}
}

func TestCheckpointAllowsSequenceCursorWithoutTrustedTimeWatermark(t *testing.T) {
	monitor := newMonitor(t, nil)
	decision, err := monitor.Observe(Observation{
		Sequence: 1,
		Quote:    quote("RELIANCE", asOf().Add(time.Minute), asOf(), 100),
	})
	if err != nil || decision.Accepted {
		t.Fatalf("future quote decision=%+v err=%v", decision, err)
	}
	checkpoint := monitor.Checkpoint()
	if got := checkpoint.Cursors["RELIANCE"]; got.LastSequence != 1 || !got.LastExchangeTime.IsZero() {
		t.Fatalf("unexpected cursor after future quote: %+v", got)
	}
	path := filepath.Join(t.TempDir(), "future-only.json")
	if err := SaveCheckpoint(path, checkpoint); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCheckpoint(path); err != nil {
		t.Fatalf("load sequence-only checkpoint: %v", err)
	}
}

func TestRejectsMissingSequenceAndInvalidConfig(t *testing.T) {
	if _, err := New(Config{Provider: "x", MaxQuoteAge: 0}); err == nil {
		t.Fatal("expected non-positive max age to fail")
	}
	monitor := newMonitor(t, nil)
	if _, err := monitor.Observe(Observation{Quote: quote("RELIANCE", asOf(), asOf(), 100)}); err == nil {
		t.Fatal("expected zero sequence to fail")
	}
}

func TestGuardedProviderFiltersBeforeCommonPipeline(t *testing.T) {
	base := asOf()
	frames := []angelonefixture.Frame{
		{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 100, ExchangeTime: base.Add(-5 * time.Second), LastPrice: 2900},
		{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 101, ExchangeTime: base.Add(-4 * time.Second), LastPrice: 2900.25},
		{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 101, ExchangeTime: base.Add(-4 * time.Second), LastPrice: 2900.25},
		{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 104, ExchangeTime: base.Add(-2 * time.Second), LastPrice: 2901},
		{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 103, ExchangeTime: base.Add(-3 * time.Second), LastPrice: 2900.75},
		{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 105, ExchangeTime: base.Add(-15 * time.Minute), LastPrice: 2890},
		{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 106, ExchangeTime: base.Add(-time.Second), LastPrice: 2901.25},
	}
	source, err := angelonefixture.New(angelonefixture.Config{
		Frames: frames, TokenToInstrument: map[string]string{"2885": "RELIANCE"}, MaxReconnects: 0,
		Clock: func() time.Time { return base },
	})
	if err != nil {
		t.Fatal(err)
	}
	monitor := newMonitor(t, nil)
	guarded, err := NewGuardedProvider(source, monitor)
	if err != nil {
		t.Fatal(err)
	}
	sink := &memorySink{}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := pipeline.CaptureQuoteStream(context.Background(), guarded, []string{"RELIANCE"})
	if err != nil {
		t.Fatal(err)
	}
	if result.EventsRead != 4 || result.EventsPublished != 4 || len(sink.events) != 4 {
		t.Fatalf("unexpected pipeline capture: result=%+v events=%d", result, len(sink.events))
	}
	if got := monitor.Snapshot(); got.Duplicates != 1 || got.SequenceGapEvents != 1 || got.StaleQuotes != 1 || got.OutOfOrder != 1 {
		t.Fatalf("unexpected reliability report: %+v", got)
	}
	wantSequences := []uint64{100, 101, 104, 106}
	for index, event := range sink.events {
		if event.Quote.SourceSequence != wantSequences[index] {
			t.Fatalf("event %d source sequence=%d, want %d", index, event.Quote.SourceSequence, wantSequences[index])
		}
	}
}

func TestCheckpointAtomicSaveLoadAndResume(t *testing.T) {
	monitor := newMonitor(t, nil)
	base := asOf()
	decision, err := monitor.Observe(Observation{Sequence: 42, Quote: quote("RELIANCE", base.Add(-time.Second), base, 100)})
	if err != nil || !decision.Accepted {
		t.Fatalf("decision=%+v err=%v", decision, err)
	}
	path := filepath.Join(t.TempDir(), "state", "replay.json")
	checkpoint := monitor.Checkpoint()
	if err := SaveCheckpoint(path, checkpoint); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("checkpoint mode = %o, want 600", info.Mode().Perm())
	}
	loaded, err := LoadCheckpoint(path)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newMonitor(t, &loaded)
	decision, err = resumed.Observe(Observation{Sequence: 41, Quote: quote("RELIANCE", base.Add(-2*time.Second), base, 99)})
	if err != nil || decision.Accepted || decision.Status != StatusReplayed {
		t.Fatalf("replay decision=%+v err=%v", decision, err)
	}
	decision, err = resumed.Observe(Observation{Sequence: 42, Quote: quote("RELIANCE", base.Add(-time.Second), base, 100)})
	if err != nil || decision.Accepted || decision.Status != StatusDuplicate {
		t.Fatalf("duplicate decision=%+v err=%v", decision, err)
	}
	if got := resumed.Snapshot(); got.Replayed != 1 || got.Duplicates != 1 || got.QuotesAccepted != 0 {
		t.Fatalf("unexpected resumed stats: %+v", got)
	}
}

func TestCheckpointRejectsUnknownFieldsAndProviderMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":1,"provider":"x","updated_at":"2026-12-28T00:00:00Z","cursors":{},"unexpected":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCheckpoint(path); err == nil {
		t.Fatal("expected unknown checkpoint field to fail")
	}
	checkpoint := Checkpoint{SchemaVersion: CheckpointVersion, Provider: "other", UpdatedAt: asOf(), Cursors: map[string]Cursor{}}
	monitor := newMonitor(t, nil)
	if err := monitor.RestoreCheckpoint(checkpoint); err == nil {
		t.Fatal("expected provider mismatch to fail")
	}
}

func TestRestoreMustPrecedeObservation(t *testing.T) {
	monitor := newMonitor(t, nil)
	_, err := monitor.Observe(Observation{Sequence: 1, Quote: quote("RELIANCE", asOf().Add(-time.Second), asOf(), 100)})
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := monitor.Checkpoint()
	if err := monitor.RestoreCheckpoint(checkpoint); err == nil {
		t.Fatal("expected late checkpoint restore to fail")
	}
}

func TestCancelledContextPropagatesThroughGuardedProvider(t *testing.T) {
	base := asOf()
	source, err := angelonefixture.New(angelonefixture.Config{
		Frames:            []angelonefixture.Frame{{Type: angelonefixture.FrameQuote, Token: "2885", Sequence: 1, ExchangeTime: base, LastPrice: 100}},
		TokenToInstrument: map[string]string{"2885": "RELIANCE"},
	})
	if err != nil {
		t.Fatal(err)
	}
	guarded, err := NewGuardedProvider(source, newMonitor(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = guarded.Stream(ctx, []string{"RELIANCE"}, func(marketdata.Quote) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}
