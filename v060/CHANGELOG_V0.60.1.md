# v0.60.1 — Historical Candle Capture

- Added `cmd/tghistorycapture` to send validated offline CSV candles through
  the unified market pipeline into PostgreSQL.
- Added an atomic batch-sink contract for historical candles.
- Added transactional batch inserts in the PostgreSQL repository, chunked at
  500 rows within one transaction.
- Added batch validation, normalization, and rollback-oriented tests.
- Preserved append-only behavior: duplicate candle identities fail; existing
  historical candles are never silently replaced.
- No schema migration required; migration 000002 remains the minimum schema.
