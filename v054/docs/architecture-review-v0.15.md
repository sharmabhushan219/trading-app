# Trading Gate v0.15 – Architecture Review Addendum

## Status

The v0.14.1 review identified candle availability time and same-time synchronization as prerequisites for multi-timeframe strategy evaluation. v0.15 implements the first causal replay contract for fixed intraday bars.

## Delivered

- `replay.Event` now carries `AvailableAt` in causal replay.
- `AvailabilityResolver` abstracts the candle-completion rule.
- `FixedIntradayAvailabilityResolver` supports fixed intraday intervals and rejects daily/calendar intervals.
- `replay.OrderIntoBatches` orders by availability time and groups equal-time events.
- `replay.DeliverBatches` validates the batch contract and delivers each availability group once.
- `instrumentreplay.RunCausalBatches` resolves provider-scoped instrument metadata before grouping.
- `strategy.BatchStrategy` receives all events available at one instant in one call.
- `strategy.NewBatchReplayHandler` records the full evaluation event set in signal provenance.
- `simulation.RunCausal` performs the dataset integrity audit before causal replay.
- `cmd/tgsimulation --causal` runs the unified audited causal path.

## Verified synthetic behavior

For the bundled 2026-12-18 fixture:

- 38 valid candles are delivered in 30 event-time batches.
- The first availability time is 09:16 IST.
- The last availability time is 09:45 IST.
- At 09:30 IST, a 09:29 1-minute option bar, a 09:25 5-minute option bar, and a 09:15 15-minute index bar are delivered in one batch.
- A 09:15 15-minute candle is not delivered at 09:16 when a 09:15 1-minute candle completes.
- The complete dataset passes the integrity audit.
- The intentionally incomplete dataset is blocked before the replay handler is called.

## Remaining limitations

1. The fixed resolver models idealized bar-completion time, not broker/network delivery latency.
2. Daily, weekly and monthly bars require an exchange-session-aware resolver that accounts for holidays, early closes and session boundaries.
3. The current event model is candle-based. Tick/quote events and intra-candle stop-trigger simulation need a separate event representation and execution assumptions.
4. Same-time batching makes all simultaneous completions visible together. It does not reconstruct exchange/network arrival order within that instant.
5. The current fixtures are synthetic. Provider timestamp conventions, actual option candle availability and historical bid/ask coverage remain unverified.
6. The batch interface is infrastructure only. No actual stock or NIFTY strategy implementation, paper fill engine, fees, slippage, P&L or portfolio ledger is included.
7. The legacy `replay.Run` and `instrumentreplay.Run` APIs remain available for diagnostics and are deprecated for multi-timeframe strategy evaluation.

## Recommended next step

Before strategy logic is added, define the exchange-session calendar abstraction for daily/weekly/monthly candle availability and specify how timestamped quotes/ticks will be represented in historical simulation. Then implement a deterministic strategy state lifecycle against `EventBatch` without introducing look-ahead.

## Verification

The release was built and verified with fresh test runs:

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
```

All passed in the build environment. The complete causal simulation produced 38 events in 30 batches; the incomplete dataset was blocked before replay.
