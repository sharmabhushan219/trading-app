# Trading Gate v0.59.1 — Persisted Quote-Event Candle Aggregation

v0.59.1 extends the PostgreSQL-backed market data path by aggregating already persisted quote snapshots into closed 1m, 5m and 15m OHLC snapshot candles.

## Important distinction

The source rows in `market_events` are quote snapshots with a `last_price`; they do not contain traded quantity. The generated candles are therefore labelled `QUOTE_SNAPSHOT`, with `volume_status=UNAVAILABLE`. The numeric volume column is stored as zero to satisfy the existing schema, but it must not be interpreted as zero traded volume. These bars are not exchange trade candles and should not be used for volume-based research.

## Apply the database migration

From the v059 project root, with `TRADING_GATE_DATABASE_URL` configured:

```bash
go run ./cmd/tgdb ping
go run ./cmd/tgdb migrate-up
go run ./cmd/tgdb version
```

Expected: `Migration version: 2 | dirty=false`.

## Build quote-snapshot candles from persisted events

Example for the five synthetic INFY events generated in the earlier v0.59 setup:

```bash
go run ./cmd/tgcandles build \
  --provider synthetic-stream \
  --instrument INFY \
  --interval 1m \
  --from 2026-12-27T18:27:00+05:30 \
  --to 2026-12-27T18:28:00+05:30
```

`--from` is inclusive and `--to` is exclusive. Both must align to the requested interval. The command uses the current time as the default finalization watermark; an interval is only persisted once its end time has passed. Optional `--as-of RFC3339` supports deterministic replay/testing.

Repeat for `RELIANCE` and `TCS` if those instruments are required.

## Dashboard

Start the server after applying the migration:

```bash
GIN_MODE=release go run ./cmd/tgweb --require-database
```

Open `http://127.0.0.1:8090`, select **Market data**, then use **Build quote-snapshot candles**. Choose the provider, instrument, interval and an aligned, closed time range. The derived-candle table shows OHLC, volume status, sample count and finality.

## API

- `GET /api/market-data/candles?provider=synthetic-stream&instrument=INFY&interval=1m&limit=50&offset=0`
- `POST /api/market-data/candles/build`

Example POST body:

```json
{
  "provider": "synthetic-stream",
  "instrument": "INFY",
  "interval": "1m",
  "from": "2026-12-27T12:57:00Z",
  "to": "2026-12-27T12:58:00Z"
}
```

The build API is local, bounded, same-origin when an Origin header is supplied, and accepts only one small JSON object.

## Integrity behaviour

The candle stores a SHA-256 digest of its ordered source-event IDs, exchange timestamps and last prices. Repeating an identical build reports the existing candle without changing it. If later-arriving events would change an already stored candle, the build reports an evidence conflict and does not overwrite the existing row. Corrections require an explicit future review workflow.

## Offline and paper-only scope

This release reads only persisted PostgreSQL quote events. The synthetic provider remains the only streaming implementation in this project. No Angel One live connection, brokerage credentials or real-order functionality is included.
