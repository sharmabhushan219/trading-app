package persistence

import (
	"context"
	"errors"
	"strings"
	"testing"

	"trading-gate-offline-data-proof/internal/persistence/migrations"
)

func TestLoadMigrationsReturnsVersionedPairedFiles(t *testing.T) {
	items, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("expected at least one embedded migration")
	}
	for index, item := range items {
		if item.version == 0 || item.name == "" || strings.TrimSpace(item.sql) == "" {
			t.Fatalf("invalid migration at index %d: %+v", index, item)
		}
		if index > 0 && items[index-1].version >= item.version {
			t.Fatalf("migrations are not in ascending version order: %d before %d", items[index-1].version, item.version)
		}
		downName := strings.TrimSuffix(item.name, ".up.sql") + ".down.sql"
		if _, err := migrations.Files.ReadFile(downName); err != nil {
			t.Errorf("migration %s has no matching down file %s: %v", item.name, downName, err)
		}
		if len(splitMigrationStatements(item.sql)) == 0 {
			t.Errorf("migration %s contains no SQL statements", item.name)
		}
	}
}

func TestSplitMigrationStatements(t *testing.T) {
	source := "  CREATE TABLE sample (id BIGINT);\n\n CREATE INDEX sample_id_idx ON sample (id);  "
	statements := splitMigrationStatements(source)
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2: %#v", len(statements), statements)
	}
	if !strings.HasPrefix(statements[0], "CREATE TABLE") || !strings.HasPrefix(statements[1], "CREATE INDEX") {
		t.Fatalf("unexpected statements: %#v", statements)
	}
}

func TestMigrateUpRequiresDSN(t *testing.T) {
	err := MigrateUp(context.Background(), " \t ")
	if !errors.Is(err, ErrDatabaseURLMissing) {
		t.Fatalf("got %v, want ErrDatabaseURLMissing", err)
	}
}

func TestMigrationVersionRequiresDSN(t *testing.T) {
	_, _, err := MigrationVersion(context.Background(), "")
	if !errors.Is(err, ErrDatabaseURLMissing) {
		t.Fatalf("got %v, want ErrDatabaseURLMissing", err)
	}
}
