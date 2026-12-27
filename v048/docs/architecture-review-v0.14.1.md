# Trading Gate Architecture Review — v0.14.1

**Release type:** Correctness and architecture stabilization  
**Baseline:** Uploaded v0.14 project snapshot  
**Execution scope:** Offline fixtures and diagnostic simulation only

## 1. Executive summary

The v0.14 codebase is a useful modular-monolith prototype. The main stabilisation work focused on correctness at data boundaries and aligning the replay/strategy handler contracts. Existing components were retained; no framework, ORM, broker connection, network access, or order functionality was added.

The release does **not** make the project a production trading system or a validated backtesting system. The fixtures are synthetic, and multi-timeframe event availability still needs a dedicated design before NIFTY strategy evaluation can be considered causal.

## 2. Changes in v0.14.1

### 2.1 Timestamp parsing and canonical representation

- A timestamp without an explicit UTC offset is now interpreted in the configured exchange location (default `Asia/Kolkata`) rather than implicitly as UTC.
- A timestamp with an explicit offset preserves its instant and is represented in the exchange location.
- `Candle.Timestamp` is documented and treated internally as the candle-start timestamp.
- The CSV reader records source and canonical conventions in its report.
- End-labelled fixed-duration intraday candles can be normalized by subtracting the interval duration.
- Generic end-labelled daily/weekly/monthly normalization is rejected because it requires an exchange-session/period calendar; subtracting a fixed 24-hour duration is not correct for calendar candles.

### 2.2 Numeric and candle validation

The shared candle validator rejects NaN and positive/negative infinity in OHLCV and optional bid/ask values. It also validates required identity fields, positive OHLC prices, OHLC bounds, non-negative volume, and bid/ask ordering. Replay, audit, and ATH evaluation use the same validator instead of applying narrower, inconsistent checks.

### 2.3 Canonical replay event contract

`replay.Event` now carries:

- sequence number;
- canonical candle-start timestamp;
- candle;
- optional resolved instrument metadata.

Raw replay leaves instrument metadata nil. Instrument-aware replay resolves it and emits the same event/handler type. The strategy interface consumes this canonical event, so its replay adapter can be passed directly to the unified simulation handler.

Duplicate candle identities are rejected in replay. Equal-start-time events use deterministic instrument/interval tie-break ordering; this is for reproducibility only and must not be interpreted as exchange arrival order.

### 2.4 ATH history validation

The stock ATH evaluator now requires an explicit decision `AsOf` time (or receives it from the stock decision snapshot). It validates:

- expected intervals: daily `1d`, weekly `1w`, monthly `1mo` (documented aliases accepted);
- full candle invariants, not just the High field;
- strictly chronological bars;
- no duplicate bars within the same daily date, ISO week, or calendar month;
- no current or future daily session, ISO week, or calendar month relative to the decision time.

The decision snapshot is authoritative for the as-of time and exchange timezone. This prevents a caller from accidentally evaluating an entry using a current, incomplete daily/weekly/monthly candle.

### 2.5 Quote freshness

Quote freshness checks now require both the exchange timestamp and local receipt timestamp to be present, non-future, and within the configured age window.

### 2.6 CLI behavior

The stock ATH diagnostic accepts `--as-of` (RFC3339). This makes the completed-period cutoff explicit and reproducible.

## 3. Verification performed

The following checks passed in the build environment after the changes:

| Check | Result |
|---|---|
| `go test ./...` | Passed |
| `go test -race ./...` | Passed |
| `go vet ./...` | Passed |
| `go test -cover ./...` | Passed; package coverage reported |
| Complete synthetic unified simulation | PASS; 38 candles, 0 missing bars, 0 errors, 0 warnings |
| Incomplete synthetic unified simulation | INCOMPLETE; 33 missing bars; replay correctly blocked |
| Synthetic stock ATH diagnostic | Passes with completed historical bars before the supplied as-of date |
| Synthetic stock decision / scheduler diagnostics | Entry/exit candidate and persistence tests pass |

CLI packages currently have no direct statement coverage; their commands have been exercised manually. The core package tests cover the business logic. CLI integration tests remain an improvement item.

## 4. Important remaining design issue: candle availability and causal replay

The replay engine currently orders events by **candle-start timestamp**, then uses instrument and interval as deterministic tie-breakers.

That is not enough for a multi-timeframe trading strategy. For example, a 15-minute candle labelled 09:15 represents the interval 09:15–09:30. Its final OHLC values are not available at 09:15. A 1-minute candle labelled 09:15 represents 09:15–09:16 and becomes available much earlier.

Therefore, a replay that delivers both solely by candle-start time could expose a completed 15-minute candle before it would have been known in real time. A deterministic order is not automatically a causally correct order.

**Do not implement or evaluate the multi-timeframe NIFTY strategy on this replay contract yet.** The next design task must introduce explicit event availability/completion time and a same-availability-time batch or equivalent synchronization contract. Calendar intervals (daily/weekly/monthly) also need exchange-calendar-aware completion times.

## 5. Other open risks and limitations

1. **No real provider adapter has been verified.** Instrument importers use synthetic fixtures. Their scaling, columns, token semantics, timestamp conventions, and contract fields must be checked against official source files before real data can be trusted.
2. **No authoritative exchange calendar is bundled.** Holidays, special sessions, early closes, weekly/monthly period boundaries, and instrument-specific no-trade intervals must be supplied or modelled explicitly.
3. **Coverage audit is expectation-driven.** It checks declared series and windows; it cannot know whether an absent one-minute option candle means missing data or legitimately no trade without quote/trade-volume semantics and a documented provider policy.
4. **Prices use `float64`.** This is adequate for current fixtures and diagnostics, but monetary accounting, tick rounding, fees, and simulated fills should use integer tick units or a well-defined decimal representation.
5. **No persistent database exists yet.** The scheduler uses a local JSONL ledger. A database design and transactional idempotency are still future work.
6. **No execution simulator exists.** The project validates and replays data and produces diagnostic candidates; it does not simulate fills, slippage, brokerage charges, taxes, P&L, or portfolio state.
7. **No live feeds or broker sessions are present.** All current provider behavior is offline fixture behavior.
8. **Concurrency tests are useful but bounded.** A passing race detector only covers execution paths exercised by tests.

## 6. Recommended next milestone

Before strategy implementation, design and test a **causal event-time replay layer**:

- distinguish candle start time from `AvailableAt`/completion time;
- derive intraday availability from interval boundaries and session rules;
- require calendar-aware availability for daily/weekly/monthly candles;
- deliver events with equal availability times as one batch, or provide an explicit flush/batch boundary;
- define deterministic ordering inside a batch without treating it as market arrival order;
- add look-ahead tests where a 15-minute close must not be visible before its close time;
- verify the same replay produces identical event batches and outputs.

After that, implement strategy state machines against batches of completed market information, not merely a stream sorted by candle-start timestamp.

## 7. Release decision

v0.14.1 is suitable as a stabilized **offline engineering foundation** for continued development. It is not approved as a live trading system or for claims about strategy performance. The causal event-time replay work is a prerequisite for valid multi-timeframe strategy backtesting.
