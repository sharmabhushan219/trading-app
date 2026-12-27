# Trading Gate v0.60.1 — Historical Capture Through Unified Pipeline

This release completes the first PostgreSQL-backed historical path through the
v0.60 market-data pipeline.

## What's new

- New `cmd/tghistorycapture` imports a selected range from an offline CSV file.
- Historical candles use the canonical `marketpipe.Event` envelope.
- The PostgreSQL sink stores an entire historical batch transactionally.
- Inserts are chunked at 500 rows while retaining one outer transaction.
- Duplicate candle identities and invalid records fail without overwriting
  existing history.
- Historical provenance is stored as `HISTORICAL_CANDLE` with volume status
  `PROVIDED`.

## Setup

Use the same PostgreSQL database configuration as the sibling `v059` project.
Do not copy or commit `.env`; export `TRADING_GATE_DATABASE_URL` in the shell.
Migration version 2 must already be applied.

## Example

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"

go run ./cmd/tghistorycapture \
  --input testdata/sample_candles.csv \
  --provider offline-csv-v0601 \
  --instrument NIFTY50 \
  --interval 15m \
  --from '2026-12-17T09:15:00+05:30' \
  --to '2026-12-17T10:00:00+05:30'
```

The example selects the three fixture candles timestamped 09:15, 09:30 and
09:45 IST. The end timestamp is exclusive.

See `docs/HISTORICAL_CANDLE_CAPTURE_V0601.md` for transaction semantics,
expected provenance, and the verification query.

## Verification

```bash
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

## Operating boundary

Trading Gate remains offline, synthetic and paper-only. The capture command
reads a local CSV fixture and writes historical records only. It contains no
live broker connection or order API.
