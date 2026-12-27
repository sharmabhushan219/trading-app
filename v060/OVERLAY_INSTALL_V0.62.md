# Install v0.62 overlay

Apply this overlay from the existing v0.60 project root (the directory containing `go.mod`). Keep the existing `.env` and `go.sum` files; this overlay does not replace them.

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.62_registered_dataset_research_selection_overlay.zip -d .
```

No migration is required. Migration version 3 remains current.

## Verify

```bash
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

## Start / inspect

In a terminal with the v0.59 environment sourced:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
GIN_MODE=release go run ./cmd/tgweb --require-database
```

In a second terminal, load the same environment and inspect dataset 1:

```bash
curl -sS 'http://127.0.0.1:8090/api/research/datasets/1/readiness'
```

Or use the CLI:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
go run ./cmd/tgresearchdataset --dataset-id 1
```

The current NIFTY50 fixture is 15-minute data, so it should return `INTERVAL_SPECIFIC_REVIEW_REQUIRED`, not a daily-bar eligibility result. The command and endpoint are read-only.
