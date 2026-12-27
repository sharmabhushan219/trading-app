# Strategy-to-paper-order integration — v0.19

This increment completes the first end-to-end bridge between a batch strategy
and the offline cash-equity paper portfolio.

## Signal contract

A strategy candidate now carries an explicit `TargetInstrument`. The target is
not inferred from the source candle: multi-instrument strategies may evaluate
one set of symbols and nominate a different, explicit cash-equity contract.
The paper adapter rejects missing targets and all non-equity instruments.

## Candidate-to-order mapping

`NewSignalOrderSink` maps:

- `EntryCandidate` to a pending `BUY` for the configured entry share quantity.
- `ExitCandidate` to a pending `SELL` for the entire currently-held long
  position in the nominated equity.

Order IDs are deterministic within one replay run (`PAPER-000001`, etc.).
The adapter requires strategy name and evaluation availability time. It does
not use signal bias to infer order side; the candidate kind is authoritative.

An order's `EligibleAfter` may equal its creation/availability timestamp. This
allows it to fill at the next replay candle whose start equals the time at which
the prior candle's data became available. The causal batch handler processes
all current batch opens before evaluating the strategy, so the new order cannot
fill against the batch that created it.

## Integrated batch flow

`NewBatchPaperTradingHandler` composes the batch strategy adapter with
`Portfolio.ProcessCausalBatch`:

1. Process eligible prior orders at the current batch's candle opens.
2. Evaluate the full event-time batch.
3. Convert emitted candidates into pending paper orders.
4. Consider those orders only in a subsequent batch.

The portfolio is snapshotted before batch processing. If event processing,
context cancellation, or strategy evaluation fails, mutable portfolio state is
restored so the batch does not leave partial fills or orders behind.

## Boundaries and remaining work

This remains an offline simulation. It has no broker order path, live market
data path, or real-money execution. It is deliberately limited to long-only
cash equities. The portfolio is not yet durable across process restarts, and
there is no end-to-end user-facing simulation CLI/report in this increment.

Fees, taxes, slippage, liquidity/partial fills, corporate actions, and exchange
halts are not yet modeled. Results must not be treated as realistic execution
forecasts until those assumptions are explicitly modeled and tested.
