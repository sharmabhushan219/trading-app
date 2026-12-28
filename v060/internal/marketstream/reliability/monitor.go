// Package reliability evaluates ordered quote observations before they enter
// the common market pipeline. It detects duplicate/replayed sequences, gaps,
// out-of-order timestamps and stale/future-dated quotes. It is provider-neutral
// and contains no broker, network or order functionality.
package reliability

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

const CheckpointVersion = 1

const (
	StatusAccepted            = "ACCEPTED"
	StatusAcceptedWithGap     = "ACCEPTED_WITH_SEQUENCE_GAP"
	StatusDuplicate           = "DUPLICATE"
	StatusReplayed            = "REPLAYED_FROM_CHECKPOINT"
	StatusOutOfOrder          = "OUT_OF_ORDER_SEQUENCE"
	StatusTimestampRegression = "TIMESTAMP_REGRESSION"
	StatusStale               = "STALE"
	StatusFutureDated         = "FUTURE_DATED"
)

// Config controls the quote freshness window and supplies a deterministic
// clock for replay tests. MaxQuoteAge must be positive; MaxFutureSkew may be 0.
type Config struct {
	Provider      string
	MaxQuoteAge   time.Duration
	MaxFutureSkew time.Duration
	Clock         func() time.Time
}

// Observation carries source-local sequence metadata alongside the canonical
// quote. The sequence must be monotonic per instrument. Quote.SourceSequence
// is the optional persisted copy of that metadata.
type Observation struct {
	Sequence uint64
	Quote    marketdata.Quote
}

type Decision struct {
	Accepted       bool   `json:"accepted"`
	Status         string `json:"status"`
	Missing        uint64 `json:"missing_sequences,omitempty"`
	CursorAdvanced bool   `json:"cursor_advanced"`
}

type Cursor struct {
	LastSequence     uint64    `json:"last_sequence"`
	LastExchangeTime time.Time `json:"last_exchange_time"`
}

// Checkpoint is a durable replay cursor. It is deliberately separate from
// market_events: a cursor is a local recovery hint, not a claim of an atomic
// transaction across PostgreSQL and the filesystem.
type Checkpoint struct {
	SchemaVersion int               `json:"schema_version"`
	Provider      string            `json:"provider"`
	UpdatedAt     time.Time         `json:"updated_at"`
	Cursors       map[string]Cursor `json:"cursors"`
}

type Report struct {
	Provider                     string               `json:"provider"`
	QuotesObserved               uint64               `json:"quotes_observed"`
	QuotesAccepted               uint64               `json:"quotes_accepted"`
	Duplicates                   uint64               `json:"duplicates"`
	Replayed                     uint64               `json:"replayed_from_checkpoint"`
	OutOfOrder                   uint64               `json:"out_of_order_sequences"`
	SequenceGapEvents            uint64               `json:"sequence_gap_events"`
	MissingSequenceCount         uint64               `json:"missing_sequence_count"`
	TimestampRegressions         uint64               `json:"timestamp_regressions"`
	StaleQuotes                  uint64               `json:"stale_quotes"`
	FutureDatedQuotes            uint64               `json:"future_dated_quotes"`
	LastSequenceByInstrument     map[string]uint64    `json:"last_sequence_by_instrument"`
	LastExchangeTimeByInstrument map[string]time.Time `json:"last_exchange_time_by_instrument"`
}

type Monitor struct {
	provider      string
	maxQuoteAge   time.Duration
	maxFutureSkew time.Duration
	clock         func() time.Time

	mu       sync.Mutex
	cursors  map[string]Cursor
	restored map[string]struct{}
	report   Report
}

func New(config Config) (*Monitor, error) {
	provider := strings.TrimSpace(config.Provider)
	if provider == "" {
		return nil, errors.New("reliability provider is required")
	}
	if config.MaxQuoteAge <= 0 {
		return nil, errors.New("maximum quote age must be positive")
	}
	if config.MaxFutureSkew < 0 {
		return nil, errors.New("maximum future skew must not be negative")
	}
	clock := config.Clock
	if clock == nil {
		clock = time.Now
	}
	return &Monitor{
		provider: provider, maxQuoteAge: config.MaxQuoteAge,
		maxFutureSkew: config.MaxFutureSkew, clock: clock,
		cursors: make(map[string]Cursor), restored: make(map[string]struct{}),
		report: Report{Provider: provider},
	}, nil
}

// RestoreCheckpoint must be called before observing any quotes. A sequence
// below a restored cursor is counted as replay rather than a live reordering.
func (m *Monitor) RestoreCheckpoint(checkpoint Checkpoint) error {
	if m == nil {
		return errors.New("reliability monitor is nil")
	}
	if err := checkpoint.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.report.QuotesObserved != 0 || len(m.cursors) != 0 {
		return errors.New("checkpoint must be restored before quote observations")
	}
	if checkpoint.Provider != m.provider {
		return fmt.Errorf("checkpoint provider %q does not match monitor provider %q", checkpoint.Provider, m.provider)
	}
	for instrument, cursor := range checkpoint.Cursors {
		canonical := normalizeInstrument(instrument)
		m.cursors[canonical] = cursor
		m.restored[canonical] = struct{}{}
	}
	return nil
}

func (m *Monitor) Observe(observation Observation) (Decision, error) {
	if m == nil {
		return Decision{}, errors.New("reliability monitor is nil")
	}
	if observation.Sequence == 0 {
		return Decision{}, errors.New("quote sequence must be greater than zero")
	}
	quote := observation.Quote
	quote.Instrument = normalizeInstrument(quote.Instrument)
	if err := quote.Validate(); err != nil {
		return Decision{}, fmt.Errorf("invalid quote observation: %w", err)
	}
	now := m.clock()
	if now.IsZero() {
		return Decision{}, errors.New("reliability clock returned a zero timestamp")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.report.QuotesObserved++
	instrument := quote.Instrument
	previous, hasPrevious := m.cursors[instrument]

	if hasPrevious {
		if observation.Sequence == previous.LastSequence {
			m.report.Duplicates++
			return Decision{Status: StatusDuplicate}, nil
		}
		if observation.Sequence < previous.LastSequence {
			if _, wasRestored := m.restored[instrument]; wasRestored {
				m.report.Replayed++
				return Decision{Status: StatusReplayed}, nil
			}
			m.report.OutOfOrder++
			return Decision{Status: StatusOutOfOrder}, nil
		}
	}

	var missing uint64
	if hasPrevious && observation.Sequence > previous.LastSequence+1 {
		missing = observation.Sequence - previous.LastSequence - 1
		m.report.SequenceGapEvents++
		m.report.MissingSequenceCount += missing
	}

	timestampRegression := hasPrevious && !previous.LastExchangeTime.IsZero() && quote.ExchangeTime.Before(previous.LastExchangeTime)
	if timestampRegression {
		m.report.TimestampRegressions++
	}
	age := now.Sub(quote.ExchangeTime)
	stale := age > m.maxQuoteAge
	future := age < -m.maxFutureSkew
	if stale {
		m.report.StaleQuotes++
	}
	if future {
		m.report.FutureDatedQuotes++
	}

	// Consume a new source sequence even when its quote is stale/future-dated
	// or has a regressed timestamp. This prevents replaying the same bad frame
	// repeatedly; only fresh, non-future timestamps can advance the trusted time watermark.
	lastExchange := time.Time{}
	if hasPrevious {
		lastExchange = previous.LastExchangeTime
	}
	if !timestampRegression && !stale && !future && (lastExchange.IsZero() || quote.ExchangeTime.After(lastExchange)) {
		lastExchange = quote.ExchangeTime
	}
	m.cursors[instrument] = Cursor{LastSequence: observation.Sequence, LastExchangeTime: lastExchange}
	delete(m.restored, instrument)

	switch {
	case timestampRegression:
		return Decision{Status: StatusTimestampRegression, Missing: missing, CursorAdvanced: true}, nil
	case stale:
		return Decision{Status: StatusStale, Missing: missing, CursorAdvanced: true}, nil
	case future:
		return Decision{Status: StatusFutureDated, Missing: missing, CursorAdvanced: true}, nil
	}

	m.report.QuotesAccepted++
	if missing > 0 {
		return Decision{Accepted: true, Status: StatusAcceptedWithGap, Missing: missing, CursorAdvanced: true}, nil
	}
	return Decision{Accepted: true, Status: StatusAccepted, CursorAdvanced: true}, nil
}

func (m *Monitor) Snapshot() Report {
	if m == nil {
		return Report{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.report
	out.LastSequenceByInstrument = make(map[string]uint64, len(m.cursors))
	out.LastExchangeTimeByInstrument = make(map[string]time.Time, len(m.cursors))
	for instrument, cursor := range m.cursors {
		out.LastSequenceByInstrument[instrument] = cursor.LastSequence
		out.LastExchangeTimeByInstrument[instrument] = cursor.LastExchangeTime
	}
	return out
}

func (m *Monitor) Checkpoint() Checkpoint {
	if m == nil {
		return Checkpoint{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cursors := make(map[string]Cursor, len(m.cursors))
	for instrument, cursor := range m.cursors {
		cursors[instrument] = cursor
	}
	return Checkpoint{
		SchemaVersion: CheckpointVersion, Provider: m.provider,
		UpdatedAt: m.clock().UTC(), Cursors: cursors,
	}
}

func (c Checkpoint) Validate() error {
	if c.SchemaVersion != CheckpointVersion {
		return fmt.Errorf("unsupported checkpoint schema version %d", c.SchemaVersion)
	}
	if strings.TrimSpace(c.Provider) == "" {
		return errors.New("checkpoint provider is required")
	}
	if c.UpdatedAt.IsZero() {
		return errors.New("checkpoint updated_at is required")
	}
	if c.Cursors == nil {
		return errors.New("checkpoint cursors must not be null")
	}
	for instrument, cursor := range c.Cursors {
		if normalizeInstrument(instrument) == "" || normalizeInstrument(instrument) != instrument {
			return fmt.Errorf("checkpoint instrument %q is not canonical", instrument)
		}
		if cursor.LastSequence == 0 {
			return fmt.Errorf("checkpoint cursor for %q has no sequence", instrument)
		}
	}
	return nil
}

func normalizeInstrument(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }
