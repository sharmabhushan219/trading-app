# Trading Gate v0.60 — Unified Market Data Pipeline

## Purpose

v0.60 introduces one provider-neutral event envelope and one ingestion pipeline for two read-only inputs:

- streamed quote snapshots, including the deterministic synthetic stream;
- historical candles returned by a provider-neutral `HistoricalCandleSource`.

Both paths normalize into `internal/marketpipe.Event` and publish through the same `marketpipe.Sink` contract. The PostgreSQL adapter routes quote snapshots to `market_events` and historical candles to `candles`, retaining the existing schema and source-specific provenance.

## Event contract

Every event carries:

- `provider` — source identity;
- `kind` — `QUOTE` or `HISTORICAL_CANDLE`;
- `instrument` — canonical uppercase symbol;
- `exchange_time` — timestamp supplied by the source (for candles, canonical candle-start time);
- `received_at` — source receipt time for quotes, local ingestion time for historical candles;
- exactly one typed payload (`quote` or `candle`).

The event validator rejects missing identity/timestamps, unsupported event kinds, mismatched payloads, and payload/envelope identity or timestamp differences.

## Entry points

`Pipeline.CaptureQuoteStream` adapts a `marketstream.QuoteStreamProvider`. It normalizes requested symbols, rejects duplicate requests and unrequested emitted instruments, serializes callbacks before sink publication, and preserves sink errors even if a provider mishandles callback errors.

`Pipeline.CaptureHistoricalCandles` adapts a `marketdata.HistoricalCandleSource`. It validates the complete response before publishing, enforces the requested instrument and interval, enforces the half-open `[From, To)` range, rejects duplicate timestamps, and publishes candles in exchange-time order.

The PostgreSQL sink uses the existing repository methods. Quote events are appended to `market_events`. Historical candles are inserted as final rows in `candles`; existing candle identities are not overwritten. The candle table does not yet store the envelope `received_at` separately; its `created_at` records database insertion time. No migration is required for v0.60.

## Local synthetic stream demonstration

Load the local environment without printing it:

```bash
set -a
source .env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
```

Run a small synthetic capture:

```bash
go run ./cmd/tgsynthstream --symbols INFY --ticks 2 --interval 0s
```

The command reports the normalized event count persisted. It uses synthetic data only and does not contact an external market feed or broker API.

## Verification

Run the targeted package tests first:

```bash
go test -race -count=1 ./internal/marketpipe/...
go vet ./internal/marketpipe/...
go build ./internal/marketpipe/...
```

Then run the complete checks:

```bash
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

The full suite needs the Go modules already listed in `go.mod`. Run `go mod tidy` only when the local module cache or network is available; keep the existing `go.mod` and `go.sum` in place when applying this overlay.

## Boundaries and limitations

- The project remains offline / synthetic / paper-only. No broker authentication, live market connection, or order API is included.
- Quote snapshots are not trades. They do not provide traded quantity; derived quote candles continue to mark volume `UNAVAILABLE`.
- Historical-candle volume is retained as supplied by the historical source and is not inferred by this pipeline.
- The historical path validates the full source response before writing. A storage failure during a multi-candle import can still leave earlier individual inserts committed; the result reports how many events were published. Existing rows are never silently replaced.
- This release establishes the common ingestion boundary. It does not claim that historical and streaming data have passed exchange-source validation or that synthetic data is suitable for performance conclusions.
