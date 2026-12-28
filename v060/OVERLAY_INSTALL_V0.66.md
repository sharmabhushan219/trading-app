# Install v0.66 overlay

From the existing Go project root, extract the overlay ZIP:

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.66_stream_reliability_recovery_overlay.zip -d .
```

The overlay does not contain `go.mod`, `go.sum`, `.env`, migrations or database files.

## Focused checks

```bash
go test -race -count=1 ./internal/marketstream/angelonefixture ./internal/marketstream/reliability ./internal/marketpipe/...
go vet ./internal/marketstream/angelonefixture ./internal/marketstream/reliability ./internal/marketpipe/...
go build ./internal/marketstream/angelonefixture ./internal/marketstream/reliability ./internal/marketpipe/...
```

## Full checks

```bash
set -e
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

## Database setup

Use the existing database environment setup; migration version stays at 4:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
go run ./cmd/tgdb version
```

## First reliability replay

```bash
go run ./cmd/tgangelonereliability \
  --input testdata/angelone_reliability_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

Expected first-run totals and checkpoint behavior are documented in `docs/STREAM_RELIABILITY_RECOVERY_V066.md`.

Run the same command a second time to verify checkpoint-based replay suppression. Do not pass `--start-fresh` for that second test.
