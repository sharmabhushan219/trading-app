# Trading Gate v0.32 — Historical Research Context

This milestone adds `internal/researchcontext`, an offline utility that derives completed daily, weekly, and monthly context from canonical daily cash-equity candles.

## Safety and data semantics

- Input must be daily (`1d`/`day`) OHLCV candles. Intraday input is rejected.
- Candles must pass the existing OHLCV validation.
- Duplicate instrument/day observations are rejected.
- The `asOf` date is exclusive: candles stamped on or after that exchange-local date are not used.
- Weekly bars use Monday-based calendar weeks; monthly bars use calendar months.
- A weekly/monthly aggregate is returned only after its next calendar boundary has been reached.
- `SourceDays` reports how many daily candles contributed. It does not claim exchange-calendar completeness; holidays and missing sessions require a separately supplied exchange calendar/audit.
- No network access, broker integration, live feed, or order submission is added.

## Package API

```go
loc, _ := time.LoadLocation("Asia/Kolkata")
report, err := researchcontext.Build(dailyCandles, asOf, loc)
```

The report contains daily, weekly, and monthly completed bars per instrument, plus the latest completed bar for each timeframe. Current day/week/month data is excluded to avoid look-ahead.

## Validation

Run:

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

This package provides historical context primitives; it does not claim that the included fixtures represent complete real-market history or validate a profitable strategy.

## CLI

Build a research-context JSON report from a local daily CSV:

```bash
go run ./cmd/tgresearchcontext \\
  --input path/to/daily_equity_candles.csv \\
  --master testdata/instrument_master.csv \\
  --provider fixture \\
  --as-of 2026-12-25 \\
  --output output/research/context.json
```

The command resolves every symbol against the normalized instrument master and rejects anything that is not a cash equity. The `--as-of` date is exclusive in Asia/Kolkata; for example, `2026-12-25` excludes all candles stamped on December 25 and all future dates.
