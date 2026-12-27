# Trading Gate v0.58 — Historical Data Quality Certification

## Purpose

v0.58 adds a conservative, read-only historical-data quality assessment for immutable datasets. It brings dataset integrity, source-byte comparison, instrument-level daily-history depth, interval coverage, OHLCV validation, zero-volume review flags, exchange-calendar coverage, and corporate-action limitations into one report.

The assessment is evidence only. It does **not** grant research approval, change the existing 200-daily-bar default in the approval workflow, validate a strategy, or establish profitability.

## New components

- `internal/datacertification`: creates a scoped quality assessment after dataset integrity inspection.
- `cmd/tgdatacertify`: command-line report generator.
- `internal/webapp/quality.go`: local dashboard catalog and certification endpoints.
- Dashboard screen: **Data quality**.

## CLI usage

```bash
go run ./cmd/tgdatacertify \
  --dataset output/datasets/v058-example \
  --source testdata/stock_backtest_daily_fixture.csv \
  --calendar testdata/session_calendar_fixture.json \
  --minimum-daily-bars 200 \
  --output output/research/data-quality-v058.json
```

`--source` and `--calendar` are optional. Omitting the calendar makes exchange-session completeness `NOT_PROVIDED` and requires review. The default minimum is 200 daily bars per instrument. The output path must be new; reports are written with exclusive creation and are never overwritten.

## Dashboard usage

1. Start the local server with `go run ./cmd/tgweb` from the project root.
2. Open `http://127.0.0.1:8090` and choose **Data quality**.
3. Select an immutable dataset already published under `output/datasets`.
4. Optionally select the original CSV source for byte-hash comparison.
5. Select a locally supplied exchange calendar JSON file when available.
6. Run the assessment and review instrument-level, interval-level, issue and limitation details.

The dashboard reads local project files only. It does not upload data, access the network for market data, or connect to a broker.

## Status meanings

- `BLOCKED_INTEGRITY`: manifest, normalized candles, or supplied source hash failed verification. Candle quality assessment does not proceed.
- `QUALITY_REVIEW_REQUIRED`: one or more configured quality checks are missing or incomplete, such as daily depth, calendar coverage, zero-volume review flags, or integrity warnings.
- `QUALITY_CHECKS_PASS_WITH_LIMITATIONS`: configured checks passed within the declared scope, but important limitations remain.

`research_eligibility` is always `NOT_GRANTED_BY_QUALITY_REPORT`. The separate research approval process remains authoritative.

## What is checked

- Dataset manifest, normalized candle hash and registry inspection before reading candle data.
- Optional source CSV SHA-256 comparison.
- Per-instrument daily-bar count against the configured diagnostic threshold.
- Per-instrument and per-interval bar counts and coverage against the supplied exchange calendar.
- OHLCV validity using the existing market-data validator.
- Zero-volume candles are flagged for source-specific review; they are not automatically treated as invalid.
- Weekly and monthly interval checks only establish period presence, not provider-specific OHLCV aggregation equivalence.
- Dataset-level and instrument-level reasons are preserved in a new JSON report with a SHA-256 fingerprint.

## Corporate actions and adjusted prices

The candle file and its manifest do not establish whether historical prices have been adjusted for splits, bonuses, rights issues, dividends or other corporate actions. v0.58 therefore reports:

- corporate-action status: `NOT_ASSESSED`
- adjusted-price status: `UNKNOWN`
- review required: `true`

Do not treat long-history price comparisons or lifetime-high claims as fully certified from this report alone.

## Verification

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...

cd frontend
npm run check
npm run build
```

## Offline boundary

v0.58 remains offline, synthetic-compatible and paper-only. No broker connection, credentials, live feeds, derivatives, manual real-order ticket or external order execution is provided.
