package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"trading-gate-offline-data-proof/internal/persistence/migrations"
)

const migrationTable = "trading_gate_schema_migrations"
const migrationLockID int64 = 8059059

type migration struct {
	version uint64
	name    string
	sql     string
}

// MigrateUp applies embedded, versioned SQL migrations in ascending order.
// Each migration is executed transactionally and protected by a PostgreSQL
// advisory transaction lock. GORM AutoMigrate is intentionally not used.
func MigrateUp(ctx context.Context, dsn string) error {
	if strings.TrimSpace(dsn) == "" {
		return ErrDatabaseURLMissing
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open migration database: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping migration database: %w", err)
	}
	if err := ensureMigrationTable(ctx, db); err != nil {
		return err
	}
	all, err := loadMigrations()
	if err != nil {
		return err
	}
	for _, item := range all {
		if err := applyMigration(ctx, db, item); err != nil {
			return err
		}
	}
	return nil
}

// MigrationVersion reports the highest successfully committed migration.
// Transactions ensure a failed migration is rolled back instead of leaving a
// partially applied schema marked as complete.
func MigrationVersion(ctx context.Context, dsn string) (uint, bool, error) {
	if strings.TrimSpace(dsn) == "" {
		return 0, false, ErrDatabaseURLMissing
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return 0, false, fmt.Errorf("open migration database: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return 0, false, fmt.Errorf("ping migration database: %w", err)
	}
	if err := ensureMigrationTable(ctx, db); err != nil {
		return 0, false, err
	}
	var version uint
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM `+migrationTable).Scan(&version); err != nil {
		return 0, false, fmt.Errorf("read migration version: %w", err)
	}
	return version, false, nil
}

func ensureMigrationTable(ctx context.Context, db *sql.DB) error {
	query := `CREATE TABLE IF NOT EXISTS ` + migrationTable + ` (
		version BIGINT PRIMARY KEY,
		name VARCHAR(200) NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`
	if _, err := db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("ensure migration history table: %w", err)
	}
	return nil
}

func loadMigrations() ([]migration, error) {
	entries, err := migrations.Files.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}
	items := make([]migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}
		prefix, _, ok := strings.Cut(entry.Name(), "_")
		if !ok {
			return nil, fmt.Errorf("migration filename %q must begin with a numeric version and underscore", entry.Name())
		}
		version, err := strconv.ParseUint(prefix, 10, 64)
		if err != nil || version == 0 {
			return nil, fmt.Errorf("migration filename %q has an invalid version", entry.Name())
		}
		contents, err := fs.ReadFile(migrations.Files, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", entry.Name(), err)
		}
		items = append(items, migration{version: version, name: entry.Name(), sql: string(contents)})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].version < items[j].version })
	for i := 1; i < len(items); i++ {
		if items[i-1].version == items[i].version {
			return nil, fmt.Errorf("duplicate migration version %d", items[i].version)
		}
	}
	return items, nil
}

func applyMigration(ctx context.Context, db *sql.DB, item migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %s: %w", item.name, err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("lock migration runner: %w", err)
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+migrationTable+` WHERE version = $1)`, item.version).Scan(&exists); err != nil {
		return fmt.Errorf("check migration %s: %w", item.name, err)
	}
	if exists {
		return tx.Commit()
	}
	for _, statement := range splitMigrationStatements(item.sql) {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("execute migration %s: %w", item.name, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO `+migrationTable+` (version, name) VALUES ($1, $2)`, item.version, item.name); err != nil {
		return fmt.Errorf("record migration %s: %w", item.name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %s: %w", item.name, err)
	}
	return nil
}

// splitMigrationStatements separates SQL statements only at semicolons that
// are outside quoted strings, quoted identifiers, comments, and PostgreSQL
// dollar-quoted function bodies. This is required for trigger/function DDL:
// PL/pgSQL bodies contain semicolons that are part of the function, not the
// surrounding migration statement.
func splitMigrationStatements(source string) []string {
	statements := make([]string, 0, 8)
	statementStart := 0
	state := byte(0) // 0=normal, '=single quote, "=identifier, -=line comment, /=block comment
	dollarDelimiter := ""
	blockCommentDepth := 0
	escapeString := false
	for i := 0; i < len(source); {
		current := source[i]
		switch state {
		case '\'':
			if current == '\\' && escapeString {
				// In E'...' strings a backslash escapes the next byte.
				if i+1 < len(source) {
					i += 2
				} else {
					i++
				}
				continue
			}
			if current == '\'' {
				if i+1 < len(source) && source[i+1] == '\'' {
					i += 2
					continue
				}
				state = 0
				escapeString = false
			}
			i++
		case '"':
			if current == '"' {
				if i+1 < len(source) && source[i+1] == '"' {
					i += 2
					continue
				}
				state = 0
			}
			i++
		case '-': // line comment
			if current == '\n' {
				state = 0
			}
			i++
		case '/': // nested block comment
			if i+1 < len(source) && source[i:i+2] == "/*" {
				blockCommentDepth++
				i += 2
				continue
			}
			if i+1 < len(source) && source[i:i+2] == "*/" {
				blockCommentDepth--
				i += 2
				if blockCommentDepth == 0 {
					state = 0
				}
				continue
			}
			i++
		case '$': // dollar-quoted string body
			if strings.HasPrefix(source[i:], dollarDelimiter) {
				i += len(dollarDelimiter)
				dollarDelimiter = ""
				state = 0
			} else {
				i++
			}
		default:
			switch {
			case current == '\'':
				state = '\''
				escapeString = isEscapeStringPrefix(source, i)
				i++
			case current == '"':
				state = '"'
				i++
			case i+1 < len(source) && source[i:i+2] == "--":
				state = '-'
				i += 2
			case i+1 < len(source) && source[i:i+2] == "/*":
				state = '/'
				blockCommentDepth = 1
				i += 2
			case current == '$':
				if i == 0 || !isSQLIdentifierByte(source[i-1]) {
					if delimiter, end, ok := readDollarDelimiter(source, i); ok {
						dollarDelimiter = delimiter
						state = '$'
						i = end
					} else {
						i++
					}
				} else {
					i++
				}
			case current == ';':
				if statement := strings.TrimSpace(source[statementStart:i]); statement != "" {
					statements = append(statements, statement)
				}
				statementStart = i + 1
				i++
			default:
				i++
			}
		}
	}
	if statement := strings.TrimSpace(source[statementStart:]); statement != "" {
		statements = append(statements, statement)
	}
	return statements
}

// readDollarDelimiter returns a PostgreSQL dollar-quote delimiter and the
// first byte after it. Tags follow PostgreSQL's identifier-like tag syntax.
func readDollarDelimiter(source string, start int) (string, int, bool) {
	if start >= len(source) || source[start] != '$' {
		return "", start, false
	}
	i := start + 1
	if i < len(source) && source[i] == '$' {
		return "$$", i + 1, true
	}
	if i >= len(source) || !isDollarTagStart(source[i]) {
		return "", start, false
	}
	i++
	for i < len(source) && isDollarTagContinue(source[i]) {
		i++
	}
	if i >= len(source) || source[i] != '$' {
		return "", start, false
	}
	return source[start : i+1], i + 1, true
}

func isDollarTagStart(value byte) bool {
	return value == '_' || value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}

func isDollarTagContinue(value byte) bool {
	return isDollarTagStart(value) || value >= '0' && value <= '9'
}

func isEscapeStringPrefix(source string, quoteIndex int) bool {
	if quoteIndex < 1 || (source[quoteIndex-1] != 'E' && source[quoteIndex-1] != 'e') {
		return false
	}
	return quoteIndex < 2 || !isSQLIdentifierByte(source[quoteIndex-2])
}

func isSQLIdentifierByte(value byte) bool {
	return value == '_' || value == '$' || value >= '0' && value <= '9' ||
		value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}
