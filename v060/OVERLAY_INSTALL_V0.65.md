# Installing v0.65 — offline Angel One-style stream fixture adapter

Run these commands from the existing `v060` project root. This is an additive overlay; it does not replace `go.mod`, `go.sum`, `.env`, migrations, or existing source files.

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.65_angelone_compatible_stream_adapter_overlay.zip -d .
```

## Focused checks

```bash
go test -race -count=1 ./internal/marketstream/angelonefixture
go vet ./internal/marketstream/angelonefixture
go build ./internal/marketstream/angelonefixture
```

Then run the full project checks:

```bash
set -e
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

## Run the offline fixture through PostgreSQL

Load the same local development database environment used by v0.64:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
```

Replay the bundled fixture:

```bash
go run ./cmd/tgangelonefixture \
  --input testdata/angelone_stream_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

Expected summary: 6 frames read, 3 quotes emitted, 1 heartbeat, 1 disconnect, 1 reconnect, final state `STOPPED`.

Inspect the database rows:

```bash
sudo docker exec -it trading-gate-postgres \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT id, provider, instrument, event_type, exchange_time, last_price FROM market_events WHERE provider = 'angelone-simulated-stream' ORDER BY id DESC LIMIT 10;"
```

No database migration is needed. These are fixture events and are intentionally tagged with provider `angelone-simulated-stream` so they cannot be mistaken for live Angel One data.
