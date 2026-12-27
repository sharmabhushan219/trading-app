# Trading Gate v0.59 — Gin, GORM and PostgreSQL Foundation

## Purpose

v0.59 begins the staged backend architecture transition. It introduces Gin as the HTTP front door, GORM as the PostgreSQL persistence layer, reviewed SQL migrations, a local PostgreSQL development service, and a deterministic synthetic quote stream that exercises the normalized data-to-storage path.

The existing v0.58 dashboard handlers remain available through a Gin `NoRoute` compatibility bridge. They will be migrated to Gin in later small steps rather than rewritten all at once.

## Stack and compatibility

- Go module baseline: Go 1.23.
- Gin: `github.com/gin-gonic/gin` v1.11.0.
- GORM: `gorm.io/gorm` v1.25.12.
- PostgreSQL driver: `gorm.io/driver/postgres` v1.5.11.
- pgx standard-library driver: `github.com/jackc/pgx/v5` v5.5.5 (used for the explicit SQL migration runner).
- Local database image: PostgreSQL 18.7.

Gin v1.11.0 is pinned because its module declares Go 1.23.0 as the minimum. The current Gin main branch requires a newer Go toolchain, so we are not following `latest` blindly. See the [Gin v1.11.0 module file](https://raw.githubusercontent.com/gin-gonic/gin/v1.11.0/go.mod) and [Gin documentation](https://gin-gonic.com/en/docs/). GORM's PostgreSQL connection uses its documented [PostgreSQL driver](https://gorm.io/docs/connecting_to_the_database.html).

## First-time setup

1. Install Docker Engine with the Compose plugin and Go 1.23 or newer.
2. Copy `.env.example` to `.env` and replace the example password with a local development password.
3. Start PostgreSQL:

   ```bash
   docker compose up -d postgres
   ```

4. Export a local development DSN in the terminal. Use a password made of URL-safe characters for this simple example:

   ```bash
   set -a
   source .env
   set +a
   export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
   ```

5. Download Go dependencies (this creates `go.sum`) and apply the reviewed SQL migration:

   ```bash
   go mod tidy
   go run ./cmd/tgdb ping
   go run ./cmd/tgdb migrate-up
   go run ./cmd/tgdb version
   ```

The source archive may not include `go.sum` when it is created in an offline build environment. Always run `go mod tidy` once in a network-connected development environment, then commit the generated `go.sum`. The app does not run migrations automatically at startup. This prevents an ordinary dashboard launch from changing the database schema.

## Start the dashboard

With PostgreSQL configured and migrations applied:

```bash
go run ./cmd/tgweb --require-database
```

Open `http://127.0.0.1:8090`.

Without a configured database, the existing offline dashboard can still run:

```bash
go run ./cmd/tgweb
```

The new Gin status endpoints are:

- `GET /api/platform/health` — app framework and operating mode.
- `GET /api/platform/database` — configured/connected database status without exposing the DSN.

The old dashboard and API routes are delegated to the existing tested `net/http` handler during this transitional release.

## Exercise the data-to-database path

The synthetic quote provider produces deterministic read-only quote events and persists them in PostgreSQL. It does not access a network data provider.

```bash
go run ./cmd/tgsynthstream --symbols INFY,RELIANCE,TCS --ticks 5 --interval 250ms
```

Inspect recent rows with a local PostgreSQL client:

```sql
SELECT provider, instrument, exchange_time, received_at, last_price
FROM market_events
ORDER BY id DESC
LIMIT 20;
```

## Database layout

The first migration creates:

- `instruments`
- `market_sessions`
- `market_events`
- `candles`
- `strategy_runs`
- `strategy_decisions`
- `paper_orders`
- `paper_fills`
- `paper_positions`
- `portfolio_ledger`
- `equity_snapshots`

Prices use PostgreSQL `NUMERIC` columns. Candle timestamps are canonical candle-start timestamps stored as `TIMESTAMPTZ`. Unique constraints protect instrument identity, session identity, candle identity and paper client references.

Schema changes are explicit embedded SQL migrations tracked in `trading_gate_schema_migrations`. Do not call GORM `AutoMigrate` in application startup. The small migration runner applies each migration in its own transaction under a PostgreSQL advisory lock; a failed migration rolls back instead of being recorded as complete. GORM documentation notes that `AutoMigrate` may alter column types and constraints; reviewed migrations remain authoritative.

## Persistence usage

`internal/persistence` provides:

- environment-based configuration through `TRADING_GATE_DATABASE_URL`;
- GORM connection and pool setup with a startup ping;
- typed persistence models;
- a repository for append-only quote-event and candle writes;
- explicit migration commands.

The application does not log database connection strings. `.env` is ignored by Git. `.env.example` contains placeholders only.

## Provider boundary and live data status

`internal/marketstream` defines a provider-neutral read-only quote-stream interface. v0.59 includes only `internal/marketstream/synthetic` as a stream implementation. The existing `internal/marketdata/angelone` package remains a payload/registry utility; it does not implement live authentication, a WebSocket connection, or a broker session.

This release does not connect to a brokerage account, store broker credentials, receive live broker data, or expose any order-placement API. No Angel One live-feed connection is included. Use synthetic stream events and historical fixture replay for this release.

## Verification

See [v0.59 build status](docs/BUILD_STATUS_V0.59.md) for the exact checks executed and any environment limitations.

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...

cd frontend
npm ci
npm run check
npm run build
```

Database integration tests can be run in a future milestone against a dedicated disposable PostgreSQL instance. Never point integration tests at a database containing personal or production data.

## Security and operating boundaries

- Dashboard continues to bind to loopback by default.
- PostgreSQL is published on loopback only in Docker Compose.
- No broker credential or live feed configuration exists in v0.59.
- No real-money order placement exists.
- Simulated orders and fills are separate from provider events.
- Existing dataset approval requirements are unchanged.

## PostgreSQL-backed market-data dashboard

The Gin application now exposes a read-only market-event page backed by the PostgreSQL repository:

- `GET /api/market-data/events` — returns a page of normalized quote events.
- Optional query parameters: `provider`, `instrument`, `limit` (1–100, default 25), and `offset` (0–100000).
- Results are sorted by `received_at DESC, id DESC` for stable pagination.
- The response contains only normalized fields needed by the dashboard; the raw provider JSON payload is not returned.
- The response also includes total matching rows, pagination metadata, available provider/instrument filter choices, and the latest received timestamp for the current filters.

Example:

```bash
curl 'http://127.0.0.1:8090/api/market-data/events?provider=synthetic-stream&instrument=INFY&limit=25&offset=0'
```

Open the **Market data** screen in the dashboard to inspect persisted PostgreSQL quote events. It requires the database connection environment to be loaded before `tgweb` starts; use `go run ./cmd/tgweb --require-database` so the server fails immediately if PostgreSQL is unavailable.

To populate the screen with synthetic demonstration events:

```bash
go run ./cmd/tgsynthstream --symbols INFY,RELIANCE,TCS --ticks 5 --interval 250ms
```

Then open Market data and select **Refresh**. The page is a persisted-event viewer, not a streaming ticker: it does not poll automatically, fetch a live feed, or contact a provider. “Latest received” describes the newest stored event only and is not a feed-health guarantee.

The endpoint is read-only. It has no insert, update, delete, strategy, or order operation. Query limits and offsets are validated and bounded. Database errors are returned without exposing SQL text or connection details.
