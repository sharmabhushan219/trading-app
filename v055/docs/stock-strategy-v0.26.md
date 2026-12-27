
# Trading Gate v0.26 — Causal stock strategy and multi-session backtest

## Strategy adapter

Package: `internal/stockstrategy`.

`stockstrategy.New` receives the local instrument master, provider namespace,
exchange timezone, completed-period history grouped by trading symbol, and a
position lookup callback. The callback is evaluated against the current paper
portfolio after eligible fills for the current causal batch have been processed.

The adapter only considers `1m` events available at exactly 15:10:00 IST.
Under the canonical candle-start convention, the event must have started at
15:09:00 and its availability time must be 15:10:00. This prevents using a
candle that has not yet completed. Other intervals and other availability
times produce no signal.

For an open long position, it checks the current completed snapshot price
against the previous completed daily candle's low. If below, it emits an
`ExitCandidate`; otherwise it holds. When flat, it runs the existing
`stockdecision` and `stockath` packages using only daily bars before the
decision date, weekly bars before the current ISO week, and monthly bars
before the current month. An entry candidate requires all three ATH checks
and a strict break above the previous completed daily candle's high.

The target instrument is explicitly resolved from the provider-scoped
instrument master and must be a cash equity. The paper signal sink converts
entry candidates to configured-quantity buys and exit candidates to sells
of the full open quantity.

## Multi-session runner

`papersimulation.RunSessions` takes chronological `SessionConfig` values
and a `BatchStrategy`. Each session is audited separately before replay.
A single portfolio and strategy instance are retained across sessions.
`RunSessionsWithFactory` constructs a portfolio-aware strategy after the
portfolio is created, allowing position-aware stock rules.

At the start of each session after the first, `BeginSessionRiskBaseline`
marks all open positions using the latest known close and resets the
daily-loss reference to current marked equity. If an open position has no
known mark, the runner fails closed rather than silently resetting risk.
The overall starting cash and portfolio ledger are not reset.

The audit dates must be unique and strictly chronological. Every selected
session must pass its own dataset audit before that session is replayed.
Replay events are limited to the audited session window. If a later session
fails, the report retains earlier session results and the current partial
portfolio state.

## Dashboard API

`POST /api/stock-backtest` accepts:

```json
{
  "dataset": "intraday_multi_day.csv",
  "provider": "fixture",
  "dates": ["2026-12-18", "2026-12-21"],
  "daily_dataset": "daily_history.csv",
  "weekly_dataset": "weekly_history.csv",
  "monthly_dataset": "monthly_history.csv",
  "from": "09:15",
  "to": "15:30",
  "cash": "100000",
  "quantity": 1,
  "max_order_value": "0",
  "max_position_value": "0",
  "max_gross_exposure": "0",
  "max_daily_loss": "0"
}
```

The API requires local CSV filenames under `testdata`, 1–100 unique dates,
and at least one 1-minute cash-equity series. The symbol universe is
established across all selected dates and then required for every date by
the audit. This catches a symbol missing entirely from one session, not
merely missing bars within a series.

The bundled `testdata/stock_strategy_multi_session_fixture.csv` contains two
complete synthetic sessions for RELIANCE, INFY and TCS. Matching daily and
weekly history is provided in `stock_backtest_daily_fixture.csv` and
`stock_backtest_weekly_fixture.csv`; the monthly history is in
`stock_backtest_monthly_fixture.csv`. Run dates `2026-12-18` and `2026-12-21`
to demonstrate a RELIANCE entry and next-session exit. These are generated
synthetic candles for deterministic integration testing, not actual market
data and not evidence of profitability.

## Verified behavior

The integration test `TestStockATHStrategyRunsAcrossSessionsWithNextOpenFills`
proves:

- The 15:10 snapshot from the completed 15:09 candle creates an entry signal.
- The entry fills at the next candle's open, not on the signal candle.
- Portfolio position state carries to the next selected session.
- The next session's 15:10 snapshot uses the prior session's completed daily
  low for exit evaluation.
- The exit fills at the next eligible candle open and closes the position.

## Known limitations

- The provided sample data is synthetic and not a full-session multi-day
  stock dataset; it is not suitable for judging strategy performance.
- Corporate actions, adjusted-price consistency, survivorship bias, official
  exchange holidays, brokerage charges, taxes, spread, slippage, liquidity,
  partial fills and market impact are not modelled.
- Daily/weekly/monthly source completeness and corporate-action adjustments
  remain the user's data-provider responsibility. The runner validates
  structure, chronology, instrument identity and as-of periods, but cannot
  establish the truth of external source data.
- Performance ratios remain per-event-batch descriptive values and are not
  annualised.
