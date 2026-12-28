# v0.67 — Durable Stream Cursor Reconciliation

- Added a PostgreSQL repository query that reconstructs the newest accepted stream sequence per instrument from existing quote-event JSONB payloads.
- Added deterministic merge logic for local and durable replay checkpoints.
- Database cursors now repair a missing or lagging local checkpoint before the v0.66 fixture replay begins.
- Equal-sequence exchange-time conflicts fail closed instead of choosing one source silently.
- Added regression tests for missing local checkpoints, database cursor advancement, local-ahead cursors and timestamp/provider conflicts.
- Added reconciliation details to the reliability CLI output.
- Changed `--start-fresh` to bypass only the local checkpoint; durable database cursors remain active.
- No database migration; migration version remains 4.
- No network, live data, authentication, broker session, credentials or order API.

Limitation: rejected-only sequence progress is known only to the local checkpoint. If that file is absent, rejected frames may be evaluated again. This release does not claim universal exactly-once delivery.
