package reliability

import (
	"strings"
	"testing"
	"time"
)

func TestReconcileCheckpointAdvancesStaleLocalCursorFromDatabase(t *testing.T) {
	updated := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	local := Checkpoint{
		SchemaVersion: CheckpointVersion, Provider: "fixture-provider", UpdatedAt: updated,
		Cursors: map[string]Cursor{
			"RELIANCE": {LastSequence: 100, LastExchangeTime: updated.Add(-time.Second)},
			"INFY":     {LastSequence: 12, LastExchangeTime: updated.Add(-2 * time.Second)},
		},
	}
	database, err := DatabaseCheckpoint("fixture-provider", updated.Add(time.Second), map[string]Cursor{
		"RELIANCE": {LastSequence: 106, LastExchangeTime: updated.Add(5 * time.Second)},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, report, err := ReconcileCheckpoint(&local, database)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cursors["RELIANCE"].LastSequence != 106 {
		t.Fatalf("RELIANCE sequence=%d, want database sequence 106", got.Cursors["RELIANCE"].LastSequence)
	}
	if got.Cursors["INFY"].LastSequence != 12 {
		t.Fatalf("INFY sequence=%d, want preserved local sequence 12", got.Cursors["INFY"].LastSequence)
	}
	if report.DatabaseAdvancedCursorCount != 1 || report.LocalAheadCursorCount != 1 || report.ReconciledCursorCount != 2 {
		t.Fatalf("unexpected reconciliation report: %+v", report)
	}
}

func TestReconcileCheckpointCountsDatabaseCursorMissingFromLocalFile(t *testing.T) {
	updated := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	local := Checkpoint{SchemaVersion: CheckpointVersion, Provider: "fixture-provider", UpdatedAt: updated, Cursors: map[string]Cursor{}}
	database, err := DatabaseCheckpoint("fixture-provider", updated, map[string]Cursor{
		"RELIANCE": {LastSequence: 106, LastExchangeTime: updated.Add(-time.Second)},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, report, err := ReconcileCheckpoint(&local, database)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cursors["RELIANCE"].LastSequence != 106 || report.DatabaseAdvancedCursorCount != 1 {
		t.Fatalf("database cursor was not counted as a recovery advance: checkpoint=%+v report=%+v", got, report)
	}
}

func TestReconcileCheckpointAcceptsMissingLocalFile(t *testing.T) {
	updated := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	database, err := DatabaseCheckpoint("fixture-provider", updated, map[string]Cursor{
		"RELIANCE": {LastSequence: 106, LastExchangeTime: updated.Add(-time.Second)},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, report, err := ReconcileCheckpoint(nil, database)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cursors["RELIANCE"].LastSequence != 106 || report.LocalCheckpointPresent || report.DatabaseAdvancedCursorCount != 0 {
		t.Fatalf("unexpected missing-file reconciliation: checkpoint=%+v report=%+v", got, report)
	}
}

func TestReconcileCheckpointRejectsTimestampConflict(t *testing.T) {
	updated := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	local := Checkpoint{SchemaVersion: CheckpointVersion, Provider: "fixture-provider", UpdatedAt: updated,
		Cursors: map[string]Cursor{"RELIANCE": {LastSequence: 106, LastExchangeTime: updated}}}
	database, err := DatabaseCheckpoint("fixture-provider", updated, map[string]Cursor{
		"RELIANCE": {LastSequence: 106, LastExchangeTime: updated.Add(time.Second)},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = ReconcileCheckpoint(&local, database)
	if err == nil || !strings.Contains(err.Error(), "timestamp conflict") {
		t.Fatalf("expected timestamp conflict, got %v", err)
	}
}

func TestReconcileCheckpointRejectsProviderMismatch(t *testing.T) {
	updated := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	local := Checkpoint{SchemaVersion: CheckpointVersion, Provider: "local-provider", UpdatedAt: updated, Cursors: map[string]Cursor{}}
	database, err := DatabaseCheckpoint("database-provider", updated, map[string]Cursor{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReconcileCheckpoint(&local, database); err == nil {
		t.Fatal("expected provider mismatch to fail")
	}
}

func TestDatabaseCheckpointRequiresValidCursors(t *testing.T) {
	updated := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	if _, err := DatabaseCheckpoint("fixture-provider", updated, map[string]Cursor{"RELIANCE": {}}); err == nil {
		t.Fatal("expected invalid cursor to fail")
	}
}
