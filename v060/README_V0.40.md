# v0.40 — Historical Research Dataset Selection & Evaluation

## Purpose

v0.40 compares two or more already-ingested local datasets and produces an
explicit evidence report. It does **not** decide which source is authentic,
rank datasets by a single score, merge data, or resolve conflicting candles.

## Command

Run from the repository root. Repeat `--dataset name=directory` at least twice.
Optional `--source name=file` arguments verify the original local source bytes
against the source hash recorded in that dataset's manifest.

```bash
go run ./cmd/tgdatasetcompare \
  --dataset v039=output/datasets/v039-daily-fixture \
  --dataset second=output/datasets/second-daily-fixture \
  --source v039=testdata/stock_backtest_daily_fixture.csv \
  --source second=testdata/second_daily_fixture.csv \
  --output output/research/dataset-comparison-v040.json
```

Names must be unique. The output path must not already exist; previous evidence
is never overwritten. A candidate whose integrity check fails is retained in
the report as `BLOCKED_INTEGRITY`, and every pair involving it is blocked from
candle comparison. Verified candidates continue to be compared.

## Report interpretation

- `datasets`: dataset ID and hashes, source-check status, registry/integrity
  status, row counts, and first/last timestamp bounds per instrument/interval.
- `same_dataset`: whether two manifests resolve to the same normalized dataset
  ID.
- `same_manifested_source_sha256`: whether the manifests declare identical
  source hashes. This is a metadata comparison unless `--source` is supplied.
- `range_relation`: `SAME_RANGE`, `LEFT_RANGE_WIDER`, `RIGHT_RANGE_WIDER`,
  `PARTIAL_OVERLAP`, `DISJOINT`, `LEFT_ONLY`, or `RIGHT_ONLY`.
- `shared_timestamps`: timestamps present in both candidates for a series.
- `left_only_timestamps` / `right_only_timestamps`: timestamps present in only
  one candidate. They are relative differences, not proof of missing exchange
  sessions.
- `identical_overlaps` / `conflicting_overlaps`: exact normalized candle-value
  comparisons at shared timestamps. Fields checked are OHLCV and optional
  bid/ask. Up to ten conflict examples are included per series; total counts
  include every overlap.
- `selection_policy`: explicitly records that automatic selection is `NONE`
  and dataset merging is `DISABLED`.

## Important limitations

- SHA-256 detects byte changes; it does not identify or authenticate a publisher.
- A matching source file confirms byte equality with the supplied local file,
  not source authority, completeness, or exchange approval.
- First/last timestamps show range bounds, not continuous coverage. No missing
  session is inferred without a separately supplied calendar.
- Candle differences are reported, never averaged, corrected, or silently
  reconciled. Exact comparison is appropriate for canonicalized local CSV
  values; no floating-point tolerance is applied.
- Longer history is not automatically better or more trustworthy.
- Dataset selection remains a human evidence-review step. Strategy eligibility
  and validation remain separate.
- Offline local-file comparison only: no network, broker connection,
  credentials, live data, derivatives, or orders.

## Validation

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build ./...
```
