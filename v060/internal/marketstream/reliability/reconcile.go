package reliability

import (
	"errors"
	"fmt"
	"time"
)

// ReconciliationReport describes how the local recovery file and the durable
// database cursor were combined. Database cursors can advance a stale local
// file after a process stops between a quote commit and a local file update.
type ReconciliationReport struct {
	LocalCheckpointPresent      bool `json:"local_checkpoint_present"`
	LocalCursorCount            int  `json:"local_cursor_count"`
	DatabaseCursorCount         int  `json:"database_cursor_count"`
	DatabaseAdvancedCursorCount int  `json:"database_advanced_cursor_count"`
	LocalAheadCursorCount       int  `json:"local_ahead_cursor_count"`
	ReconciledCursorCount       int  `json:"reconciled_cursor_count"`
}

// ReconcileCheckpoint merges an optional local checkpoint with a checkpoint
// reconstructed from durable accepted quote events. The larger sequence wins.
// When both stores contain the same sequence, a conflicting non-zero exchange
// timestamp is treated as an integrity error rather than guessed away.
func ReconcileCheckpoint(local *Checkpoint, database Checkpoint) (Checkpoint, ReconciliationReport, error) {
	var report ReconciliationReport
	if err := database.Validate(); err != nil {
		return Checkpoint{}, report, fmt.Errorf("validate database checkpoint: %w", err)
	}

	merged := Checkpoint{
		SchemaVersion: CheckpointVersion,
		Provider:      database.Provider,
		UpdatedAt:     database.UpdatedAt,
		Cursors:       make(map[string]Cursor, len(database.Cursors)),
	}
	for instrument, cursor := range database.Cursors {
		merged.Cursors[instrument] = cursor
	}
	report.DatabaseCursorCount = len(database.Cursors)

	if local != nil {
		if err := local.Validate(); err != nil {
			return Checkpoint{}, report, fmt.Errorf("validate local checkpoint: %w", err)
		}
		if local.Provider != database.Provider {
			return Checkpoint{}, report, fmt.Errorf("local checkpoint provider %q does not match database provider %q", local.Provider, database.Provider)
		}
		report.LocalCheckpointPresent = true
		report.LocalCursorCount = len(local.Cursors)
		if local.UpdatedAt.After(merged.UpdatedAt) {
			merged.UpdatedAt = local.UpdatedAt
		}
		for instrument, databaseCursor := range database.Cursors {
			localCursor, exists := local.Cursors[instrument]
			if !exists || databaseCursor.LastSequence > localCursor.LastSequence {
				report.DatabaseAdvancedCursorCount++
			}
		}
		for instrument, localCursor := range local.Cursors {
			databaseCursor, exists := merged.Cursors[instrument]
			if !exists {
				merged.Cursors[instrument] = localCursor
				report.LocalAheadCursorCount++
				continue
			}
			switch {
			case localCursor.LastSequence > databaseCursor.LastSequence:
				// The file can legitimately be ahead when the latest observations
				// were rejected (for example, stale) and therefore not persisted.
				merged.Cursors[instrument] = localCursor
				report.LocalAheadCursorCount++
			case localCursor.LastSequence < databaseCursor.LastSequence:
				merged.Cursors[instrument] = databaseCursor
			default:
				if !localCursor.LastExchangeTime.IsZero() &&
					!databaseCursor.LastExchangeTime.IsZero() &&
					!localCursor.LastExchangeTime.Equal(databaseCursor.LastExchangeTime) {
					return Checkpoint{}, report, fmt.Errorf("checkpoint timestamp conflict for %s at sequence %d", instrument, localCursor.LastSequence)
				}
				if localCursor.LastExchangeTime.IsZero() && !databaseCursor.LastExchangeTime.IsZero() {
					merged.Cursors[instrument] = databaseCursor
				}
			}
		}
	}

	if merged.UpdatedAt.IsZero() {
		return Checkpoint{}, report, errors.New("reconciled checkpoint timestamp is required")
	}
	report.ReconciledCursorCount = len(merged.Cursors)
	return merged, report, nil
}

// DatabaseCheckpoint converts persisted event cursors into the reliability
// checkpoint contract. The caller supplies a stable timestamp for the report.
func DatabaseCheckpoint(provider string, updatedAt time.Time, cursors map[string]Cursor) (Checkpoint, error) {
	checkpoint := Checkpoint{
		SchemaVersion: CheckpointVersion,
		Provider:      provider,
		UpdatedAt:     updatedAt.UTC(),
		Cursors:       make(map[string]Cursor, len(cursors)),
	}
	for instrument, cursor := range cursors {
		checkpoint.Cursors[instrument] = cursor
	}
	if err := checkpoint.Validate(); err != nil {
		return Checkpoint{}, err
	}
	return checkpoint, nil
}
