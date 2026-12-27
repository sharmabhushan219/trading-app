# v0.51 — Controlled Strategy Configuration Sensitivity

- Added `internal/robustness` to compare immutable v0.50 run artifacts under controlled configuration variations.
- Added `cmd/tgrobustness` with a baseline and repeatable labelled `--scenario` artifacts.
- Require identical dataset ID/SHA-256, approval evidence, strategy identity, simulation mode, code version, session dates, and declared input fingerprints across scenarios.
- Require every variant to carry a distinct strategy/evaluation configuration fingerprint and run identity.
- Added baseline deltas and min/median/max/spread summaries for paper-simulation attribution metrics.
- Added deterministic report SHA-256 verification and atomic no-overwrite report output.
- Added tests for deterministic ordering, metric ranges, uncontrolled input changes, duplicate labels/run identities, tampering, and no-overwrite behavior.
- No strategy tuning, ranking, or automatic recommendation; approval gate and paper-only boundaries remain unchanged.
