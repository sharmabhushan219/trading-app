# v0.59.1 — Persisted quote-event candle aggregation

This incremental release extends the PostgreSQL-backed market-data dashboard.

## Added

- Deterministic 1-minute, 5-minute and 15-minute OHLC snapshot aggregation from persisted `QUOTE` market events.
- Closed-bucket-only persistence; still-open buckets are reported as pending and are not written.
- Source provenance on `candles`: `source_kind`, `volume_status`, `source_event_count` and SHA-256 `source_event_digest`.
- Additive SQL migration `000002_quote_candle_provenance` with a matching down migration.
- Idempotent rebuild behaviour. An unchanged source digest is reported as already present; changed evidence for an existing candle identity is reported as a conflict and does not overwrite the old candle.
- `GET /api/market-data/candles` and `POST /api/market-data/candles/build` Gin endpoints.
- `cmd/tgcandles build` command.
- Dashboard controls to build and inspect persisted quote-snapshot candles.

## Data semantics and limitations

- Aggregation uses `last_price` samples ordered by exchange timestamp and event ID.
- These are quote-snapshot OHLC summaries, not guaranteed exchange trade OHLC candles.
- The persisted quote event schema does not contain traded quantity. Candle volume is stored as `0` only because the existing candle schema requires a numeric value; `volume_status=UNAVAILABLE` means this is unknown/unavailable, not zero traded volume.
- No missing samples are fabricated. A bucket is marked final only after its interval end is earlier than or equal to the aggregation watermark.
- Supported intervals are 1m, 5m and 15m. From/To are half-open and must align to interval boundaries.
- A late event that changes an already persisted candle produces an evidence conflict. Existing candle history is not silently replaced.
- No live provider, broker connection, credential flow or order API is added.

## Migration

After updating the source, apply the additive migration:

```bash
go run ./cmd/tgdb migrate-up
go run ./cmd/tgdb version
```

Expected migration version: `2 | dirty=false`.
