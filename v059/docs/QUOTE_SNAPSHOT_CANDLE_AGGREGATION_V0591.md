# Quote-snapshot candle aggregation (v0.59.1)

This release derives closed 1-minute, 5-minute, and 15-minute OHLC **snapshots** from quote events already stored in PostgreSQL. It does not connect to a market-data provider.

## Important data meaning

The source event model contains `last_price`, bid and ask, but no traded quantity. The aggregation therefore uses observed `last_price` samples in exchange-time order to produce open/high/low/close snapshots. These are not guaranteed exchange trade OHLC candles.

The existing candle table requires a numeric `volume`, so quote-snapshot rows store `0` with `volume_status=UNAVAILABLE`. That value means traded volume is not available; it does **not** mean no shares traded. Do not use these rows for volume-based research or treat them as authoritative exchange candles.

Each derived row records:

- `source_kind=QUOTE_SNAPSHOT`
- `volume_status=UNAVAILABLE`
- number of source quote events
- SHA-256 digest over ordered source event IDs, timestamps, and last prices

No synthetic samples or missing bars are invented. Only a bucket whose interval end is at or before the `as_of` watermark is persisted.

## Database migration

The v0.59.1 overlay adds migration `000002_quote_candle_provenance`. Existing PostgreSQL data and Docker volumes are retained. From the project root, with `TRADING_GATE_DATABASE_URL` configured:

```bash
go run ./cmd/tgdb ping
go run ./cmd/tgdb migrate-up
go run ./cmd/tgdb version
```

Expected: `Migration version: 2 | dirty=false`.

## Build from the v0.59 synthetic events

The earlier synthetic stream created five events each for INFY, RELIANCE and TCS during the minute beginning at 18:27 IST on 27 December 2026. Build one 1-minute candle per instrument:

```bash
go run ./cmd/tgcandles build \
  --provider synthetic-stream \
  --instrument INFY \
  --interval 1m \
  --from 2026-12-27T18:27:00+05:30 \
  --to 2026-12-27T18:28:00+05:30
```

Repeat for `RELIANCE` and `TCS` by changing `--instrument`.

For INFY, the expected snapshot OHLC from the stored fixture events is open 1500, high 1501, low 1500, close 1501, with 5 source events. The report must say volume is `UNAVAILABLE`.

`--from` is inclusive and `--to` is exclusive. Both must align to the selected interval. Supported intervals are `1m`, `5m`, and `15m`; the maximum range is 31 days. `--as-of` can be supplied as an RFC3339 timestamp for deterministic replay; otherwise the current UTC time is used.

## Idempotency and late events

Running the same build again against unchanged source events should report the candle as already present. It must not update the existing row. If late-arriving source events would change an already-persisted candle, the builder returns an evidence conflict (HTTP 409 / CLI error) and leaves existing history unchanged. A separate correction-review workflow would be needed to supersede such evidence.

## Dashboard and API

Start the database-backed dashboard:

```bash
GIN_MODE=release go run ./cmd/tgweb --require-database
```

Open `http://127.0.0.1:8090`, choose **Market data**, then use **Build quote-snapshot candles**. Select provider, instrument, interval, and an aligned closed time range. The results table displays OHLC, numeric volume, volume status, source-event count, and finality.

Read candles:

```text
GET /api/market-data/candles?provider=synthetic-stream&instrument=INFY&interval=1m&limit=50&offset=0
```

Build candles:

```text
POST /api/market-data/candles/build
Content-Type: application/json

{
  "provider": "synthetic-stream",
  "instrument": "INFY",
  "interval": "1m",
  "from": "2026-12-27T12:57:00Z",
  "to": "2026-12-27T12:58:00Z"
}
```

The build endpoint accepts one bounded JSON object, applies same-origin protection when an Origin header is present, and requires PostgreSQL. The list endpoint is read-only and uses bounded pagination.

## Verification

```bash
gofmt -w internal/marketdata/quote_aggregation.go internal/persistence/candle_builder.go internal/platform/ginapp/candles.go
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
cd frontend
npm run check
npm run build
```

The complete Go validation must be run in the development environment after dependencies are available. The pure aggregation package and existing aggregation package can be tested without the Gin/GORM dependencies.

## Scope

This release reads persisted events from PostgreSQL and derives quote-snapshot candles. It does not add an Angel One live connection, brokerage credentials, live-feed subscriptions, or real-order functionality. It is not yet a live market-data engine and does not create exchange-authoritative OHLCV candles.
