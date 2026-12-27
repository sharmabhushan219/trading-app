# Trading Gate v0.41 — Historical Data Conflict Investigation

This milestone adds `internal/datasetinvestigation` and `cmd/tgconflictinvestigate`.

The investigator verifies each local dataset's provenance/integrity before reading normalized candles. It reports every overlapping candle conflict with exact left/right values and right-minus-left deltas for OHLCV and optional bid/ask fields. It classifies differences as price, volume, or both and preserves an explicit unresolved conclusion.

It does **not** rank sources, select values, merge datasets, correct candles, or modify source datasets. SHA-256 checks are local integrity evidence, not publisher authentication. Offline research only; no broker connections, credentials, or orders.

## Example

```bash
go run ./cmd/tgconflictinvestigate \
  --dataset base=output/datasets/v040-base \
  --dataset alternate=output/datasets/v040-alternate \
  --source base=testdata/stock_backtest_daily_fixture.csv \
  --source alternate=testdata/dataset_compare_alternate_fixture.csv \
  --output output/research/conflict-investigation-v041.json
```

The command refuses to overwrite an existing report. The output includes dataset IDs, manifest/source hashes, source checks, integrity status, conflict timestamps, field-level values and differences.
