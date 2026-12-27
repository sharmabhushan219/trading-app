# Trading Gate v0.33 — Calendar-aware historical research quality

## What changed

- Added `researchcontext.AuditCalendar` to compare observed daily equity candles with an explicitly supplied offline exchange calendar.
- Reports expected sessions, observed sessions, missing sessions, unexpected dates, and per-instrument completeness.
- `tgresearchcontext` accepts optional `--calendar <calendar.json>`.
- Without a calendar, reports `calendar_coverage.status = NOT_ASSESSED`; observed `source_days` are not presented as proof of completeness.
- With a calendar, incomplete coverage is reported as `INCOMPLETE`, not silently treated as valid. The command still writes research context so the data gaps can be inspected.
- Calendar timezone and declared coverage are checked. Weekends and holidays are taken only from the supplied calendar; no weekday/holiday guessing is performed.

## Run

```bash
go run ./cmd/tgresearchcontext \
  --input testdata/stock_backtest_daily_fixture.csv \
  --master testdata/instrument_master.csv \
  --provider fixture \
  --as-of 2026-12-25 \
  --calendar testdata/session_calendar_fixture.json \
  --output output/research/context.json
```

Inspect `calendar_coverage` in the output. `PASS` means every expected session in the declared calendar range from each instrument's first observed candle through the day before `as-of` has a daily observation. `INCOMPLETE` lists missing sessions. This does not authenticate the calendar or prove the correctness of the source OHLCV values.

## Scope

Offline historical research only. Cash equities only. No live feeds, broker authentication, credentials, derivatives, or order submission. The existing stock-strategy package is not changed by this milestone; this release adds a data-quality gate that should precede interpreting strategy research results.
