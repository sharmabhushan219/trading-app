# v0.66 — Stream Reliability, Replay Recovery and Data Quality

- Added source sequence metadata to the offline Angel One fixture-only extension without changing the provider-neutral `marketdata.Quote` contract.
- Added per-instrument sequence monitor for duplicates, replayed events, gaps, out-of-order frames, timestamp regressions, stale quotes and future-dated quotes.
- Added strict, bounded JSON replay checkpoint loading and atomic mode-0600 checkpoint persistence.
- Added guarded provider adapter that filters unreliable quotes before they reach `marketpipe`.
- Added an offline PostgreSQL-backed reliability replay CLI and deterministic fixture.
- Added regression tests for sequence handling, freshness, checkpoint recovery and pipeline filtering.
- No database migration; existing schema remains at version 4.
- No live connection, authentication, credentials, WebSocket, broker session or order API.

Important limitation: PostgreSQL writes and local checkpoint replacement are not one atomic transaction. A crash between those operations can cause at-least-once replay; this release does not claim exactly-once delivery.
