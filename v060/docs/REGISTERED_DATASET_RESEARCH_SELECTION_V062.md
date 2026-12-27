# Registered Dataset Research Selection — v0.62

## Purpose

Resolve a PostgreSQL-registered historical dataset into a read-only evidence report before any later research workflow consumes it. This milestone is deliberately a gate, not an evaluator.

## Evidence checked

1. The dataset exists and has registry status `REGISTERED`.
2. The provenance metadata is `HISTORICAL_CANDLE` and `PROVIDED` volume.
3. The registered candle count matches the stored rows for the exact provider, instrument, interval, and inclusive registered coverage range.
4. Every matching stored candle is final and carries `HISTORICAL_CANDLE` / `PROVIDED` provenance.
5. The observed first and last candle timestamps match registered coverage.
6. At least one completed import-run audit is linked to the registered dataset ID.

## Outcomes

| Outcome | Meaning |
|---|---|
| `BLOCKED_INTEGRITY` | One or more registry/storage/audit checks failed. |
| `BLOCKED_INSUFFICIENT_HISTORY` | Daily dataset is below the configured daily-bar minimum. |
| `EXPLORATORY_ONLY` | Daily dataset passed checks and met the minimum depth screen. Strict validation remains unestablished. |
| `INTERVAL_SPECIFIC_REVIEW_REQUIRED` | Non-daily data needs an interval-specific readiness policy. |

## API

`GET /api/research/datasets/:id/readiness`

Optional query parameter: `minimum_daily_bars` (1–100000; default 200).

The route returns HTTP 400 for an invalid ID or threshold, 404 for a missing dataset, 503 if PostgreSQL is not configured, and 200 with an assessment when the evidence read succeeds. An assessment may still report a blocked eligibility status.

## CLI

`go run ./cmd/tgresearchdataset --dataset-id ID [--minimum-daily-bars 200]`

## Important schema limitation

The current `candles` table does not contain a `dataset_id` foreign key. The assessment scopes stored candles by provider, instrument, interval, and the dataset's registered coverage interval. The original source SHA-256 is preserved in the dataset registry and import-run audit, but individual candle rows are not stamped with that checksum. This makes the report a storage-consistency check, not cryptographic per-row source attribution.

## Non-goals

- No automatic approval of a strategy or dataset.
- No strategy execution, portfolio simulation, or backtest.
- No calendar-completeness or corporate-action certification.
- No broker integration, external feed, order endpoint, or credential handling.
- No schema migration and no mutation of existing historical records.
