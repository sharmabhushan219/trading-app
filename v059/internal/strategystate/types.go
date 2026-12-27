// Package strategystate provides durable, versioned state and processing
// checkpoints for offline strategy simulations. It never submits orders.
package strategystate

import (
	"context"
	"encoding/json"
	"time"

	"trading-gate-offline-data-proof/internal/replay"
)

// Lifecycle is the state of one strategy instance, not the state of a trade.
type Lifecycle string

const (
	Created   Lifecycle = "created"
	Running   Lifecycle = "running"
	Paused    Lifecycle = "paused"
	Completed Lifecycle = "completed"
	Faulted   Lifecycle = "faulted"
)

// Snapshot is the latest durable state for one strategy instance.
// State is application-defined JSON with its own schema version.
type Snapshot struct {
	Key                string          `json:"key"`
	StrategyName       string          `json:"strategy_name"`
	StateSchemaVersion int             `json:"state_schema_version"`
	Version            uint64          `json:"version"`
	Status             Lifecycle       `json:"status"`
	State              json.RawMessage `json:"state"`
	LastBatchSequence  int             `json:"last_batch_sequence"`
	LastAvailableAt    time.Time       `json:"last_available_at,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	ReplayFingerprint  string          `json:"replay_fingerprint,omitempty"`
}

// JournalEntry records one lifecycle transition or one committed event batch.
// Outputs are inert JSON records (for example, simulated signal candidates),
// not orders or broker instructions.
type JournalEntry struct {
	ID               string            `json:"id"`
	Key              string            `json:"key"`
	Kind             string            `json:"kind"`
	Version          uint64            `json:"version"`
	FromStatus       Lifecycle         `json:"from_status,omitempty"`
	ToStatus         Lifecycle         `json:"to_status,omitempty"`
	BatchSequence    int               `json:"batch_sequence,omitempty"`
	AvailableAt      time.Time         `json:"available_at,omitempty"`
	EventCount       int               `json:"event_count,omitempty"`
	BatchFingerprint string            `json:"batch_fingerprint,omitempty"`
	Reason           string            `json:"reason,omitempty"`
	StateSHA256      string            `json:"state_sha256"`
	Outputs          []json.RawMessage `json:"outputs,omitempty"`
	RecordedAt       time.Time         `json:"recorded_at"`
}

const (
	JournalCreated    = "created"
	JournalTransition = "lifecycle_transition"
	JournalBatch      = "batch_processed"
)

// Processor is a deterministic, side-effect-free state transition function.
// It receives the prior serialized state and one complete availability batch,
// then returns the next state plus inert outputs to persist atomically.
// Implementations must not make network calls or perform external side effects.
type Processor interface {
	Name() string
	Process(context.Context, json.RawMessage, replay.EventBatch) (json.RawMessage, []json.RawMessage, error)
}

// Store persists snapshots and their append-only journal records atomically.
type Store interface {
	Create(context.Context, Snapshot, JournalEntry) error
	Load(context.Context, string) (Snapshot, error)
	Commit(context.Context, uint64, Snapshot, JournalEntry) error
	Journal(context.Context, string) ([]JournalEntry, error)
}
