# v0.39 — Historical Research Evidence Consolidation

- Added `internal/researchreadiness` to combine dataset provenance/integrity and per-instrument historical quality evidence.
- Added `cmd/tgresearchreadiness` with dataset, optional source, optional calendar, minimum-bar, and output arguments.
- Dataset integrity is checked before normalized candles are read for quality assessment; rejected/tampered datasets are blocked.
- Daily candles are isolated for depth and calendar assessment; datasets without daily candles report quality as not assessed.
- Consolidated report explicitly separates exploratory research readiness from strict strategy validation.
- Added tests for valid source match, tampered normalized data, no-daily-candle datasets, and non-overwriting report output.
- Offline only; no broker connection, credentials, or orders.
