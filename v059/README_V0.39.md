# v0.39 — Historical Research Evidence Consolidation

## Purpose

v0.39 combines existing offline evidence into one report. It does not introduce
new trading signals or promote incomplete data to strict strategy eligibility.

## New command

```bash
go run ./cmd/tgresearchreadiness \
  --dataset output/datasets/reliance-daily \
  --source path/to/original-source.csv \
  --calendar testdata/session_calendar_fixture.json \
  --minimum-daily-bars 200 \
  --output output/research/readiness.json
```

`--source` and `--calendar` are optional. The report path must not already
exist; the command refuses to overwrite prior evidence.

## Report interpretation

- `integrity_status`: local normalized dataset and manifest integrity result.
- `source_check`: `MATCH`, `MISMATCH`, `ERROR`, or `NOT_PERFORMED`.
- `verified_rows`: rows accepted by dataset integrity inspection.
- `daily_rows`: daily candles available for the historical quality assessment.
- `research_readiness`: `BLOCKED`, `INTEGRITY_VERIFIED_QUALITY_NOT_ASSESSED`, or
  `EXPLORATORY_ONLY`.
- `strict_strategy_validation`: remains `NOT_ESTABLISHED`; this report does not
  prove strategy eligibility.
- `historical_quality`: the existing per-instrument depth, calendar,
  provenance, lifetime-ATH, and eligibility assessments.
- `readiness_reasons`: reasons for the overall assessment and each instrument.

A tampered/rejected dataset is blocked before its candles are passed to the
quality assessor. A dataset without daily candles can pass byte-integrity
verification while historical depth and calendar quality remain unassessed.

## Important limitations

- SHA-256 verifies byte equality; it does not authenticate the publisher.
- A local source hash match does not establish source authority or completeness.
- Calendar assessment is limited to the supplied calendar's declared coverage.
- A configured bar count does not prove listing-to-date history or lifetime ATH.
- `EXPLORATORY_ONLY` is not a recommendation or a statement that a strategy is
  valid. Strict strategy validation remains separate.
- Offline historical research only: no broker connection, credentials, or
  orders.

## Validation

The milestone was checked with `go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...`, `go build ./...`, and a CLI
integration run using the bundled daily fixture and synthetic session calendar.
