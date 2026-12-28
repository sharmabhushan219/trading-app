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

func TestSplitMigrationStatementsKeepsDollarQuotedFunctionBodyTogether(t *testing.T) {
	source := `CREATE TABLE sample (id BIGINT);
CREATE FUNCTION reject_mutation() RETURNS trigger AS $function$
BEGIN
    RAISE EXCEPTION 'mutation; is forbidden';
END;
$function$ LANGUAGE plpgsql;
CREATE TRIGGER sample_immutable BEFORE UPDATE OR DELETE ON sample
FOR EACH ROW EXECUTE FUNCTION reject_mutation();`
	statements := splitMigrationStatements(source)
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want 3: %#v", len(statements), statements)
	}
	if !strings.Contains(statements[1], "RAISE EXCEPTION 'mutation; is forbidden';") ||
		!strings.Contains(statements[1], "$function$") {
		t.Fatalf("function body was split or corrupted: %q", statements[1])
	}
	if !strings.HasPrefix(statements[2], "CREATE TRIGGER") {
		t.Fatalf("expected trigger as third statement, got %q", statements[2])
	}
}

func TestSplitMigrationStatementsIgnoresSemicolonsInQuotesAndComments(t *testing.T) {
	source := `SELECT 'one; two', 'escaped '' quote; still string';
-- comment; not a statement boundary
SELECT "semi;colon" FROM sample /* outer; /* nested; */ still comment */;
SELECT $body$inside; body$body$;`
	statements := splitMigrationStatements(source)
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want 3: %#v", len(statements), statements)
	}
}

func TestResearchBindingMigrationSplitsIntoCompleteStatements(t *testing.T) {
	source, err := migrations.Files.ReadFile("000004_research_run_dataset_bindings.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	statements := splitMigrationStatements(string(source))
	if len(statements) != 5 {
		t.Fatalf("got %d migration statements, want 5: %#v", len(statements), statements)
	}
	if !strings.Contains(statements[3], "RAISE EXCEPTION 'research run dataset bindings are immutable';") ||
		!strings.Contains(statements[3], "$$ LANGUAGE plpgsql") {
		t.Fatalf("trigger function body was not preserved as one statement: %q", statements[3])
	}
	if !strings.HasPrefix(statements[4], "CREATE TRIGGER trg_research_run_dataset_binding_immutable") {
		t.Fatalf("expected immutable trigger as fifth statement, got %q", statements[4])
	}
}
