// Package stockscheduler coordinates the once-per-session 15:10 IST stock
// decision. It is paper-only: it evaluates and persists decisions but never
// submits, modifies, or cancels broker orders.
package stockscheduler

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"trading-gate-offline-data-proof/internal/stockdecision"
)

var (
	ErrOutsideDecisionWindow = errors.New("current time is outside the 15:10 IST decision minute")
	ErrNotTradingDay         = errors.New("date is not an exchange trading day")
)

// SnapshotProvider supplies a consistent market/account snapshot for one
// instrument. A production implementation must obtain a current quote and
// position state from authorized, read-only sources; this package supplies no
// broker integration.
type SnapshotProvider interface {
	Snapshot(ctx context.Context, instrument string, observedAt time.Time) (stockdecision.Snapshot, error)
}

// TradingCalendar must use an authoritative exchange calendar. It receives
// the requested date in Asia/Kolkata. A weekday-only calendar is not sufficient
// for production because of exchange holidays and special sessions.
type TradingCalendar interface {
	IsTradingDay(ctx context.Context, date time.Time) (bool, error)
}

// DecisionStore provides durable idempotency. SaveIfAbsent must atomically
// persist a decision only when its key has not already been recorded.
type DecisionStore interface {
	Has(ctx context.Context, decisionKey string) (bool, error)
	SaveIfAbsent(ctx context.Context, decision stockdecision.Decision) (bool, error)
}

type Status string

const (
	StatusSaved          Status = "SAVED"
	StatusAlreadyHandled Status = "ALREADY_HANDLED"
	StatusNotTradingDay  Status = "NOT_TRADING_DAY"
)

type InstrumentResult struct {
	Instrument string                  `json:"instrument"`
	Status     Status                  `json:"status"`
	Decision   *stockdecision.Decision `json:"decision,omitempty"`
	Error      string                  `json:"error,omitempty"`
}

type RunResult struct {
	ObservedAt time.Time          `json:"observed_at"`
	TradingDay bool               `json:"trading_day"`
	Results    []InstrumentResult `json:"results"`
}

type Runner struct {
	instruments []string
	location    *time.Location
	provider    SnapshotProvider
	calendar    TradingCalendar
	store       DecisionStore
	mu          sync.Mutex
}

func NewRunner(instruments []string, provider SnapshotProvider, calendar TradingCalendar, store DecisionStore) (*Runner, error) {
	if len(instruments) == 0 {
		return nil, errors.New("at least one instrument is required")
	}
	if provider == nil {
		return nil, errors.New("snapshot provider is required")
	}
	if calendar == nil {
		return nil, errors.New("trading calendar is required")
	}
	if store == nil {
		return nil, errors.New("decision store is required")
	}
	location, err := time.LoadLocation(stockdecision.MarketTimezone)
	if err != nil {
		return nil, fmt.Errorf("load market timezone: %w", err)
	}

	seen := make(map[string]struct{}, len(instruments))
	normalized := make([]string, 0, len(instruments))
	for _, raw := range instruments {
		instrument := strings.ToUpper(strings.TrimSpace(raw))
		if instrument == "" {
			return nil, errors.New("instrument names must not be empty")
		}
		if _, exists := seen[instrument]; exists {
			return nil, fmt.Errorf("duplicate instrument %q", instrument)
		}
		seen[instrument] = struct{}{}
		normalized = append(normalized, instrument)
	}
	return &Runner{instruments: normalized, location: location, provider: provider, calendar: calendar, store: store}, nil
}

// RunAt evaluates every configured instrument once when called during the
// 15:10:00-15:10:59 Asia/Kolkata minute on a trading day. Calls outside that
// minute are rejected. Persisted decision keys prevent a second decision for
// the same instrument/date after retries or application restarts.
//
// The caller is responsible for invoking RunAt from a clock/ticker and for
// supplying an authoritative trading calendar and snapshot provider.
func (r *Runner) RunAt(ctx context.Context, now time.Time) (RunResult, error) {
	if ctx == nil {
		return RunResult{}, errors.New("context must not be nil")
	}
	local := now.In(r.location)
	if local.Hour() != stockdecision.DecisionHour || local.Minute() != stockdecision.DecisionMinute {
		return RunResult{}, ErrOutsideDecisionWindow
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	result := RunResult{ObservedAt: now, Results: make([]InstrumentResult, 0, len(r.instruments))}
	tradingDay, err := r.calendar.IsTradingDay(ctx, time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, r.location))
	if err != nil {
		return RunResult{}, fmt.Errorf("check trading calendar: %w", err)
	}
	result.TradingDay = tradingDay
	if !tradingDay {
		for _, instrument := range r.instruments {
			result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Status: StatusNotTradingDay})
		}
		return result, nil
	}

	for _, instrument := range r.instruments {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		key := DecisionKey(instrument, local)
		exists, err := r.store.Has(ctx, key)
		if err != nil {
			return result, fmt.Errorf("check decision store for %s: %w", instrument, err)
		}
		if exists {
			result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Status: StatusAlreadyHandled})
			continue
		}

		snapshot, err := r.provider.Snapshot(ctx, instrument, now)
		if err != nil {
			result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Error: err.Error()})
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(snapshot.Instrument), instrument) {
			result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Error: fmt.Sprintf("snapshot instrument %q does not match requested instrument %q", snapshot.Instrument, instrument)})
			continue
		}
		if snapshot.ObservedAt.IsZero() {
			snapshot.ObservedAt = now
		}
		decision, err := stockdecision.Evaluate(snapshot)
		if err != nil {
			result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Error: err.Error()})
			continue
		}
		if decision.DecisionKey != key {
			result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Error: fmt.Sprintf("decision key mismatch: got %q, expected %q", decision.DecisionKey, key)})
			continue
		}
		saved, err := r.store.SaveIfAbsent(ctx, decision)
		if err != nil {
			return result, fmt.Errorf("persist decision for %s: %w", instrument, err)
		}
		if !saved {
			result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Status: StatusAlreadyHandled})
			continue
		}
		copyDecision := decision
		result.Results = append(result.Results, InstrumentResult{Instrument: instrument, Status: StatusSaved, Decision: &copyDecision})
	}
	return result, nil
}

// DecisionKey matches the key emitted by stockdecision.Evaluate.
func DecisionKey(instrument string, at time.Time) string {
	location, err := time.LoadLocation(stockdecision.MarketTimezone)
	if err != nil {
		// Asia/Kolkata is part of the Go time zone database in supported builds.
		// Returning an empty key makes an invalid runtime environment explicit
		// when the result is validated by the caller.
		return ""
	}
	local := at.In(location)
	return fmt.Sprintf("%s|%s|%02d:%02d", strings.ToUpper(strings.TrimSpace(instrument)), local.Format("2006-01-02"), stockdecision.DecisionHour, stockdecision.DecisionMinute)
}

// JSONLStore is a small, single-process durable store for the scheduler proof.
// Each decision is appended and fsynced before it is considered saved. It is
// not a multi-process database; the production adapter will use PostgreSQL
// with a unique constraint on decision_key.
type JSONLStore struct {
	mu   sync.Mutex
	path string
	seen map[string]struct{}
}

func OpenJSONLStore(path string) (*JSONLStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("decision store path must not be empty")
	}
	store := &JSONLStore{path: path, seen: make(map[string]struct{})}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return store, nil
		}
		return nil, fmt.Errorf("open decision store: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		var decision stockdecision.Decision
		if err := json.Unmarshal(scanner.Bytes(), &decision); err != nil {
			return nil, fmt.Errorf("decode decision store line %d: %w", line, err)
		}
		if strings.TrimSpace(decision.DecisionKey) == "" {
			return nil, fmt.Errorf("decision store line %d has an empty decision_key", line)
		}
		if _, duplicate := store.seen[decision.DecisionKey]; duplicate {
			return nil, fmt.Errorf("decision store contains duplicate key %q", decision.DecisionKey)
		}
		store.seen[decision.DecisionKey] = struct{}{}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read decision store: %w", err)
	}
	return store, nil
}

func (s *JSONLStore) Has(ctx context.Context, decisionKey string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.seen[decisionKey]
	return exists, nil
}

func (s *JSONLStore) SaveIfAbsent(ctx context.Context, decision stockdecision.Decision) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if strings.TrimSpace(decision.DecisionKey) == "" {
		return false, errors.New("decision key must not be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.seen[decision.DecisionKey]; exists {
		return false, nil
	}

	data, err := json.Marshal(decision)
	if err != nil {
		return false, fmt.Errorf("marshal decision: %w", err)
	}
	if dir := filepath.Dir(s.path); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return false, fmt.Errorf("create decision store directory: %w", err)
		}
	}
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return false, fmt.Errorf("open decision store for append: %w", err)
	}
	payload := append(data, '\n')
	written, writeErr := file.Write(payload)
	if writeErr == nil && written != len(payload) {
		writeErr = fmt.Errorf("short write: wrote %d of %d bytes", written, len(payload))
	}
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if writeErr != nil {
		return false, fmt.Errorf("append decision store: %w", writeErr)
	}
	if closeErr != nil {
		return false, fmt.Errorf("close decision store: %w", closeErr)
	}
	s.seen[decision.DecisionKey] = struct{}{}
	return true, nil
}

// AlwaysTradingDay is deliberately intended only for diagnostics and tests.
// Production must use an authoritative NSE trading calendar, including
// holidays and special sessions.
type AlwaysTradingDay struct{}

func (AlwaysTradingDay) IsTradingDay(ctx context.Context, date time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return true, nil
}
