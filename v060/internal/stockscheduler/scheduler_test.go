package stockscheduler

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/stockath"
	"trading-gate-offline-data-proof/internal/stockdecision"
)

type fakeProvider struct {
	mu       sync.Mutex
	calls    int
	snapshot stockdecision.Snapshot
	err      error
}

func (p *fakeProvider) Snapshot(ctx context.Context, instrument string, observedAt time.Time) (stockdecision.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return stockdecision.Snapshot{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.err != nil {
		return stockdecision.Snapshot{}, p.err
	}
	s := p.snapshot
	s.Instrument = instrument
	s.ObservedAt = observedAt
	return s, nil
}

func (p *fakeProvider) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

type fixedCalendar bool

func (c fixedCalendar) IsTradingDay(ctx context.Context, date time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return bool(c), nil
}

func schedulerTime(day int, hour, minute, second int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, second, 0, time.FixedZone("IST", 5*60*60+30*60))
}

func schedulerHistory() stockath.History {
	bar := func(interval string, month time.Month, day int, high float64) marketdata.Candle {
		return marketdata.Candle{
			Instrument: "RELIANCE", Interval: interval,
			Timestamp: time.Date(2026, month, day, 9, 15, 0, 0, time.FixedZone("IST", 5*60*60+30*60)),
			Open:      high - 2, High: high, Low: high - 4, Close: high - 1, Volume: 100,
		}
	}
	return stockath.History{
		Instrument: "RELIANCE",
		Daily:      []marketdata.Candle{bar("1d", time.December, 17, 105)},
		Weekly:     []marketdata.Candle{bar("1w", time.December, 7, 105)},
		Monthly:    []marketdata.Candle{bar("1mo", time.November, 2, 105)},
	}
}

func schedulerSnapshot() stockdecision.Snapshot {
	return stockdecision.Snapshot{
		Instrument: "RELIANCE", CurrentPrice: 106,
		PreviousDayHigh: 105, PreviousDayLow: 99,
		ATHHistory: schedulerHistory(),
	}
}

func newTestRunner(t *testing.T, provider SnapshotProvider, calendar TradingCalendar, store DecisionStore) *Runner {
	t.Helper()
	runner, err := NewRunner([]string{"reliance"}, provider, calendar, store)
	if err != nil {
		t.Fatal(err)
	}
	return runner
}

func TestRunAtRejectsOutsideDecisionMinute(t *testing.T) {
	provider := &fakeProvider{snapshot: schedulerSnapshot()}
	store, err := OpenJSONLStore(filepath.Join(t.TempDir(), "decisions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	runner := newTestRunner(t, provider, fixedCalendar(true), store)
	_, err = runner.RunAt(context.Background(), schedulerTime(18, 15, 9, 59))
	if !errors.Is(err, ErrOutsideDecisionWindow) {
		t.Fatalf("got %v; want ErrOutsideDecisionWindow", err)
	}
	if provider.Calls() != 0 {
		t.Fatal("provider must not be called outside decision minute")
	}
}

func TestRunAtSavesOneDecisionAndDeduplicatesRepeat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "decisions.jsonl")
	store, err := OpenJSONLStore(path)
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeProvider{snapshot: schedulerSnapshot()}
	runner := newTestRunner(t, provider, fixedCalendar(true), store)
	now := schedulerTime(18, 15, 10, 5)

	first, err := runner.RunAt(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Results) != 1 || first.Results[0].Status != StatusSaved {
		t.Fatalf("unexpected first result: %+v", first)
	}
	if first.Results[0].Decision == nil || first.Results[0].Decision.Action != stockdecision.ActionEntryCandidate {
		t.Fatalf("unexpected saved decision: %+v", first.Results[0].Decision)
	}

	second, err := runner.RunAt(context.Background(), now.Add(20*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Results) != 1 || second.Results[0].Status != StatusAlreadyHandled {
		t.Fatalf("unexpected duplicate result: %+v", second)
	}
	if provider.Calls() != 1 {
		t.Fatalf("provider calls = %d; want 1", provider.Calls())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("decision ledger not created: %v", err)
	}
}

func TestJSONLStorePersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "decisions.jsonl")
	store, err := OpenJSONLStore(path)
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeProvider{snapshot: schedulerSnapshot()}
	runner := newTestRunner(t, provider, fixedCalendar(true), store)
	if _, err := runner.RunAt(context.Background(), schedulerTime(18, 15, 10, 5)); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenJSONLStore(path)
	if err != nil {
		t.Fatal(err)
	}
	key := DecisionKey("RELIANCE", schedulerTime(18, 15, 10, 5))
	exists, err := reopened.Has(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("expected decision key to survive store reopen")
	}
}

func TestNotTradingDayDoesNotRequestSnapshots(t *testing.T) {
	provider := &fakeProvider{snapshot: schedulerSnapshot()}
	store, err := OpenJSONLStore(filepath.Join(t.TempDir(), "decisions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	runner := newTestRunner(t, provider, fixedCalendar(false), store)
	result, err := runner.RunAt(context.Background(), schedulerTime(19, 15, 10, 1))
	if err != nil {
		t.Fatal(err)
	}
	if result.TradingDay {
		t.Fatal("expected non-trading day")
	}
	if provider.Calls() != 0 {
		t.Fatal("provider must not be called on a non-trading day")
	}
}

func TestProviderFailureIsNotPersistedAndCanRetry(t *testing.T) {
	provider := &fakeProvider{snapshot: schedulerSnapshot(), err: errors.New("quote unavailable")}
	store, err := OpenJSONLStore(filepath.Join(t.TempDir(), "decisions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	runner := newTestRunner(t, provider, fixedCalendar(true), store)
	now := schedulerTime(18, 15, 10, 1)
	first, err := runner.RunAt(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Results[0].Error == "" {
		t.Fatal("expected provider error")
	}
	provider.err = nil
	second, err := runner.RunAt(context.Background(), now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if second.Results[0].Status != StatusSaved {
		t.Fatalf("retry result: %+v", second.Results[0])
	}
}

func TestRunnerRejectsDuplicateInstrumentConfiguration(t *testing.T) {
	store, err := OpenJSONLStore(filepath.Join(t.TempDir(), "decisions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewRunner([]string{"RELIANCE", "reliance"}, &fakeProvider{}, fixedCalendar(true), store)
	if err == nil {
		t.Fatal("expected duplicate instrument error")
	}
}

func TestDecisionKeyUsesMarketDateAndNormalizesSymbol(t *testing.T) {
	key := DecisionKey(" reliance ", schedulerTime(18, 15, 10, 5).UTC())
	if key != "RELIANCE|2026-12-18|15:10" {
		t.Fatalf("unexpected decision key %q", key)
	}
}
