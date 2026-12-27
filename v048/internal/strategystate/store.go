package strategystate

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxJournalLine = 16 << 20

type logRecord struct {
	Kind            string       `json:"kind"`
	ExpectedVersion uint64       `json:"expected_version,omitempty"`
	Snapshot        Snapshot     `json:"snapshot"`
	Entry           JournalEntry `json:"entry"`
}

type storeCore struct {
	mu        sync.RWMutex
	snapshots map[string]Snapshot
	journals  map[string][]JournalEntry
	ids       map[string]struct{}
	persist   func(logRecord) error
}

func newStoreCore(persist func(logRecord) error) *storeCore {
	return &storeCore{
		snapshots: make(map[string]Snapshot),
		journals:  make(map[string][]JournalEntry),
		ids:       make(map[string]struct{}),
		persist:   persist,
	}
}

// MemoryStore is a concurrency-safe in-memory implementation useful for unit
// tests and deterministic simulations that do not need restart recovery.
type MemoryStore struct{ core *storeCore }

func NewMemoryStore() *MemoryStore { return &MemoryStore{core: newStoreCore(nil)} }

func (s *MemoryStore) Create(ctx context.Context, snapshot Snapshot, entry JournalEntry) error {
	return s.core.create(ctx, snapshot, entry)
}
func (s *MemoryStore) Load(ctx context.Context, key string) (Snapshot, error) {
	return s.core.load(ctx, key)
}
func (s *MemoryStore) Commit(ctx context.Context, expected uint64, snapshot Snapshot, entry JournalEntry) error {
	return s.core.commit(ctx, expected, snapshot, entry)
}
func (s *MemoryStore) Journal(ctx context.Context, key string) ([]JournalEntry, error) {
	return s.core.journal(ctx, key)
}

// FileStore is an append-only JSONL store. Each line contains one complete
// state snapshot and its journal entry, so state and checkpoint are committed
// together. It fsyncs every record and fails closed on malformed/truncated logs.
type FileStore struct {
	core *storeCore
	file *os.File
}

func OpenFileStore(path string) (*FileStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("state journal path must not be empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create state journal directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return nil, fmt.Errorf("open state journal: %w", err)
	}
	store := &FileStore{file: f}
	store.core = newStoreCore(store.appendRecord)
	if err := store.loadLog(); err != nil {
		_ = f.Close()
		return nil, err
	}
	return store, nil
}

func (s *FileStore) Create(ctx context.Context, snapshot Snapshot, entry JournalEntry) error {
	return s.core.create(ctx, snapshot, entry)
}
func (s *FileStore) Load(ctx context.Context, key string) (Snapshot, error) {
	return s.core.load(ctx, key)
}
func (s *FileStore) Commit(ctx context.Context, expected uint64, snapshot Snapshot, entry JournalEntry) error {
	return s.core.commit(ctx, expected, snapshot, entry)
}
func (s *FileStore) Journal(ctx context.Context, key string) ([]JournalEntry, error) {
	return s.core.journal(ctx, key)
}
func (s *FileStore) Close() error {
	s.core.mu.Lock()
	defer s.core.mu.Unlock()
	if s.file == nil {
		return nil
	}
	err := s.file.Close()
	s.file = nil
	return err
}

func (s *FileStore) appendRecord(record logRecord) error {
	if s.file == nil {
		return errors.New("state journal is closed")
	}
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode state journal record: %w", err)
	}
	data = append(data, '\n')
	n, err := s.file.Write(data)
	if err != nil {
		return fmt.Errorf("append state journal record: %w", err)
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	if err := s.file.Sync(); err != nil {
		return fmt.Errorf("sync state journal: %w", err)
	}
	return nil
}

func (s *FileStore) loadLog() error {
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind state journal: %w", err)
	}
	scanner := bufio.NewScanner(s.file)
	scanner.Buffer(make([]byte, 64*1024), maxJournalLine)
	line := 0
	for scanner.Scan() {
		line++
		var record logRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			return fmt.Errorf("decode state journal line %d: %w", line, err)
		}
		if err := s.core.applyRecovered(record); err != nil {
			return fmt.Errorf("recover state journal line %d: %w", line, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read state journal: %w", err)
	}
	if _, err := s.file.Seek(0, io.SeekEnd); err != nil {
		return fmt.Errorf("seek state journal end: %w", err)
	}
	return nil
}

func (c *storeCore) create(ctx context.Context, snapshot Snapshot, entry JournalEntry) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.snapshots[snapshot.Key]; exists {
		return ErrAlreadyExists
	}
	if _, exists := c.ids[entry.ID]; exists {
		return ErrAlreadyProcessed
	}
	if err := validateCreate(snapshot, entry); err != nil {
		return err
	}
	record := logRecord{Kind: "create", Snapshot: cloneSnapshot(snapshot), Entry: cloneEntry(entry)}
	if c.persist != nil {
		if err := c.persist(record); err != nil {
			return err
		}
	}
	c.applyCreate(snapshot, entry)
	return nil
}

func (c *storeCore) load(ctx context.Context, key string) (Snapshot, error) {
	if err := contextErr(ctx); err != nil {
		return Snapshot{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	snapshot, ok := c.snapshots[key]
	if !ok {
		return Snapshot{}, ErrNotFound
	}
	return cloneSnapshot(snapshot), nil
}

func (c *storeCore) commit(ctx context.Context, expected uint64, snapshot Snapshot, entry JournalEntry) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	current, ok := c.snapshots[snapshot.Key]
	if !ok {
		return ErrNotFound
	}
	if current.Version != expected {
		return ErrVersionConflict
	}
	if _, exists := c.ids[entry.ID]; exists {
		return ErrAlreadyProcessed
	}
	if err := validateCommit(current, snapshot, entry); err != nil {
		return err
	}
	record := logRecord{Kind: "commit", ExpectedVersion: expected, Snapshot: cloneSnapshot(snapshot), Entry: cloneEntry(entry)}
	if c.persist != nil {
		if err := c.persist(record); err != nil {
			return err
		}
	}
	c.applyCommit(snapshot, entry)
	return nil
}

func (c *storeCore) journal(ctx context.Context, key string) ([]JournalEntry, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if _, ok := c.snapshots[key]; !ok {
		return nil, ErrNotFound
	}
	entries := c.journals[key]
	out := make([]JournalEntry, len(entries))
	for i := range entries {
		out[i] = cloneEntry(entries[i])
	}
	return out, nil
}

func (c *storeCore) applyRecovered(record logRecord) error {
	switch record.Kind {
	case "create":
		if _, exists := c.snapshots[record.Snapshot.Key]; exists {
			return ErrAlreadyExists
		}
		if _, exists := c.ids[record.Entry.ID]; exists {
			return ErrAlreadyProcessed
		}
		if err := validateCreate(record.Snapshot, record.Entry); err != nil {
			return err
		}
		c.applyCreate(record.Snapshot, record.Entry)
	case "commit":
		current, ok := c.snapshots[record.Snapshot.Key]
		if !ok {
			return ErrNotFound
		}
		if current.Version != record.ExpectedVersion {
			return ErrVersionConflict
		}
		if _, exists := c.ids[record.Entry.ID]; exists {
			return ErrAlreadyProcessed
		}
		if err := validateCommit(current, record.Snapshot, record.Entry); err != nil {
			return err
		}
		c.applyCommit(record.Snapshot, record.Entry)
	default:
		return fmt.Errorf("unknown record kind %q", record.Kind)
	}
	return nil
}

func (c *storeCore) applyCreate(snapshot Snapshot, entry JournalEntry) {
	c.snapshots[snapshot.Key] = cloneSnapshot(snapshot)
	c.journals[snapshot.Key] = append(c.journals[snapshot.Key], cloneEntry(entry))
	c.ids[entry.ID] = struct{}{}
}
func (c *storeCore) applyCommit(snapshot Snapshot, entry JournalEntry) {
	c.snapshots[snapshot.Key] = cloneSnapshot(snapshot)
	c.journals[snapshot.Key] = append(c.journals[snapshot.Key], cloneEntry(entry))
	c.ids[entry.ID] = struct{}{}
}

func validateCreate(s Snapshot, e JournalEntry) error {
	if strings.TrimSpace(s.Key) == "" || strings.TrimSpace(s.StrategyName) == "" {
		return errors.New("snapshot key and strategy name must not be empty")
	}
	if s.StateSchemaVersion < 1 || s.Version != 1 || s.Status != Created || s.LastBatchSequence != 0 || !s.LastAvailableAt.IsZero() {
		return errors.New("new snapshot must have schema version >= 1, version 1, created status, and no batch checkpoint")
	}
	if !json.Valid(s.State) || s.CreatedAt.IsZero() || s.UpdatedAt.IsZero() || s.UpdatedAt.Before(s.CreatedAt) {
		return errors.New("new snapshot has invalid state or timestamps")
	}
	if e.ID != journalID(s.Key, "create", 1, time.Time{}) || e.Key != s.Key || e.Kind != JournalCreated || e.Version != 1 || e.ToStatus != Created || e.StateSHA256 != hashState(s.State) || e.RecordedAt.IsZero() || !e.RecordedAt.Equal(s.UpdatedAt) {
		return errors.New("invalid creation journal entry")
	}
	return nil
}

func validateCommit(current, next Snapshot, e JournalEntry) error {
	if next.Key != current.Key || next.StrategyName != current.StrategyName || next.StateSchemaVersion != current.StateSchemaVersion || !next.CreatedAt.Equal(current.CreatedAt) {
		return errors.New("snapshot identity, creation time, and state schema cannot change during commit")
	}
	if next.Version != current.Version+1 {
		return errors.New("snapshot version must increment by exactly one")
	}
	if !json.Valid(next.State) || next.UpdatedAt.Before(current.UpdatedAt) || next.UpdatedAt.IsZero() {
		return errors.New("next snapshot has invalid state or update timestamp")
	}
	if e.Key != next.Key || e.Version != next.Version || e.StateSHA256 != hashState(next.State) || e.RecordedAt.IsZero() || !e.RecordedAt.Equal(next.UpdatedAt) {
		return errors.New("journal entry does not match next snapshot")
	}
	switch e.Kind {
	case JournalTransition:
		if e.ID != journalID(next.Key, "transition", next.Version, time.Time{}) {
			return errors.New("lifecycle journal ID is not deterministic")
		}
		if !transitionAllowed(current.Status, next.Status) || e.FromStatus != current.Status || e.ToStatus != next.Status {
			return ErrInvalidTransition
		}
		if next.LastBatchSequence != current.LastBatchSequence || !next.LastAvailableAt.Equal(current.LastAvailableAt) {
			return errors.New("lifecycle transition cannot change batch checkpoint")
		}
	case JournalBatch:
		if e.ID != journalID(next.Key, "batch", uint64(e.BatchSequence), e.AvailableAt) {
			return errors.New("batch journal ID is not deterministic")
		}
		if current.Status != Running || next.Status != Running {
			return ErrNotRunning
		}
		if e.BatchSequence <= current.LastBatchSequence || next.LastBatchSequence != e.BatchSequence {
			return ErrAlreadyProcessed
		}
		if e.AvailableAt.IsZero() || !next.LastAvailableAt.Equal(e.AvailableAt) || (!current.LastAvailableAt.IsZero() && !e.AvailableAt.After(current.LastAvailableAt)) {
			return errors.New("batch availability must advance monotonically")
		}
		if e.EventCount < 1 {
			return errors.New("batch journal entry must contain at least one event")
		}
	default:
		return fmt.Errorf("unsupported journal entry kind %q", e.Kind)
	}
	for i, output := range e.Outputs {
		if !json.Valid(output) {
			return fmt.Errorf("journal output %d is invalid JSON", i)
		}
	}
	return nil
}

func cloneEntry(in JournalEntry) JournalEntry {
	in.Outputs = cloneRawMessages(in.Outputs)
	return in
}

func contextErr(ctx context.Context) error {
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	return ctx.Err()
}
