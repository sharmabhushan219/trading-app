# Trading Gate v0.61 — Historical Dataset Registry

v0.61 adds a PostgreSQL-backed registry for historical CSV captures and an
append-only import-attempt audit trail. It is additive to v0.60.1 and keeps
existing candle and market-event rows untouched.

## What is added

- Reviewed SQL migration `000003_historical_dataset_registry`.
- `historical_datasets`: source checksum, instrument, interval, actual candle
  coverage, candle count, source kind, volume status and registration status.
- `historical_import_runs`: one record per capture attempt, including STARTED,
  COMPLETED, REJECTED (for duplicates) and FAILED outcomes.
- `tghistorycapture` computes a SHA-256 checksum of the source file and writes
  dataset registration and completion metadata after the atomic candle batch
  has succeeded. The registration + completion update is itself one DB
  transaction.
- Read-only Gin APIs for dataset and import-run discovery.
- A separate synthetic one-row fixture to test first registration and duplicate
  rejection without altering the v0.60.1 fixture or stored records.

The candle batch transaction and dataset-registration transaction are
separate. If PostgreSQL becomes unavailable after candle persistence but before
registry completion, the CLI reports that candles were stored but registry
completion failed; the import run is marked FAILED when possible and requires
reconciliation. No existing record is overwritten.

## Migration

From the `v060` directory, with the database URL loaded:

```bash
go run ./cmd/tgdb migrate-up
go run ./cmd/tgdb version
```

Expected migration version: `3 | dirty=false`.

Do not use GORM AutoMigrate, and do not drop or recreate the PostgreSQL volume.
The migration creates two new tables and indexes only.

## Verify a successful dataset registration

```bash
go run ./cmd/tghistorycapture \
  --input testdata/historical_dataset_registry_fixture.csv \
  --provider offline-csv-v061-fixture \
  --instrument NIFTY50 \
  --interval 15m \
  --from '2026-12-18T09:15:00+05:30' \
  --to '2026-12-18T09:30:00+05:30'
```

Expected: one event published, one dataset registered, and one COMPLETED import
run. The fixture is synthetic and must not be treated as market evidence.

Run the exact same command again. It should reject the duplicate candle and
record a REJECTED import attempt. It must leave the registered dataset and
candle count unchanged.

## Read-only APIs

- `GET /api/historical-datasets?instrument=NIFTY50&interval=15m`
- `GET /api/historical-datasets/{id}`
- `GET /api/historical-datasets/{id}/import-runs`
- `GET /api/historical-import-runs?instrument=NIFTY50&status=REJECTED`

List endpoints support bounded pagination (`limit` 1–100; `offset` 0–100000).
No endpoint in this release mutates or deletes registered datasets.

## Verify database rows

```sql
SELECT id, provider, instrument, interval, source_filename, source_sha256,
       coverage_start, coverage_end, candle_count, source_kind, volume_status, status
FROM historical_datasets
ORDER BY id DESC;

SELECT id, run_key, dataset_id, provider, instrument, interval, status,
       csv_valid_rows, events_read, events_published, error_message, started_at, completed_at
FROM historical_import_runs
ORDER BY id DESC;
```

## Existing v0.60.1 candle rows

Older candles are not automatically registered as datasets. Their original
source-file checksum may not be available, so v0.61 does not invent one. They
remain available in `candles` exactly as before. A future explicit legacy
reconciliation tool can register such rows only when the original provenance
is supplied and verified.

## Test commands

```bash
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

## Operating boundary

Local CSV fixtures only. No live market feed, broker credentials, broker
connection or order API is used. Historical dataset registration is provenance
management, not a research approval or strategy-validation certificate.
