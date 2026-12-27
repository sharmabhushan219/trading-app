# v0.50 — Reproducible Backtest Runs and Result Comparison

- Added `internal/reproducibility` for canonical input/configuration identity, SHA-256 result evidence, immutable run artifacts, verification, and run comparison.
- Added `cmd/tgrunrecord` to wrap only completed approval-gated multi-session offline paper-evaluation results; it re-verifies the exact dataset and the four history/master files against the source evaluation fingerprints.
- Added `cmd/tgruncompare` for identity/result matching, changed-dimension reporting, and available session-attribution metric deltas.
- Run IDs exclude wall-clock timestamps, filesystem paths, and result bytes; they include dataset identity, strategy/configuration, mode, code version, sessions, and sorted input fingerprints.
- Artifact publication is atomic and refuses to overwrite existing evidence.
- Tests cover identity stability, invalid fingerprints/session ordering, canonical JSON, tamper detection, no-overwrite behavior, and result comparison outcomes.
- No approval bypass, dataset mutation, broker access, live data, credentials, derivatives, or order submission. Strategy validation remains `NOT_ESTABLISHED`.
