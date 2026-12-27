package strategystate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/strategyruntime"
)

var (
	ErrNotFound          = errors.New("strategy state not found")
	ErrAlreadyExists     = errors.New("strategy state already exists")
	ErrVersionConflict   = errors.New("strategy state version conflict")
	ErrAlreadyProcessed  = errors.New("event batch already processed")
	ErrInvalidTransition = errors.New("invalid strategy lifecycle transition")
	ErrNotRunning        = errors.New("strategy instance is not running")
)

// Manager coordinates validated state transitions and batch checkpoints.
type Manager struct {
	store Store
	clock func() time.Time
}

func NewManager(store Store) (*Manager, error) {
	if store == nil {
		return nil, errors.New("strategy state store must not be nil")
	}
	return &Manager{store: store, clock: time.Now}, nil
}

// SetClock is intended for deterministic tests and offline simulations.
func (m *Manager) SetClock(clock func() time.Time) error {
	if clock == nil {
		return errors.New("clock must not be nil")
	}
	m.clock = clock
	return nil
}

func (m *Manager) Create(ctx context.Context, key, strategyName string, stateSchemaVersion int, initialState json.RawMessage) (Snapshot, error) {
	if err := checkContext(ctx); err != nil {
		return Snapshot{}, err
	}
	key = strings.TrimSpace(key)
	strategyName = strings.TrimSpace(strategyName)
	if key == "" || strategyName == "" {
		return Snapshot{}, errors.New("strategy key and name must not be empty")
	}
	if stateSchemaVersion < 1 {
		return Snapshot{}, errors.New("state schema version must be positive")
	}
	state, err := normalizeJSON(initialState)
	if err != nil {
		return Snapshot{}, fmt.Errorf("initial state: %w", err)
	}
	now := m.clock().UTC()
	snapshot := Snapshot{
		Key: key, StrategyName: strategyName, StateSchemaVersion: stateSchemaVersion,
		Version: 1, Status: Created, State: state, CreatedAt: now, UpdatedAt: now,
	}
	entry := JournalEntry{
		ID: journalID(key, "create", 1, time.Time{}), Key: key, Kind: JournalCreated,
		Version: 1, ToStatus: Created, StateSHA256: hashState(state), RecordedAt: now,
	}
	if err := m.store.Create(ctx, snapshot, entry); err != nil {
		return Snapshot{}, err
	}
	return cloneSnapshot(snapshot), nil
}

func (m *Manager) Load(ctx context.Context, key string) (Snapshot, error) {
	if err := checkContext(ctx); err != nil {
		return Snapshot{}, err
	}
	s, err := m.store.Load(ctx, key)
	if err != nil {
		return Snapshot{}, err
	}
	return cloneSnapshot(s), nil
}

func (m *Manager) Journal(ctx context.Context, key string) ([]JournalEntry, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	return m.store.Journal(ctx, key)
}

func (m *Manager) Start(ctx context.Context, key, reason string) (Snapshot, error) {
	return m.transitionFrom(ctx, key, Created, Running, reason)
}
func (m *Manager) Pause(ctx context.Context, key, reason string) (Snapshot, error) {
	return m.transitionFrom(ctx, key, Running, Paused, reason)
}
func (m *Manager) Resume(ctx context.Context, key, reason string) (Snapshot, error) {
	return m.transitionFrom(ctx, key, Paused, Running, reason)
}
func (m *Manager) Complete(ctx context.Context, key, reason string) (Snapshot, error) {
	return m.transition(ctx, key, Completed, reason)
}
func (m *Manager) Fail(ctx context.Context, key, reason string) (Snapshot, error) {
	if strings.TrimSpace(reason) == "" {
		return Snapshot{}, errors.New("failure reason must not be empty")
	}
	return m.transition(ctx, key, Faulted, reason)
}

func (m *Manager) transitionFrom(ctx context.Context, key string, expected Lifecycle, to Lifecycle, reason string) (Snapshot, error) {
	current, err := m.store.Load(ctx, key)
	if err != nil {
		return Snapshot{}, err
	}
	if current.Status != expected {
		return Snapshot{}, fmt.Errorf("%w: expected source status %s, found %s", ErrInvalidTransition, expected, current.Status)
	}
	return m.commitTransition(ctx, current, to, reason)
}

func (m *Manager) transition(ctx context.Context, key string, to Lifecycle, reason string) (Snapshot, error) {
	if err := checkContext(ctx); err != nil {
		return Snapshot{}, err
	}
	current, err := m.store.Load(ctx, key)
	if err != nil {
		return Snapshot{}, err
	}
	return m.commitTransition(ctx, current, to, reason)
}

func (m *Manager) commitTransition(ctx context.Context, current Snapshot, to Lifecycle, reason string) (Snapshot, error) {
	if err := checkContext(ctx); err != nil {
		return Snapshot{}, err
	}
	if !transitionAllowed(current.Status, to) {
		return Snapshot{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, current.Status, to)
	}
	now := m.clock().UTC()
	next := cloneSnapshot(current)
	next.Version++
	next.Status = to
	next.UpdatedAt = now
	entry := JournalEntry{
		ID: journalID(current.Key, "transition", next.Version, time.Time{}), Key: current.Key,
		Kind: JournalTransition, Version: next.Version, FromStatus: current.Status,
		ToStatus: to, Reason: strings.TrimSpace(reason), StateSHA256: hashState(next.State), RecordedAt: now,
	}
	if err := m.store.Commit(ctx, current.Version, next, entry); err != nil {
		return Snapshot{}, err
	}
	return cloneSnapshot(next), nil
}

// ProcessBatch evaluates one complete causal batch and atomically commits the
// resulting state plus outputs. Reprocessing an already committed batch is
// rejected before invoking the processor.
func (m *Manager) ProcessBatch(ctx context.Context, key string, batch replay.EventBatch, processor Processor) (Snapshot, []json.RawMessage, error) {
	if err := checkContext(ctx); err != nil {
		return Snapshot{}, nil, err
	}
	if processor == nil {
		return Snapshot{}, nil, errors.New("strategy processor must not be nil")
	}
	current, err := m.store.Load(ctx, key)
	if err != nil {
		return Snapshot{}, nil, err
	}
	if current.Status != Running {
		return Snapshot{}, nil, ErrNotRunning
	}
	if err := validateBatch(batch); err != nil {
		return Snapshot{}, nil, err
	}
	batchFingerprint, err := strategyruntime.BatchFingerprint(batch)
	if err != nil {
		return Snapshot{}, nil, fmt.Errorf("fingerprint event batch: %w", err)
	}
	if batch.Sequence <= current.LastBatchSequence || (!current.LastAvailableAt.IsZero() && !batch.AvailableAt.After(current.LastAvailableAt)) {
		return Snapshot{}, nil, ErrAlreadyProcessed
	}
	if strings.TrimSpace(processor.Name()) == "" || processor.Name() != current.StrategyName {
		return Snapshot{}, nil, fmt.Errorf("processor name %q does not match strategy instance %q", processor.Name(), current.StrategyName)
	}

	nextState, outputs, err := processor.Process(ctx, cloneJSON(current.State), cloneBatch(batch))
	if err != nil {
		return Snapshot{}, nil, fmt.Errorf("process batch: %w", err)
	}
	nextState, err = normalizeJSON(nextState)
	if err != nil {
		return Snapshot{}, nil, fmt.Errorf("processor returned invalid state: %w", err)
	}
	for i, output := range outputs {
		if !json.Valid(output) {
			return Snapshot{}, nil, fmt.Errorf("processor output %d is not valid JSON", i)
		}
	}

	now := m.clock().UTC()
	next := cloneSnapshot(current)
	next.Version++
	next.State = nextState
	next.LastBatchSequence = batch.Sequence
	next.LastAvailableAt = batch.AvailableAt
	next.UpdatedAt = now
	copiedOutputs := cloneRawMessages(outputs)
	entry := JournalEntry{
		ID: journalID(key, "batch", uint64(batch.Sequence), batch.AvailableAt), Key: key,
		Kind: JournalBatch, Version: next.Version, BatchSequence: batch.Sequence,
		AvailableAt: batch.AvailableAt, EventCount: len(batch.Events),
		StateSHA256: hashState(nextState), Outputs: copiedOutputs, RecordedAt: now, BatchFingerprint: batchFingerprint,
	}
	if err := m.store.Commit(ctx, current.Version, next, entry); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			latest, loadErr := m.store.Load(ctx, key)
			if loadErr == nil && latest.LastBatchSequence >= batch.Sequence && latest.LastAvailableAt.Equal(batch.AvailableAt) {
				return Snapshot{}, nil, ErrAlreadyProcessed
			}
		}
		return Snapshot{}, nil, err
	}
	return cloneSnapshot(next), cloneRawMessages(copiedOutputs), nil
}

func validateBatch(batch replay.EventBatch) error {
	if batch.Sequence < 1 {
		return errors.New("event batch sequence must be positive")
	}
	if batch.AvailableAt.IsZero() {
		return errors.New("event batch availability time must not be zero")
	}
	if len(batch.Events) == 0 {
		return errors.New("event batch must contain at least one event")
	}
	seenSequences := make(map[int]struct{}, len(batch.Events))
	for i, event := range batch.Events {
		if event.Sequence < 1 {
			return fmt.Errorf("event %d sequence must be positive", i)
		}
		if _, exists := seenSequences[event.Sequence]; exists {
			return fmt.Errorf("event sequence %d is duplicated within batch", event.Sequence)
		}
		seenSequences[event.Sequence] = struct{}{}
		if event.AvailableAt.IsZero() || !event.AvailableAt.Equal(batch.AvailableAt) {
			return fmt.Errorf("event %d availability does not match batch availability", i)
		}
		if event.Timestamp.IsZero() || !event.Timestamp.Equal(event.Candle.Timestamp) || !event.AvailableAt.After(event.Timestamp) {
			return fmt.Errorf("event %d has invalid candle/availability times", i)
		}
		if err := marketdata.ValidateCandle(event.Candle); err != nil {
			return fmt.Errorf("event %d candle is invalid: %w", i, err)
		}
	}
	return nil
}

func transitionAllowed(from, to Lifecycle) bool {
	switch from {
	case Created:
		return to == Running || to == Faulted
	case Running:
		return to == Paused || to == Completed || to == Faulted
	case Paused:
		return to == Running || to == Completed || to == Faulted
	default:
		return false
	}
}

func journalID(key, kind string, sequence uint64, at time.Time) string {
	if at.IsZero() {
		return fmt.Sprintf("%s|%s|%d", key, kind, sequence)
	}
	return fmt.Sprintf("%s|%s|%d|%s", key, kind, sequence, at.UTC().Format(time.RFC3339Nano))
}

func normalizeJSON(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if !json.Valid(raw) {
		return nil, errors.New("must be valid JSON")
	}
	return append(json.RawMessage(nil), raw...), nil
}

func hashState(raw json.RawMessage) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	return ctx.Err()
}

func cloneSnapshot(in Snapshot) Snapshot {
	in.State = append(json.RawMessage(nil), in.State...)
	return in
}

func cloneJSON(in json.RawMessage) json.RawMessage {
	return append(json.RawMessage(nil), in...)
}

func cloneRawMessages(in []json.RawMessage) []json.RawMessage {
	out := make([]json.RawMessage, len(in))
	for i := range in {
		out[i] = cloneJSON(in[i])
	}
	return out
}

func cloneBatch(in replay.EventBatch) replay.EventBatch {
	out := in
	out.Events = make([]replay.Event, len(in.Events))
	for i, event := range in.Events {
		out.Events[i] = event
		out.Events[i].Candle = event.Candle
		if event.Candle.Bid != nil {
			value := *event.Candle.Bid
			out.Events[i].Candle.Bid = &value
		}
		if event.Candle.Ask != nil {
			value := *event.Candle.Ask
			out.Events[i].Candle.Ask = &value
		}
		if event.Instrument != nil {
			instrument := *event.Instrument
			out.Events[i].Instrument = &instrument
		}
	}
	return out
}
