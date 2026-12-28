# v0.63 — Research Run Dataset Binding

- Added a pure cross-layer validator for immutable research artifacts and
  PostgreSQL-registered historical datasets, including manifest SHA-256 pinning.
- Added migration 000004 and an immutable research-run / registered-dataset binding table (unique per run/dataset pair).
- Rechecked registered dataset identity inside the insert transaction and verified current candle-count/provenance readiness before binding.
- Added CLI commands to create and inspect bindings.
- Added a read-only Gin API for binding inspection.
- Kept normalized-dataset hashes distinct from original source-CSV hashes.
- No existing candle, dataset, import-run, or strategy data is rewritten.
- No strategy evaluation, backtest, broker connection, or order API is added.
