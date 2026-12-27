# Trading Gate v0.25 — source review and remaining work

## Confirmed project boundary

This project is an offline educational research and paper-simulation console:
- Cash equities only.
- Long positions only.
- Local historical CSV and synthetic fixtures only.
- No broker authentication, live quotes, broker order APIs, or real-money execution.
- A simulated market order fills at a later eligible candle open, not on the signal candle.
- The stock screener and single-stock evaluator produce diagnostic candidates only.

## v0.25 review fixes

1. Removed the optional Angel One live quote bridge and its credentials/configuration files. The dashboard health endpoint now reports `OFFLINE_PAPER_ONLY`.
2. The dashboard startup command rejects non-loopback listen addresses.
3. Dataset resolution now evaluates symlinks and rejects files that resolve outside `testdata`.
4. Paper accounting uses checked integer arithmetic for quantity multiplication, cash, cost basis, realised P&L, mark-to-market, gross exposure and risk calculations.
5. Order quantity must be a multiple of the instrument lot size.
6. Direct candle processing is transactional: if a later order in the same candle fails, earlier fills from that call are rolled back.
7. Screener requests are capped at 10,000 rows and duplicate instrument/date decision keys are rejected.
8. Trade count represents completed exit fills rather than the raw number of buy and sell fills.
9. Volatility, Sharpe and Sortino are explicitly per-event-batch descriptive metrics. They are not annualised because event-time batches are irregularly spaced.
10. If replay stops with an error or risk stop, the partial report marks open positions using the latest causal marks available at that point.

## Important interpretation limits

- The current stock screener consumes prebuilt 15:10 IST snapshots and completed-period daily/weekly/monthly ATH history. It is not yet a historical strategy runner.
- The screener does not create paper orders. The paper simulation currently runs its explicitly named close-momentum demonstration strategy.
- The current audit and simulation request are single-session. A multi-day portfolio backtest needs session-by-session audit, exchange calendar integration, daily risk reset semantics, and persistent portfolio state across sessions.
- End-of-run equity is marked to the last available close; open positions are not forcibly liquidated.
- Fees, taxes, slippage, partial fills, bid/ask spread, liquidity constraints, market impact and intrabar order sequencing are not modelled.
- Synthetic fixtures validate plumbing and deterministic behavior only. They do not validate strategy performance.

## Remaining milestones, in dependency order

1. **Causal stock-decision adapter:** define a replay contract that derives the 15:10 decision snapshot only from candles available by that decision time, loads only completed prior daily/weekly/monthly periods, reconciles position state from the paper portfolio, and emits explicit cash-equity targets. No direct conversion of arbitrary screener CSV rows into orders.
2. **Multi-session backtest orchestration:** process multiple exchange sessions chronologically, preserve portfolio state, apply daily loss controls with an explicitly defined reset boundary, and prevent duplicate decisions across sessions.
3. **Data quality and provenance:** validate source coverage, missing sessions, duplicate candles, symbol identity, timestamp convention, corporate actions and survivorship limitations. Keep source metadata in each report.
4. **Execution-cost model:** add configurable fees, taxes, slippage and spread assumptions before interpreting P&L.
5. **Research analytics:** add per-trade attribution, exposure timeline, benchmark comparison, and train/validation/out-of-sample separation. Do not infer annualised metrics until the sampling frequency and calendar are explicit.
6. **Frontend runtime maintenance:** replace the vendored React 16 UMD runtime with a current maintained version while preserving fully offline startup.

## Verification performed for v0.25

The release is accepted only after `go test ./...`, `go vet ./...`, focused race tests, TypeScript type-checking where the compiler is available, the web API smoke test, and archive integrity verification. The bundled browser application is served from the Go binary and does not require a frontend dev server at runtime.
