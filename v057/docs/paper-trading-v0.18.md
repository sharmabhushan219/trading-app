# Paper Trading v0.18 — Initial Cash-Equity Accounting Core

## Scope

This increment introduces an offline-only paper accounting package at
`internal/papertrading`. It supports cash-market equities and long positions
only. It has no broker API, live feed, order-routing, or real-money capability.

## Current contracts

- `Money` stores rupees as integer paise. Use `ParseMoney` for exact decimal
  input; prices arriving as market-data `float64` are converted to paise at the
  paper-execution boundary.
- `NewPortfolio` creates the starting-cash ledger entry.
- `SubmitOrder` accepts `BUY` and `SELL` market-next-open orders. A sell cannot
  exceed the currently available long quantity.
- `ProcessCandle` fills eligible pending orders at the supplied candle open.
  The caller must process pending orders **before** evaluating signals from
  that candle. `EligibleAfter` must be later than `CreatedAt`.
- A buy consumes cash and increases position quantity and cost basis. A sell
  releases proceeds, reduces cost basis proportionally, and updates realised
  P&L. Short positions are never created.
- Risk limits can cap order notional and position cost basis. A zero limit means
  that limit is disabled.
- Every fill creates a corresponding signed cash-ledger entry.

## Deliberate limitations in this increment

- This is a domain/accounting core, not yet connected to causal replay or the
  strategy signal sink.
- The caller supplies order IDs and explicit target instruments. The existing
  `strategy.Signal` still needs an explicit target-instrument contract before
  automated strategy-to-order conversion is safe.
- Orders are market-next-open only. There are no partial fills, slippage,
  brokerage, taxes, exchange fees, liquidity simulation, or corporate actions.
- `MaxPositionValue` currently limits invested cost basis, not mark-to-market
  exposure. A later risk layer should make this distinction explicit.
- The engine is in-memory; persistence and a complete run/report command are
  later integration work.
- Cash-equity instruments only (`Instrument.Type == EQUITY`); indices and
  derivatives are rejected.

## Required replay integration order

For each causal event-time batch:

1. Process eligible pending paper orders against the newly available candle
   opens, using resolved instrument identities.
2. Update marks and portfolio valuation from the batch.
3. Evaluate the strategy against the complete batch.
4. Convert validated candidates into orders with explicit target instruments
   and `EligibleAfter` strictly after the evaluation availability time.

This order prevents a candidate generated from a candle from filling against
that same candle. A robust integration must also define deterministic handling
when multiple instruments in a batch have pending orders.

## Verification

`go test ./internal/papertrading` covers money parsing, long entry, partial exit,
realised P&L, cash ledger consistency, next-candle eligibility, short-sale
rejection, non-equity rejection, and insufficient-cash rejection.
