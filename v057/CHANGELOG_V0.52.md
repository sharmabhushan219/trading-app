# v0.52 — Consolidated Research Reports and Analytics

- Added `internal/researchreport` to consolidate existing pipeline, coverage, immutable run, run-comparison, and robustness evidence.
- Added `cmd/tgresearchreport` with required pipeline evidence and optional coverage/run/robustness/comparison inputs.
- Validates approval decision counts and selected-dataset status before summarizing the pipeline.
- Verifies immutable run artifact run identity and result digest, then cross-checks the run against the exact completed pipeline evaluation and selected approved dataset.
- Verifies v0.51 robustness report digest and requires the linked run to appear in its baseline/scenario set.
- Validates comparison outcomes and requires the comparison to reference the supplied run.
- Aggregates coverage series completeness, issue counts, expected/observed/missing candles, and multi-session performance attribution.
- Adds a deterministic consolidated report SHA-256 and atomic create-without-overwrite persistence.
- Explicitly labels older pipeline/coverage/comparison artifacts as structurally validated but unsigned; does not imply coverage is cryptographically bound to a dataset.
- Strategy validation remains `NOT_ESTABLISHED`; approval, coverage findings, and synthetic fixtures are not profitability or future-performance claims.
- No broker connections, credentials, live feeds, derivatives, or external orders.
