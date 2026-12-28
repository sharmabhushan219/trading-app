package persistence

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PersistedStreamCursor is the newest accepted source sequence recovered from
// durable normalized quote events for one instrument.
type PersistedStreamCursor struct {
	Instrument       string
	LastSequence     uint64
	LastExchangeTime time.Time
}

// LoadQuoteStreamCursors reconstructs replay cursors from durable quote
// payloads. It is PostgreSQL-specific because payload is JSONB. Events without
// a positive numeric source_sequence are ignored for backwards compatibility.
// Results are ordered by descending sequence per instrument, so only the
// newest accepted sequence is retained.
func (r *Repository) LoadQuoteStreamCursors(ctx context.Context, provider string) (map[string]PersistedStreamCursor, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository is not initialized")
	}
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return nil, errors.New("provider name is required")
	}
	if len(provider) > 32 {
		return nil, errors.New("provider name must be at most 32 characters")
	}

	const query = `
SELECT DISTINCT ON (instrument)
       instrument,
       payload->>'source_sequence' AS source_sequence,
       exchange_time
FROM market_events
WHERE provider = ?
  AND event_type = 'QUOTE'
  AND jsonb_typeof(payload->'source_sequence') = 'number'
  AND COALESCE(payload->>'source_sequence', '') ~ '^[0-9]+$'
  AND (payload->>'source_sequence')::numeric > 0
ORDER BY instrument ASC,
         (payload->>'source_sequence')::numeric DESC,
         exchange_time DESC,
         id DESC`

	rows, err := r.db.WithContext(ctx).Raw(query, provider).Rows()
	if err != nil {
		return nil, fmt.Errorf("query persisted quote stream cursors: %w", err)
	}
	defer rows.Close()

	cursors := make(map[string]PersistedStreamCursor)
	for rows.Next() {
		var instrument, sequenceText string
		var exchangeTime time.Time
		if err := rows.Scan(&instrument, &sequenceText, &exchangeTime); err != nil {
			return nil, fmt.Errorf("scan persisted quote stream cursor: %w", err)
		}
		instrument = strings.ToUpper(strings.TrimSpace(instrument))
		if instrument == "" {
			return nil, errors.New("persisted quote stream cursor contains an empty instrument")
		}
		if _, exists := cursors[instrument]; exists {
			continue
		}
		sequence, err := strconv.ParseUint(sequenceText, 10, 64)
		if err != nil || sequence == 0 {
			return nil, fmt.Errorf("invalid persisted source sequence %q for %s", sequenceText, instrument)
		}
		cursors[instrument] = PersistedStreamCursor{
			Instrument: instrument, LastSequence: sequence,
			LastExchangeTime: exchangeTime,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate persisted quote stream cursors: %w", err)
	}
	return cursors, nil
}
