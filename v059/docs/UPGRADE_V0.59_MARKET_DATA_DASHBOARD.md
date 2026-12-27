# Incremental v0.59 update — PostgreSQL Market data screen

This archive continues v0.59. It does not introduce a new database migration or a new Go module dependency; it adds a read-only Gin endpoint and a dashboard screen over the existing `market_events` table.

## Safest update method

1. Stop the currently running `tgweb` process with Ctrl+C. Leave the PostgreSQL container running.
2. Back up the current `v059` source directory.
3. Extract the update archive to a temporary folder.
4. Copy the contents of the archive's inner `v059/` directory over the existing `v059/` directory. Do not delete the existing project directory.
5. Preserve your existing `.env`, `go.sum`, local `output/` data and Docker named volume. The archive intentionally does not include your `.env` or your generated `go.sum`.
6. The Compose file now defaults to `POSTGRES_HOST_PORT=5433`, matching the documented setup where a local Ubuntu PostgreSQL service already occupies 5432. Keep your `.env` settings and check the port if you changed it locally.

Do not run `docker compose down -v`; that command removes the named volume and its database contents. No schema migration is required for this dashboard endpoint because v0.59 migration 000001 already creates `market_events`.

## Verify and start

From the existing `v059` directory:

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

If this is a fresh checkout without `go.sum`, run `go mod tidy` first.

Load database settings and start the local UI:

```bash
set -a
source .env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${POSTGRES_HOST_PORT:-5433}/${POSTGRES_DB}?sslmode=disable"
go run ./cmd/tgweb --require-database
```

Open `http://127.0.0.1:8090`, choose **Market data**, and select **Refresh**. Previously persisted synthetic quote events should appear. If the database is empty, create demonstration data in a second terminal using `go run ./cmd/tgsynthstream --symbols INFY,RELIANCE,TCS --ticks 5 --interval 250ms`.

This is a read-only persisted-event view. It does not add automatic polling, a broker feed, live quote acquisition or order entry.
