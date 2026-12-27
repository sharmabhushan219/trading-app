# Trading Gate v0.37 — Historical Data Quality and Eligibility

v0.37 adds a standalone, offline quality assessment for daily cash-equity history. It is intentionally separate from the stock decision/ATH signal evaluator.

## New package and command

- `internal/stockquality` evaluates daily history per instrument.
- `cmd/tgstockquality` reads a local daily-candle CSV, optional explicit exchange calendar, and optional caller-declared provenance JSON.
- Reports include history range and bar count, configurable depth status, expected/observed sessions, missing/unexpected dates, provenance status, lifetime-ATH status, strategy-eligibility status, reasons, and limitations.

## Run

```bash
go run ./cmd/tgstockquality \
  --input testdata/stock_backtest_daily_fixture.csv \
  --calendar testdata/session_calendar_fixture.json \
  --minimum-daily-bars 3 \
  --output output/research/data-quality.json
```

Omit `--calendar` to receive `calendar_status: NOT_ASSESSED`. The default minimum depth is 200 daily bars; it is a configurable research policy threshold, not a universal market rule.

Optional provenance JSON is a map keyed by uppercase instrument, for example:

```json
{
  "RELIANCE": {
    "source_name": "Example local archive",
    "source_kind": "historical_csv",
    "retrieved_at": "2026-12-27T09:00:00+05:30",
    "evidence_reference": "local-import-batch-001",
    "listing_date": "1977-01-01",
    "listing_to_date_complete_declared": true
  }
}
```

These fields are declarations only. The engine deliberately reports provenance as `UNVERIFIED`; it does not authenticate the provider, archive, listing date, or completeness claim. Consequently, it never marks lifetime ATH as verified. `COMPLETE_WITHIN_DECLARED_COVERAGE` means only that observed sessions match the supplied calendar inside the covered date range; it does not prove the calendar itself is authentic.

Eligibility rules are conservative:
- `INELIGIBLE` when configured historical depth is insufficient or calendar coverage is explicitly incomplete.
- `NOT_ASSESSED` when no decisive failure is found but required evidence (such as calendar or independently authenticated provenance) is absent.
- This version does not emit `ELIGIBLE`; that requires a future independently verifiable provenance and coverage contract.

## Validation

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Offline historical data quality only. No broker connection, credentials, authentication, or orders.
