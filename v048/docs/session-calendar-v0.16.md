# v0.16 — Exchange Session Calendar and Availability

## Scope

This release adds an offline, configurable exchange-session calendar and a session-aware `replay.AvailabilityResolver` implementation. It supports fixed intraday bars, daily bars, weekly bars, and monthly bars. It also represents split sessions, shortened sessions, explicit closures, and weekend rules.

The included `testdata/session_calendar_fixture.json` is a **synthetic teaching fixture**. Its dates, closure, and shortened session are not an official NSE calendar and must not be treated as market facts.

## Calendar completeness

A calendar declares:

- Exchange and IANA timezone.
- Inclusive coverage start and end dates.
- Trading sessions with one or more open/close segments.
- Weekend days.
- Explicit closed dates with reasons.

Every date in the declared coverage must be classified as a session, a configured weekend, or an explicit closure. An unclassified weekday causes calendar loading to fail. This prevents an accidentally truncated calendar from silently shifting weekly or monthly candle completion.

## Timestamp conventions

All internal candle timestamps represent **candle start**. The resolver converts the candle timestamp to the calendar's exchange timezone and then:

- Intraday: requires the start to align to a segment open plus an integer number of intervals. Availability is start plus interval duration. If a bar runs beyond the segment close, it is accepted only when that segment explicitly allows a partial final bar; availability is the segment close.
- Daily: requires the candle to start at the first session segment's open. Availability is the final segment's close.
- Weekly: requires the candle to start at the first session open in the Monday–Sunday calendar week. Availability is the final session close in that week.
- Monthly: requires the candle to start at the first session open in the calendar month. Availability is the final session close in that month.

Weekly/monthly resolution requires the calendar to cover the entire calendar week/month. The resolver will not infer a period's last session from a partial calendar file.

## CLI examples

```bash
go run ./cmd/tgsessiondemo \
  --calendar testdata/session_calendar_fixture.json \
  --instrument NIFTY50 --interval 15m \
  --timestamp 2026-12-18T09:15:00+05:30
```

Daily:

```bash
go run ./cmd/tgsessiondemo --interval 1d \
  --timestamp 2026-12-18T09:15:00+05:30
```

Weekly:

```bash
go run ./cmd/tgsessiondemo --interval 1w \
  --timestamp 2026-12-14T09:15:00+05:30
```

Monthly:

```bash
go run ./cmd/tgsessiondemo --interval 1mo \
  --timestamp 2026-12-01T09:15:00+05:30
```

Shortened-session partial final bar:

```bash
go run ./cmd/tgsessiondemo --interval 30m \
  --timestamp 2026-12-24T12:45:00+05:30
```

A date declared as a closure (2026-12-25 in the synthetic fixture) is rejected as a non-trading date.

## Causal simulation integration

`cmd/tgsimulation` accepts an optional `--calendar` path. When both `--causal` and `--calendar` are provided, the session-aware resolver is used; otherwise the existing fixed intraday resolver remains the default.

```bash
go run ./cmd/tgsimulation --causal \
  --calendar testdata/session_calendar_fixture.json \
  --master testdata/instrument_master.csv \
  --provider fixture \
  --input testdata/complete_intraday_candles.csv \
  --date 2026-12-18 --from 09:15 --to 09:45 \
  --series NIFTY50:15m,SYNTH_NIFTY_20261222_26000_CE:1m,SYNTH_NIFTY_20261222_26000_PE:5m \
  --report-json output/calendar-causal-report.json
```

## Limitations

- No official exchange calendar is bundled.
- No broker connectivity, live feed, or order functionality is added.
- The resolver computes idealized bar completion. It does not model network latency, exchange dissemination delays, or quote/tick arrival.
- Actual exchange calendars must be independently verified and supplied with complete coverage before they are used for market research.
- Weekly/monthly source candle timestamp conventions vary by provider; any source that does not follow Trading Gate's documented first-session-open convention needs a source-specific normalization adapter.
