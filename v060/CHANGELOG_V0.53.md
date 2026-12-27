# v0.53 — End-to-End Offline Acceptance Testing

- Added `internal/acceptance` to orchestrate an end-to-end synthetic acceptance profile across ingestion, dataset provenance, registry, research approval, coverage, causal replay, reproducibility identity, and consolidated reporting.
- Added `cmd/tgacceptance` with explicit local fixture inputs and a fresh output-directory requirement.
- Added a fail-closed acceptance assertion proving a short-history dataset is blocked before the evaluator callback is invoked.
- Added causal availability acceptance for cash-equity 1-minute candles; events must be delivered strictly after candle completion and in chronological batches.
- Added reproducible run-identity checks across different creation timestamps and changed configuration fingerprints.
- Added tampered-dataset rejection and no-overwrite checks for pipeline/consolidated evidence.
- Added sealed acceptance summary with nine named checks and report SHA-256.
- Acceptance `PASS` indicates software integration behavior only; underlying research remains blocked where history is insufficient and strategy validation remains `NOT_ESTABLISHED`.
- No broker connections, credentials, live feeds, derivatives, or external orders.
