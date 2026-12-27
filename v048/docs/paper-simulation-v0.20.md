# v0.20 — End-to-end offline cash-equity paper simulation

## What is now connected

`internal/papersimulation` composes the existing dataset audit, causal event-time replay, strategy adapter, and long-only cash-equity paper portfolio. A simulation is rejected unless the dataset audit passes. Strategy candidates become pending simulated orders; eligible orders fill at a later candle open. The same event-time batch that generated a signal is processed before the new order exists, preventing same-candle fills.

The runner produces a JSON-ready report containing the audit and replay summaries, orders, fills, cash ledger, positions, realised P&L, end-of-data closing marks, unrealised P&L, and ending equity. Closing marks use the last observed candle close for each held instrument.

## Run the included synthetic smoke test

From the repository root:

```bash
go run ./cmd/tgpaper \
  --master testdata/instrument_master.csv \
  --input testdata/paper_equity_fixture.csv \
  --provider fixture \
  --symbol RELIANCE \
  --interval 1m \
  --date 2026-12-18 \
  --from 09:15 \
  --to 09:20 \
  --cash 100000 \
  --quantity 2 \
  --report output/paper-simulation-report.json
```

The default fixture is synthetic. The bundled `close-momentum-demo` strategy buys after a higher close and exits after a lower close; it exists only to exercise the pipeline. It is not a recommended strategy and its results say nothing about real-market performance.

Optional risk controls are `--max-order-value` and `--max-position-value`, both expressed in rupees; zero disables the respective limit.

## Implementing a real research strategy

Implement `strategy.BatchStrategy`, return explicit `TargetInstrument` values, and pass it to `papersimulation.Run`. Signals must identify a cash-equity instrument in the supplied master. The adapter maps entry candidates to buys and exit candidates to sales of the currently held long quantity. Bias remains descriptive and does not cause short positions.

## Safety and limitations

- Offline historical CSV only; no live feed, broker API, authentication, or external order execution.
- Cash equities only; long positions only; no derivatives or short selling.
- Simulated market orders fill at the next eligible candle open. Fees, taxes, slippage, partial fills, queue position, and intrabar execution are not modelled yet.
- End-of-data valuation is a close-price mark, not a liquidation simulation.
- The demo strategy is deliberately simplistic; a production research strategy needs explicit entry/exit rules, warm-up handling, position-state reconciliation, and out-of-sample validation.
- A passing code test or synthetic fixture run does not establish profitability or readiness for real-money use.
