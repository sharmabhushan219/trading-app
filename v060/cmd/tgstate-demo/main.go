package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/strategystate"
)

const strategyName = "nifty-state-demo"

type demoState struct {
	Phase            string `json:"phase"`
	ProcessedBatches int    `json:"processed_batches"`
	ObservedEvents   int    `json:"observed_events"`
	LastAvailableAt  string `json:"last_available_at,omitempty"`
}

type demoProcessor struct{}

func (demoProcessor) Name() string { return strategyName }

func (demoProcessor) Process(_ context.Context, previous json.RawMessage, batch replay.EventBatch) (json.RawMessage, []json.RawMessage, error) {
	state := demoState{Phase: "waiting_for_setup"}
	if len(previous) != 0 {
		if err := json.Unmarshal(previous, &state); err != nil {
			return nil, nil, fmt.Errorf("decode prior state: %w", err)
		}
	}
	state.ProcessedBatches++
	state.ObservedEvents += len(batch.Events)
	state.LastAvailableAt = batch.AvailableAt.Format(time.RFC3339Nano)
	next, err := json.Marshal(state)
	if err != nil {
		return nil, nil, err
	}
	output, err := json.Marshal(map[string]any{
		"kind":           "offline_batch_observed",
		"batch_sequence": batch.Sequence,
		"event_count":    len(batch.Events),
		"available_at":   batch.AvailableAt,
	})
	if err != nil {
		return nil, nil, err
	}
	return next, []json.RawMessage{output}, nil
}

func main() {
	storePath := flag.String("store", "output/strategy-state-demo.jsonl", "append-only strategy state journal")
	key := flag.String("key", "nifty-state-demo-20261218", "strategy instance key")
	sequence := flag.Int("batch-sequence", 1, "synthetic event batch sequence")
	availableText := flag.String("available-at", "2026-12-18T09:16:00+05:30", "synthetic batch availability timestamp")
	flag.Parse()

	if *sequence < 1 {
		fatal("batch sequence must be positive")
	}
	availableAt, err := time.Parse(time.RFC3339Nano, *availableText)
	if err != nil {
		fatal("parse --available-at: %v", err)
	}
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		fatal("load Asia/Kolkata: %v", err)
	}
	availableAt = availableAt.In(location)

	store, err := strategystate.OpenFileStore(*storePath)
	if err != nil {
		fatal("open state store: %v", err)
	}
	defer store.Close()

	manager, err := strategystate.NewManager(store)
	if err != nil {
		fatal("create state manager: %v", err)
	}
	ctx := context.Background()
	snapshot, err := manager.Load(ctx, *key)
	if errors.Is(err, strategystate.ErrNotFound) {
		initial, _ := json.Marshal(demoState{Phase: "waiting_for_setup"})
		snapshot, err = manager.Create(ctx, *key, strategyName, 1, initial)
		if err != nil {
			fatal("create strategy state: %v", err)
		}
		snapshot, err = manager.Start(ctx, *key, "start offline state-management demonstration")
		if err != nil {
			fatal("start strategy state: %v", err)
		}
	} else if err != nil {
		fatal("load strategy state: %v", err)
	} else if snapshot.Status == strategystate.Created {
		snapshot, err = manager.Start(ctx, *key, "start offline state-management demonstration")
		if err != nil {
			fatal("start strategy state: %v", err)
		}
	} else if snapshot.Status == strategystate.Paused {
		snapshot, err = manager.Resume(ctx, *key, "resume offline state-management demonstration")
		if err != nil {
			fatal("resume strategy state: %v", err)
		}
	}

	start := availableAt.Add(-time.Minute)
	candle := marketdata.Candle{
		Instrument: "SYNTH_NIFTY50", Interval: "1m", Timestamp: start,
		Open: 26000, High: 26010, Low: 25995, Close: 26005, Volume: 1000,
	}
	batch := replay.EventBatch{
		Sequence: *sequence, AvailableAt: availableAt,
		Events: []replay.Event{{Sequence: 1, Timestamp: start, AvailableAt: availableAt, Candle: candle}},
	}

	fmt.Println("Strategy state demo: OFFLINE / SYNTHETIC / NO ORDERS")
	fmt.Printf("Store: %s\nKey: %s\n", *storePath, *key)
	updated, outputs, err := manager.ProcessBatch(ctx, *key, batch, demoProcessor{})
	if errors.Is(err, strategystate.ErrAlreadyProcessed) {
		latest, loadErr := manager.Load(ctx, *key)
		if loadErr != nil {
			fatal("load state after duplicate: %v", loadErr)
		}
		fmt.Println("Batch status: ALREADY_PROCESSED (no state or journal change)")
		printSnapshot(latest, manager, ctx, *key)
		return
	}
	if err != nil {
		fatal("process batch: %v", err)
	}
	fmt.Printf("Batch status: COMMITTED\nOutputs persisted: %d\n", len(outputs))
	printSnapshot(updated, manager, ctx, *key)
	fmt.Println("No broker connection, live data, orders, or real-money functionality is present.")
}

func printSnapshot(snapshot strategystate.Snapshot, manager *strategystate.Manager, ctx context.Context, key string) {
	journal, err := manager.Journal(ctx, key)
	if err != nil {
		fatal("read journal: %v", err)
	}
	fmt.Printf("Lifecycle: %s | State version: %d | Last batch: %d | Journal entries: %d\n", snapshot.Status, snapshot.Version, snapshot.LastBatchSequence, len(journal))
	fmt.Printf("State: %s\n", snapshot.State)
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
