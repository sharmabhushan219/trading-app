package persistence_test

import (
	"strings"
	"testing"

	"trading-gate-offline-data-proof/internal/persistence/migrations"
)

func TestCoreMigrationIsEmbeddedAndContainsExpectedTables(t *testing.T) {
	data, err := migrations.Files.ReadFile("000001_core.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"instruments", "market_sessions", "market_events", "candles", "strategy_runs", "strategy_decisions", "paper_orders", "paper_fills", "paper_positions", "portfolio_ledger", "equity_snapshots"} {
		if !strings.Contains(string(data), "CREATE TABLE "+table) {
			t.Errorf("migration does not create %s", table)
		}
	}
}

func TestQuoteCandleProvenanceMigrationAddsExplicitSourceAndVolumeStatus(t *testing.T) {
	data, err := migrations.Files.ReadFile("000002_quote_candle_provenance.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"source_kind", "volume_status", "source_event_count", "source_event_digest", "idx_candles_provider_interval_start"} {
		if !strings.Contains(string(data), expected) {
			t.Errorf("migration is missing %q", expected)
		}
	}
}

func TestHistoricalDatasetRegistryMigrationAddsDatasetAndImportAuditTables(t *testing.T) {
	data, err := migrations.Files.ReadFile("000003_historical_dataset_registry.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"CREATE TABLE historical_datasets", "CREATE TABLE historical_import_runs",
		"source_sha256", "coverage_start", "coverage_end", "candle_count",
		"events_published", "REJECTED", "ON DELETE RESTRICT",
	} {
		if !strings.Contains(string(data), expected) {
			t.Errorf("migration is missing %q", expected)
		}
	}
}

func TestResearchRunDatasetBindingMigrationCreatesImmutableRunLinks(t *testing.T) {
	data, err := migrations.Files.ReadFile("000004_research_run_dataset_bindings.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"CREATE TABLE research_run_dataset_bindings", "research_run_id", "UNIQUE (research_run_id, registered_dataset_id)", "artifact_sha256",
		"result_sha256", "manifest_sha256", "registered_dataset_id", "dataset_key", "source_sha256",
		"ON DELETE RESTRICT", "CREATE TRIGGER trg_research_run_dataset_binding_immutable",
		"BEFORE UPDATE OR DELETE",
	} {
		if !strings.Contains(string(data), expected) {
			t.Errorf("migration is missing %q", expected)
		}
	}
}
