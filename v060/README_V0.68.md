# Trading Gate v0.68 — Offline MVP Release & Final Acceptance

**Milestone type:** release engineering, acceptance evidence, operating documentation and packaging readiness.

**This release intentionally adds no new trading, market-data, streaming, database, strategy or broker feature.** Those capabilities have already been implemented in earlier milestones. v0.68 consolidates their evidence and provides a repeatable release verification entry point so the project does not cycle through duplicate feature work.

## What v0.68 adds

- A milestone ledger distinguishing implemented capabilities from verified evidence and remaining limitations.
- A final acceptance matrix for the existing offline application.
- `scripts/verify-v068.sh`, a repeatable local Go test/race/vet/build gate.
- Release and operating-boundary documentation.
- A release-readiness decision checklist.

## What v0.68 does not do

- No new schema or database migration.
- No GORM AutoMigrate and no destructive database operation.
- No broker login, live feed, credentials, account access or order API.
- No change to strategy rules or approval thresholds.
- No claim that short/synthetic data validates a strategy.
- No automatic deletion or reset of checkpoints, reports, datasets or PostgreSQL data.

## Apply

Extract this overlay into the existing `v060` project root, preserving all existing files. It does not replace `go.mod`, `go.sum`, `.env`, application source or database files.

## Verify

From the project root:

```bash
bash scripts/verify-v068.sh
```

The script writes a private, timestamped verification log under `output/release/`. It runs the Go test suite with the race detector, `go vet`, and `go build`. It does not connect to PostgreSQL or any external service.

Database and dashboard smoke checks are documented separately in `docs/V068_FINAL_ACCEPTANCE.md`; they require the operator's local environment. A successful Go gate alone does not mark the entire release accepted.

## Release status

v0.68 is **prepared for local acceptance**, not certified complete merely by installing this overlay. Complete the acceptance matrix and record actual command output before calling the release accepted.
