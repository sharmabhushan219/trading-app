# Trading Gate v0.62 — Registered Dataset Selection & Research Readiness

v0.62 resolves a registered PostgreSQL historical dataset by ID and produces a conservative, read-only research-readiness report from registry metadata and the stored candle rows.

## What changed

- Added `internal/datasetselection`, a pure assessment package with explicit integrity, depth, and eligibility outcomes.
- Added `Repository.GetHistoricalDatasetResearchSnapshot`, which checks the registered dataset's provider/instrument/interval partition within its registered coverage window, counts final candles, and verifies at least one completed import audit.
- Added `GET /api/research/datasets/:id/readiness`.
- Added `cmd/tgresearchdataset` for the same assessment from the terminal.
- Added tests for intraday routing, daily minimum-bar screening, registry/candle count mismatch, non-final candles, coverage mismatch, and missing completed audit links.

## Important behavior

This release does not execute strategies, create backtest runs, or change dataset status. An assessment is a read-only resolution of one registered dataset ID.

Eligibility outcomes:

- `BLOCKED_INTEGRITY`: registry and stored-candle evidence do not reconcile.
- `BLOCKED_INSUFFICIENT_HISTORY`: daily candle count is below the configurable minimum (default 200).
- `EXPLORATORY_ONLY`: daily data passes the integrity checks and the minimum daily-bar screen. This is not strict strategy approval.
- `INTERVAL_SPECIFIC_REVIEW_REQUIRED`: the dataset is intraday or another non-daily interval; the daily gate does not apply.

`strict_strategy_validation` is always `NOT_ESTABLISHED` in this release.

The current candle schema does not carry a `dataset_id` on every candle. Storage consistency is therefore checked by provider, instrument, interval, and registered coverage bounds. The registry and import-run audit retain the source checksum, but the checksum is not independently stamped onto each candle row. This limitation is included in every report.

No SQL migration is required. No existing candles, import runs, or dataset registrations are modified.

## API

```bash
curl -sS 'http://127.0.0.1:8090/api/research/datasets/1/readiness'
```

Optional daily history threshold:

```bash
curl -sS 'http://127.0.0.1:8090/api/research/datasets/1/readiness?minimum_daily_bars=250'
```

## CLI

Load the existing local database configuration, then run:

```bash
go run ./cmd/tgresearchdataset --dataset-id 1
```

Change the default threshold when needed:

```bash
go run ./cmd/tgresearchdataset --dataset-id 1 --minimum-daily-bars 250
```

The command emits JSON and does not run a strategy.
