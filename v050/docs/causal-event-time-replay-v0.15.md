# Causal Event-Time Replay – v0.15

## Purpose

This release adds an event-time replay path so strategies do not receive a completed candle before the candle could have completed. It is an offline simulation component using synthetic fixtures only.

## Time model

Trading Gate now distinguishes:

- `Candle.Timestamp` / `Event.Timestamp`: canonical candle **start** time.
- `Event.AvailableAt`: time at which the completed candle becomes available to the strategy.
- `EventBatch.AvailableAt`: shared availability time for every event in the batch.

For fixed intraday bars, the default resolver computes:

`AvailableAt = CandleStart + IntervalDuration`

Examples in Asia/Kolkata:

| Candle | Start | Available |
|---|---|---|
| 1-minute | 09:15 | 09:16 |
| 5-minute | 09:25 | 09:30 |
| 15-minute | 09:15 | 09:30 |

The three example bars are delivered together in one 09:30 batch. A 15-minute NIFTY bar starting at 09:15 is not visible to a strategy at 09:16 merely because its start timestamp is 09:15.

## Same-time batching

All events with equal `AvailableAt` are grouped into one `EventBatch`. A batch-aware strategy sees the complete batch in one call. The deterministic order of events inside a batch is only for reproducible logs; it is not a claim about exchange or network arrival order.

The `strategy.BatchStrategy` contract and `strategy.NewBatchReplayHandler` adapter preserve the set of events that were available at evaluation time in signal provenance.

## Supported availability intervals

`FixedIntradayAvailabilityResolver` supports fixed intraday intervals: 1m, 3m, 5m, 15m, 30m and 1h (including the corresponding aliases handled by the market-data model).

Daily, weekly and monthly candles are rejected by this resolver. Their availability must be resolved from an exchange-session calendar, including holidays and shortened sessions. Trading Gate intentionally does not approximate a daily candle as a 24-hour bar.

## Important assumptions and limits

1. Source timestamps must already be normalized to canonical candle-start semantics. Use `ReadCSVWithOptions` with the correct source timestamp convention.
2. `AvailableAt` is an idealized bar-completion time. This release does not simulate broker/network delivery latency, exchange sequencing or quote/tick events.
3. A strategy must use the batch interface when decisions depend on multiple instruments or timeframes. The older single-event replay API is retained for diagnostics and is deprecated for strategy evaluation.
4. This availability model prevents a strategy from seeing a bar before its calculated completion time. It does not, by itself, prevent every possible form of look-ahead bias inside future strategy code. Strategy calculations must still use only prior completed data.
5. Intraday session/holiday validation remains the responsibility of the dataset audit and future session-calendar component.
6. This release remains offline and educational: no broker connections, live feeds, authentication, or order functionality.

## Run the causal simulation

From the module root (the directory containing `go.mod`):

```bash
go run ./cmd/tgsimulation --causal \
  --master testdata/instrument_master.csv \
  --provider fixture \
  --input testdata/complete_intraday_candles.csv \
  --date 2026-12-18 \
  --from 09:15 \
  --to 09:45 \
  --series NIFTY50:15m,SYNTH_NIFTY_20261222_26000_CE:1m,SYNTH_NIFTY_20261222_26000_PE:5m \
  --report-json output/causal-simulation-report.json
```

Expected synthetic-fixture summary: 38 events in 30 availability batches; first availability 09:16 and last availability 09:45.

A lower-level instrument-aware demonstration is also available:

```bash
go run ./cmd/tgcausalreplay \
  --master testdata/instrument_master.csv \
  --provider fixture \
  --input testdata/complete_intraday_candles.csv \
  --json output/causal-replay-summary.json
```

## Verification

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
```
