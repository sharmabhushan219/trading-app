# v0.40 — Historical Research Dataset Selection & Evaluation

- Added `internal/datasetcompare` to verify and compare multiple immutable local datasets.
- Added per-instrument/interval coverage bounds, pairwise range relationships, shared timestamps, relative-only timestamps, and exact OHLCV/bid/ask overlap comparisons.
- Added source-hash metadata comparison and optional byte verification of supplied original local source files.
- Integrity-rejected candidates remain visible in the report; pairwise candle comparison involving them is blocked.
- Conflict examples are bounded while total conflict counts include all overlaps.
- Explicitly disabled automatic dataset selection and dataset merging; no conflict resolution or authenticity ranking is performed.
- Added `cmd/tgdatasetcompare`; report creation refuses to overwrite existing evidence.
- Added tests for conflicting and identical candles, coverage differences, source matching, tamper blocking, candidate validation, and output overwrite protection.
- Offline local-file comparison only; no network, broker connection, credentials, live data, derivatives, or orders.
