# Install v0.67 overlay

From the existing Go project root, extract the overlay ZIP:

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.67_durable_stream_cursor_reconciliation_overlay.zip -d .
```

The overlay adds the cursor reconciliation and persistence query. It does not replace `go.mod`, `go.sum`, `.env`, frontend assets, migrations or database files.

## Focused checks

```bash
go test -race -count=1 ./internal/marketstream/reliability ./internal/marketstream/angelonefixture ./internal/marketdata
go vet ./internal/marketstream/reliability ./internal/marketstream/angelonefixture ./internal/marketdata
go build ./internal/marketstream/reliability ./internal/marketstream/angelonefixture ./internal/marketdata
```

The new persistence method is part of the full build; it needs the project's existing PostgreSQL/GORM dependencies.

## Full checks

```bash
set -e
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

## Database setup

Use the existing database environment setup. Do not recreate or remove the database volume:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
go run ./cmd/tgdb version
```

Migration version remains 4; no migration command is required.

## Replay with database recovery

```bash
go run ./cmd/tgangelonereliability \
  --input testdata/angelone_reliability_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

The JSON output includes `checkpoint_reconciliation`. To test recovery without deleting the existing checkpoint, use a new `--checkpoint` path as documented in `docs/STREAM_CHECKPOINT_DATABASE_RECONCILIATION_V067.md`.

`--start-fresh` skips the local checkpoint only; persisted PostgreSQL quote sequences are always reconciled.
