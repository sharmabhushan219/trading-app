# Trading Gate v0.53 — End-to-End Offline Acceptance Testing

## Purpose

v0.53 adds a repeatable acceptance profile over the existing offline research architecture. It exercises the end-to-end data/evidence path using bundled synthetic fixtures and explicitly checks fail-closed and integrity behavior.

The acceptance profile does **not** attempt to generate an approved strategy evaluation from the short fixture. It expects the fixture to remain below the configured per-instrument daily-bar threshold, and passes only when the research pipeline blocks evaluation before invoking the evaluator.

## New package and command

- `internal/acceptance`: orchestrates local fixture ingestion, dataset provenance/registry verification, research approval, calendar coverage, causal availability, deterministic run identity, consolidated report verification, tamper detection, and immutable-write checks.
- `cmd/tgacceptance`: runs the acceptance profile and writes a sealed `acceptance-report.json` plus all intermediate evidence into a fresh output directory.

## Run

From the `v053` project directory:

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...

go run ./cmd/tgacceptance \
  --source testdata/stock_backtest_daily_fixture.csv \
  --coverage-input testdata/complete_intraday_candles.csv \
  --calendar testdata/session_calendar_fixture.json \
  --minimum-daily-bars 200 \
  --output-dir output/acceptance/v053-run-001
```

The output directory must be new for the run. The ingestion and evidence writers refuse to overwrite existing datasets or reports. Use a new output directory for a subsequent acceptance run.

## Acceptance checks

The command currently verifies nine checks:

1. Normalize and publish a non-empty synthetic daily dataset.
2. Confirm dataset provenance, source-byte match, and valid registry status.
3. Confirm the short-history dataset is blocked and the evaluator callback is never invoked.
4. Run the intraday coverage audit against the explicit synthetic calendar and detect missing expected candles.
5. Run causal cash-equity replay and verify each 1-minute candle is delivered only at its completion time, in chronological batches.
6. Confirm a reproducibility run ID remains stable across creation timestamps and changes when declared strategy configuration changes.
7. Build, seal, write, and read back the consolidated research report.
8. Modify a copy of normalized candle bytes and confirm provenance verification rejects the tampered copy.
9. Confirm the pipeline and consolidated-report writers refuse to overwrite existing evidence.

A successful acceptance report has `status=PASS`, but its embedded research status is expected to remain `BLOCKED_BY_RESEARCH_APPROVAL`, with coverage `INCOMPLETE` and strategy validation `NOT_ESTABLISHED`.

## Output layout

```text
output/acceptance/v053-run-001/
  datasets/acceptance-fixture/
    candles.csv
    manifest.json
  reports/
    pipeline.json
    coverage.json
    consolidated.json
  checks/
    tampered-dataset/
      candles.csv
      manifest.json
  acceptance-report.json
```

## Interpretation and limitations

- `PASS` means the software components behaved as expected under this synthetic acceptance profile. It does not mean that the input dataset passed research approval.
- The included daily fixture has only a few bars per instrument. It must remain blocked by the configured minimum-history rule.
- The coverage fixture is intentionally incomplete relative to its declared calendar.
- Causal ordering is exercised with two synthetic cash-equity 1-minute candles. It does not validate a real exchange feed or market microstructure.
- Reproducibility identity checks prove deterministic identity from declared inputs; they do not create a genuine approved historical run.
- The consolidated report continues to state `NOT_ESTABLISHED` for strategy validation.
- SHA-256 proves local byte identity, not publisher authenticity or exchange authority.

Offline / synthetic-compatible / paper-only. No broker connections, credentials, live feeds, derivatives, or external orders.
