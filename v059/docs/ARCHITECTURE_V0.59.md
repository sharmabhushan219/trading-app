# Architecture transition — v0.59

## Why a staged migration

Trading Gate already has tested strategy, replay, data-quality, provenance and paper-simulation packages. v0.59 introduces a modern HTTP and persistence foundation without rewriting those domain packages in one step.

## Runtime layers

1. React + TypeScript dashboard.
2. Gin HTTP front door (`internal/platform/ginapp`).
3. Existing tested `net/http` dashboard handler, temporarily delegated from Gin for legacy routes.
4. Application/domain packages already present under `internal/`.
5. GORM PostgreSQL connection and persistence repositories (`internal/persistence`).
6. PostgreSQL as the durable source of truth for newly captured market events, with legacy file workflows being migrated incrementally.

## Persistence rules

- PostgreSQL is the durable store for newly introduced market-event persistence.
- GORM is used for database connections, models and repository operations.
- Versioned SQL migrations are authoritative. GORM `AutoMigrate` is not run at application startup.
- Market-event and candle writes are append-only. A duplicate candle identity is returned as a database error; it is never silently replaced.
- Prices are stored as `NUMERIC`; timestamps use `TIMESTAMPTZ`.
- Database configuration is read only from `TRADING_GATE_DATABASE_URL`; connection strings are not logged.
- Dashboard startup can run without PostgreSQL for legacy offline screens, but `--require-database` makes the dependency explicit.

## Data-provider boundary

`internal/marketstream.QuoteStreamProvider` is read-only and provider-neutral. v0.59 provides a deterministic synthetic stream implementation to test the processing and storage path. No broker connection, authentication client, live streaming client, credential storage or order-placement API is included.

The existing `internal/marketdata/angelone` package remains a payload decoder and instrument-registry utility. It is not a live provider implementation.

## Staged compatibility

Gin serves `/api/platform/health`, `/api/platform/database`, and the read-only `/api/market-data/events` endpoint. The market-events endpoint validates bounded provider/instrument filters, limits pagination to 100 rows per page, orders by `received_at DESC, id DESC`, and omits raw provider payloads. Other existing dashboard routes are delegated to the legacy `webapp.Handler` via Gin's `NoRoute` fallback. This keeps the current interface stable while later releases move route groups and handlers into Gin incrementally.

## Future migrations

- v0.60: expand schema/repository coverage and migration integration tests.
- v0.61: migrate selected historical import and research workflows from files into PostgreSQL.
- v0.62: route historical replay and synthetic streaming through one normalized market-data interface.
- v0.64: persist paper simulation lifecycle, decisions, simulated orders, fills and portfolio state.

## PostgreSQL market-data dashboard

The Market data screen reads persisted quote events through `GET /api/market-data/events`. It is read-only and does not poll or represent a live feed. Use `cmd/tgsynthstream` to generate sample data. See [POSTGRESQL_MARKET_DATA_DASHBOARD_V059.md](POSTGRESQL_MARKET_DATA_DASHBOARD_V059.md) for setup, filtering, response fields and troubleshooting.
