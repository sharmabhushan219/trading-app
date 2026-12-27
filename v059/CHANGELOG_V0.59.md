# v0.59 — Modern Backend and PostgreSQL Foundation

## Added
- Gin HTTP front door with health and database-status endpoints.
- Compatibility bridge to existing dashboard handlers to avoid a disruptive rewrite.
- GORM PostgreSQL connection layer and typed persistence models.
- Explicit, embedded PostgreSQL SQL migration for core market-data and paper-research records.
- `cmd/tgdb` for database ping, migration-up and migration-version checks.
- Provider-neutral read-only `QuoteStreamProvider` interface.
- Deterministic synthetic quote stream and `cmd/tgsynthstream` to persist quote events.
- Local PostgreSQL 18.7 Compose service and `.env.example`.

## Preserved
- Existing offline research, strategy, dataset approval and paper simulation packages.
- Existing dashboard routes through a staged compatibility bridge.
- CSV as an import/export format; it is not removed.
- Existing data approval minimum and fail-closed behavior.

## Not included
- Live brokerage feed connection or broker credentials.
- Real order APIs or external order execution.
- Automatic production schema changes at app startup.
- Automatic migration of the previous file-based outputs into PostgreSQL.

### PostgreSQL-backed dashboard market-data viewer

- Added `GET /api/market-data/events` to the Gin API.
- Added bounded provider/instrument filtering and deterministic pagination to the GORM repository.
- Added a narrow response DTO that excludes raw provider payload JSON.
- Added the Market data dashboard screen with event totals, filter choices, latest received timestamp, event table and previous/next pagination.
- Added API validation tests, frontend contract tests, and explicit copy that this page shows persisted records rather than live quotes.
- The feature requires PostgreSQL configuration and the existing core schema migration; it does not add a market feed or order endpoint.
