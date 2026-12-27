# Trading Gate v0.49 — Historical Data Coverage and Quality Validation

## Scope

v0.49 adds an explicit-calendar coverage auditor for normalized candle CSV files. It is an offline evidence tool, not a data repair tool, provider authenticator, strategy validator, or approval bypass.

## New package and command

- `internal/coverageaudit`: reports per-instrument/per-interval coverage, missing expected exchange sessions, missing intraday candle starts, unexpected timestamps, duplicate rows, invalid OHLCV rows, and dates outside calendar coverage.
- `cmd/tgcoverageaudit`: writes a JSON report from a normalized candle CSV and an explicit session-calendar JSON.

## Run

```bash
go run ./cmd/tgcoverageaudit \
  --input testdata/complete_intraday_candles.csv \
  --calendar testdata/session_calendar_fixture.json \
  --output output/research/coverage-audit-v049.json
```

The supplied calendar defines the audit window. Daily and intraday expected coverage is measured across all declared sessions in that window, including missing leading/trailing data. Weekly and monthly intervals are checked for period presence; the tool does not assert that those bars equal a particular provider's aggregation convention. Intraday intervals supported for expected-start calculation are integer minute (`1m`, `5m`, `15m`, etc.) and integer hour (`1h`, `2h`, etc.) labels.

## Interpretation

- `COMPLETE_WITHIN_DECLARED_CALENDAR` means timestamps cover the expected starts within the supplied calendar window; it does not prove source authenticity or correctness.
- `INCOMPLETE` means expected bars/sessions are absent or unexpected timestamps are present.
- `PERIOD_PRESENCE_ONLY_AGGREGATION_NOT_VERIFIED` means weekly/monthly periods are present, but aggregation equivalence is not tested.
- Unsupported intervals remain `UNSUPPORTED_INTERVAL_EXPECTED_COUNT_UNKNOWN`.
- Parsing/validation issues from the CSV reader cause the CLI to stop rather than silently audit a partial parse. The audit API itself records duplicate, invalid OHLCV, missing identity, and out-of-calendar rows as report issues.

The tool does not modify source data and does not change the existing dataset approval gate. Dataset approval remains a separate, fail-closed step. Short synthetic fixtures remain exploratory and cannot establish strategy validity.

## Verification

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Offline / synthetic / paper-only. No broker connections, credentials, derivatives, or external orders.
