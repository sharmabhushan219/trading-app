# Trading Gate v0.63 Migration Splitter Hotfix

## Why this hotfix is required

Migration `000004_research_run_dataset_bindings.up.sql` creates a PostgreSQL trigger function using a dollar-quoted PL/pgSQL body. The original migration splitter treated every semicolon as a statement boundary, including semicolons inside the function body. PostgreSQL therefore received a truncated `CREATE FUNCTION` statement and reported an unterminated dollar-quoted string.

The failed migration ran inside the existing migration transaction. The expected database state after the reported failure is still migration version 3 with `dirty=false`; do not edit the migration-history table or create the binding table manually.

## What this hotfix changes

- Replaces naive semicolon splitting with a small SQL-aware scanner.
- Semicolons are statement boundaries only outside single-quoted strings, quoted identifiers, line comments, nested block comments, and PostgreSQL dollar-quoted bodies.
- Adds regression tests for PL/pgSQL function bodies, tagged dollar quoting, quoted semicolons, comments, and the actual migration 000004.
- Does not change migration 000004, any table definitions, or existing data.

## Apply

From the v060 project root:

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.63_migration_splitter_hotfix.zip -d .
```

Run the migration-runner tests first:

```bash
go test -race -count=1 ./internal/persistence
```

Load the database URL in that terminal (do not print `.env`):

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
```

Confirm the failed migration did not advance or dirty the database:

```bash
go run ./cmd/tgdb version
```

Expected before retry: `Migration version: 3 | dirty=false`.

Apply migration 000004 with the corrected runner:

```bash
go run ./cmd/tgdb migrate-up
go run ./cmd/tgdb version
```

Expected: migration applied and `Migration version: 4 | dirty=false`.

Verify the table exists:

```bash
sudo docker exec -it trading-gate-postgres \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c '\\d research_run_dataset_bindings'
```

Restart the Gin server after the migration and test:

```bash
curl -sS 'http://127.0.0.1:8090/api/research/dataset-bindings'
```

With no bindings yet, the expected response is an empty list.

## Safety

Do not run a down migration, drop tables, remove the Docker volume, or manually mark migration 4 as applied. The corrected runner should apply the existing version 000004 migration transactionally.
