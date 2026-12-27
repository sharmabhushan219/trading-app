# Trading Gate v0.35 — Explainable Historical Stock Research

v0.35 adds a report layer around the existing daily/weekly/monthly ATH evaluator and 15:10 stock decision evaluator.

## What it reports

- Daily, weekly and monthly available-history highs, bar counts and supplied history ranges.
- Whether the decision price is at or above each supplied timeframe high.
- The existing 15:10 IST diagnostic action and its reasons.
- A separate previous-day-low exit assessment for an open paper position.
- Explicit limitations: available-history ATH is not lifetime ATH, calendar coverage is not assessed by this report, and strict strategy eligibility remains false.

The exit assessment is intentionally labelled as a 15:10 intraday candidate. It does not claim that the final daily close is below the previous day's low.

## Run a research report

From the project root:

```bash
go run ./cmd/tgstockresearch \
  --instrument RELIANCE \
  --daily testdata/stock_ath_daily.csv \
  --weekly testdata/stock_ath_weekly.csv \
  --monthly testdata/stock_ath_monthly.csv \
  --observed-at 2026-12-18T15:10:05+05:30 \
  --price 106 \
  --previous-day-high 105 \
  --previous-day-low 99 \
  --output output/research/stock-report.json
```

To test the exit diagnostic, add `--position-open` and supply a `--price` below the previous day's low.

## Validation

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build ./...
```

## Scope and safety

This milestone is offline historical research only. It does not connect to a broker, read credentials, fetch network data, place orders or execute real-money trades. The sample CSVs are fixtures, not authoritative exchange history.
