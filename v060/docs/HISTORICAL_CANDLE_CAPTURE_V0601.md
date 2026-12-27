# v0.60.1 — Historical Candle Capture

## Goal

Use the v0.60 normalized `marketpipe.Event` contract for historical candles as
well as streamed quote snapshots. Historical CSV capture is read-only at its
source and writes validated, finalized candle records to PostgreSQL.

## Data path

`CSV -> marketdata.ReadCSV -> fixtureprovider -> marketpipe.CaptureHistoricalCandles -> PostgreSQL market sink -> candles`

The command does not fetch external market data, contact a broker, or execute
orders.

## Atomic persistence

Historical events are validated as a complete response before publication.
The PostgreSQL sink submits the historical batch in one database transaction.
Large inserts are chunked at 500 rows within that same transaction. Duplicate
identities, invalid rows, or database errors roll back the complete batch.
Existing candle rows are never overwritten.

The database unique identity remains `(provider, instrument, interval,
candle_start)`. Re-running an already captured range with the same provider is
expected to return a duplicate-key error and leave the existing rows untouched.
Use a distinct provider label only when the CSV truly represents a separate,
independently identified source; do not use a new label to bypass correction or
duplicate review.

## Command

`cmd/tghistorycapture` requires an existing PostgreSQL configuration in
`TRADING_GATE_DATABASE_URL` and migration 000002. The CSV path, instrument,
interval, and half-open time range must be explicit.

Example using the included offline fixture:

```bash
go run ./cmd/tghistorycapture \
  --input testdata/sample_candles.csv \
  --provider offline-csv-v0601 \
  --instrument NIFTY50 \
  --interval 15m \
  --from '2026-12-17T09:15:00+05:30' \
  --to '2026-12-17T10:00:00+05:30'
```

The time range is `From` inclusive and `To` exclusive. For this fixture, three
NIFTY50 15-minute candles are selected. The provider label is part of the
candle's identity and must be at most 32 characters.

## Verification query

```sql
SELECT provider, instrument, interval, candle_start,
       open, high, low, close, volume, is_final,
       source_kind, volume_status
FROM candles
WHERE provider = 'offline-csv-v0601'
  AND instrument = 'NIFTY50'
  AND interval = '15m'
ORDER BY candle_start;
```

Expected provenance is `HISTORICAL_CANDLE` and `PROVIDED`. CSV candles carry
an explicit volume column; its value is preserved as supplied by that file.
This does not independently certify that a data supplier's volume is correct.

## Safety and limitations

- Offline CSV input only; no broker APIs or credentials.
- No order or execution functionality.
- Historical input must already have passed the project's data-quality review.
- The importer rejects any CSV quality issues rather than silently skipping rows.
- PostgreSQL duplicate identity checks remain authoritative; no overwrite or
  automatic correction is performed.
