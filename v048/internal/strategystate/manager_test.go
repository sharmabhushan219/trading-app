package strategystate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

type testProcessor struct {
	name  string
	calls atomic.Int32
	fail  bool
}

func (p *testProcessor) Name() string { return p.name }
func (p *testProcessor) Process(_ context.Context, previous json.RawMessage, batch replay.EventBatch) (json.RawMessage, []json.RawMessage, error) {
	p.calls.Add(1)
	if p.fail {
		return nil, nil, errors.New("intentional processor failure")
	}
	var state struct {
		Processed int `json:"processed"`
	}
	if len(previous) > 0 {
		if err := json.Unmarshal(previous, &state); err != nil {
			return nil, nil, err
		}
	}
	state.Processed += len(batch.Events)
	next, err := json.Marshal(state)
	if err != nil {
		return nil, nil, err
	}
	output, _ := json.Marshal(map[string]any{
		"kind": "observation_recorded", "batch": batch.Sequence,
		"event_count": len(batch.Events), "available_at": batch.AvailableAt,
	})
	return next, []json.RawMessage{output}, nil
}

func testManager(t *testing.T, store Store) *Manager {
	t.Helper()
	m, err := NewManager(store)
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.Date(2026, 12, 18, 9, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	if err := m.SetClock(func() time.Time { return fixed }); err != nil {
		t.Fatal(err)
	}
	return m
}

func createRunning(t *testing.T, m *Manager, key, strategyName string) Snapshot {
	t.Helper()
	ctx := context.Background()
	s, err := m.Create(ctx, key, strategyName, 1, json.RawMessage(`{"processed":0}`))
	if err != nil {
		t.Fatal(err)
	}
	s, err = m.Start(ctx, key, "start offline simulation")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func sampleBatch(sequence int, availableAt time.Time) replay.EventBatch {
	start := availableAt.Add(-time.Minute)
	candle := marketdata.Candle{
		Instrument: "SYNTH_NIFTY", Interval: "1m", Timestamp: start,
		Open: 100, High: 102, Low: 99, Close: 101, Volume: 10,
	}
	instrument := &instruments.Instrument{
		Provider:      "test",
		Exchange:      "NSE",
		Segment:       "CASH",
		TradingSymbol: "SYNTH_NIFTY",
		Token:         "TEST-001",
		Type:          instruments.TypeEquity,
		LotSize:       1,
		TickSize:      0.05,
	}
	return replay.EventBatch{
		Sequence: sequence, AvailableAt: availableAt,
		Events: []replay.Event{{Sequence: sequence, Timestamp: start, AvailableAt: availableAt, Instrument: instrument, Candle: candle}},
	}
}

func TestCreateStartAndProcessBatch(t *testing.T) {
	m := testManager(t, NewMemoryStore())
	createRunning(t, m, "nifty-demo", "nifty-pattern-demo")
	processor := &testProcessor{name: "nifty-pattern-demo"}
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	got, outputs, err := m.ProcessBatch(context.Background(), "nifty-demo", sampleBatch(1, available), processor)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != Running || got.Version != 3 || got.LastBatchSequence != 1 {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
	if len(outputs) != 1 || processor.calls.Load() != 1 {
		t.Fatalf("outputs=%d processor calls=%d", len(outputs), processor.calls.Load())
	}
	var state map[string]int
	if err := json.Unmarshal(got.State, &state); err != nil {
		t.Fatal(err)
	}
	if state["processed"] != 1 {
		t.Fatalf("processed=%d, want 1", state["processed"])
	}
	journal, err := m.Journal(context.Background(), "nifty-demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(journal) != 3 || journal[2].Kind != JournalBatch || journal[2].EventCount != 1 {
		t.Fatalf("unexpected journal: %+v", journal)
	}
}

func TestDuplicateBatchIsRejectedBeforeProcessorRuns(t *testing.T) {
	m := testManager(t, NewMemoryStore())
	createRunning(t, m, "nifty-demo", "nifty-pattern-demo")
	processor := &testProcessor{name: "nifty-pattern-demo"}
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	batch := sampleBatch(1, available)
	if _, _, err := m.ProcessBatch(context.Background(), "nifty-demo", batch, processor); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.ProcessBatch(context.Background(), "nifty-demo", batch, processor); !errors.Is(err, ErrAlreadyProcessed) {
		t.Fatalf("expected ErrAlreadyProcessed, got %v", err)
	}
	if processor.calls.Load() != 1 {
		t.Fatalf("duplicate batch invoked processor; calls=%d", processor.calls.Load())
	}
}

func TestLifecycleTransitionsAndTerminalStates(t *testing.T) {
	m := testManager(t, NewMemoryStore())
	if _, err := m.Create(context.Background(), "stock-demo", "stock-ath-demo", 1, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Pause(context.Background(), "stock-demo", "invalid pause"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("pause before start: %v", err)
	}
	if _, err := m.Start(context.Background(), "stock-demo", "start"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Pause(context.Background(), "stock-demo", "operator pause in simulation"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Resume(context.Background(), "stock-demo", "resume"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Complete(context.Background(), "stock-demo", "simulation finished"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Resume(context.Background(), "stock-demo", "should fail"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected terminal state rejection, got %v", err)
	}
}

func TestPausedInstanceCannotProcessBatch(t *testing.T) {
	m := testManager(t, NewMemoryStore())
	createRunning(t, m, "paused-demo", "demo")
	if _, err := m.Pause(context.Background(), "paused-demo", "pause"); err != nil {
		t.Fatal(err)
	}
	processor := &testProcessor{name: "demo"}
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	if _, _, err := m.ProcessBatch(context.Background(), "paused-demo", sampleBatch(1, available), processor); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("expected ErrNotRunning, got %v", err)
	}
	if processor.calls.Load() != 0 {
		t.Fatal("paused strategy processor must not run")
	}
}

func TestProcessorFailureDoesNotCommitState(t *testing.T) {
	m := testManager(t, NewMemoryStore())
	before := createRunning(t, m, "failure-demo", "demo")
	processor := &testProcessor{name: "demo", fail: true}
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	if _, _, err := m.ProcessBatch(context.Background(), "failure-demo", sampleBatch(1, available), processor); err == nil {
		t.Fatal("expected processor error")
	}
	after, err := m.Load(context.Background(), "failure-demo")
	if err != nil {
		t.Fatal(err)
	}
	if after.Version != before.Version || after.LastBatchSequence != 0 || string(after.State) != string(before.State) {
		t.Fatalf("failed processing changed persisted state: before=%+v after=%+v", before, after)
	}
}

func TestProcessorMustMatchInstanceName(t *testing.T) {
	m := testManager(t, NewMemoryStore())
	createRunning(t, m, "name-demo", "expected")
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	processor := &testProcessor{name: "different"}
	if _, _, err := m.ProcessBatch(context.Background(), "name-demo", sampleBatch(1, available), processor); err == nil {
		t.Fatal("expected processor identity mismatch")
	}
	if processor.calls.Load() != 0 {
		t.Fatal("mismatched processor must not run")
	}
}

func TestFileStoreRecoversSnapshotAndJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "strategy.jsonl")
	store, err := OpenFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	m := testManager(t, store)
	createRunning(t, m, "durable-demo", "durable")
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	if _, _, err := m.ProcessBatch(context.Background(), "durable-demo", sampleBatch(1, available), &testProcessor{name: "durable"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	recovered, err := reopened.Load(context.Background(), "durable-demo")
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Version != 3 || recovered.LastBatchSequence != 1 || recovered.Status != Running {
		t.Fatalf("unexpected recovered snapshot: %+v", recovered)
	}
	journal, err := reopened.Journal(context.Background(), "durable-demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(journal) != 3 {
		t.Fatalf("recovered journal entries=%d, want 3", len(journal))
	}
	if journal[2].BatchFingerprint == "" {
		t.Fatal("recovered batch journal entry has no fingerprint")
	}
}

func TestFileStoreFailsClosedOnCorruptJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "corrupt.jsonl")
	if err := os.WriteFile(path, []byte(`{"kind":"create"`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileStore(path); err == nil {
		t.Fatal("expected corrupt journal to be rejected")
	}
}

func TestConcurrentDuplicateBatchCommitsOnlyOnce(t *testing.T) {
	store := NewMemoryStore()
	m1 := testManager(t, store)
	m2 := testManager(t, store)
	createRunning(t, m1, "concurrent-demo", "concurrent")
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	batch := sampleBatch(1, available)
	p1 := &testProcessor{name: "concurrent"}
	p2 := &testProcessor{name: "concurrent"}

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, item := range []struct {
		manager   *Manager
		processor *testProcessor
	}{{m1, p1}, {m2, p2}} {
		wg.Add(1)
		go func(manager *Manager, processor *testProcessor) {
			defer wg.Done()
			_, _, err := manager.ProcessBatch(context.Background(), "concurrent-demo", batch, processor)
			results <- err
		}(item.manager, item.processor)
	}
	wg.Wait()
	close(results)
	successes, duplicates := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrAlreadyProcessed):
			duplicates++
		default:
			t.Fatalf("unexpected concurrent result: %v", err)
		}
	}
	if successes != 1 || duplicates != 1 {
		t.Fatalf("successes=%d duplicates=%d, want 1 each", successes, duplicates)
	}
	final, err := m1.Load(context.Background(), "concurrent-demo")
	if err != nil {
		t.Fatal(err)
	}
	if final.Version != 3 || final.LastBatchSequence != 1 {
		t.Fatalf("batch committed more than once: %+v", final)
	}
}

func TestInvalidBatchAndInvalidProcessorOutputAreRejected(t *testing.T) {
	m := testManager(t, NewMemoryStore())
	createRunning(t, m, "invalid-demo", "demo")
	available := time.Date(2026, 12, 18, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	badBatch := sampleBatch(1, available)
	badBatch.Events[0].AvailableAt = available.Add(time.Second)
	if _, _, err := m.ProcessBatch(context.Background(), "invalid-demo", badBatch, &testProcessor{name: "demo"}); err == nil {
		t.Fatal("expected mismatched batch availability to be rejected")
	}
	invalidOutput := &fixedProcessor{name: "demo", state: json.RawMessage(`{}`), outputs: []json.RawMessage{json.RawMessage(`not-json`)}}
	if _, _, err := m.ProcessBatch(context.Background(), "invalid-demo", sampleBatch(1, available), invalidOutput); err == nil {
		t.Fatal("expected invalid processor output to be rejected")
	}
	snapshot, err := m.Load(context.Background(), "invalid-demo")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Version != 2 || snapshot.LastBatchSequence != 0 {
		t.Fatalf("invalid batch changed state: %+v", snapshot)
	}
}

type fixedProcessor struct {
	name    string
	state   json.RawMessage
	outputs []json.RawMessage
}

func (p *fixedProcessor) Name() string { return p.name }
func (p *fixedProcessor) Process(context.Context, json.RawMessage, replay.EventBatch) (json.RawMessage, []json.RawMessage, error) {
	return p.state, p.outputs, nil
}

func TestFileStoreRecoversLegacyJournalWithoutBatchFingerprint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.jsonl")

	store, err := OpenFileStore(path)
	if err != nil {
		t.Fatal(err)
	}

	m := testManager(t, store)
	createRunning(t, m, "legacy-demo", "legacy")

	available := time.Date(
		2026, 12, 18, 9, 16, 0, 0,
		time.FixedZone("IST", 19800),
	)

	if _, _, err := m.ProcessBatch(
		context.Background(),
		"legacy-demo",
		sampleBatch(1, available),
		&testProcessor{name: "legacy"},
	); err != nil {
		t.Fatal(err)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate an older JSONL file by removing the optional field
	// from every journal entry.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))

	for i, line := range lines {
		var record map[string]json.RawMessage
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatalf("decode record %d: %v", i, err)
		}

		var entry map[string]json.RawMessage
		if err := json.Unmarshal(record["entry"], &entry); err != nil {
			t.Fatalf("decode entry %d: %v", i, err)
		}

		delete(entry, "batch_fingerprint")

		record["entry"], err = json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}

		lines[i], err = json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
	}

	legacyData := append(bytes.Join(lines, []byte("\n")), '\n')
	if err := os.WriteFile(path, legacyData, 0600); err != nil {
		t.Fatal(err)
	}

	// The old journal must still recover successfully.
	reopened, err := OpenFileStore(path)
	if err != nil {
		t.Fatalf("legacy journal should recover: %v", err)
	}
	defer reopened.Close()

	recovered, err := reopened.Load(context.Background(), "legacy-demo")
	if err != nil {
		t.Fatal(err)
	}

	if recovered.LastBatchSequence != 1 {
		t.Fatalf("recovered sequence = %d, want 1", recovered.LastBatchSequence)
	}

	journal, err := reopened.Journal(context.Background(), "legacy-demo")
	if err != nil {
		t.Fatal(err)
	}

	if len(journal) != 3 {
		t.Fatalf("journal entries = %d, want 3", len(journal))
	}

	if journal[2].BatchFingerprint != "" {
		t.Fatal("legacy journal should have an empty batch fingerprint")
	}
}
