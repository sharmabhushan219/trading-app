# Paper trading causal integration foundation — v0.18.1

This increment connects the cash-equity paper portfolio to the existing causal
replay batch contract without coupling strategy implementations to accounting.

## Batch processing contract

`Portfolio.ProcessCausalBatch` performs these operations in order:

1. Validate the batch envelope and each event's resolved cash-equity instrument,
   symbol identity, event-time fields, and candle data.
2. Process eligible pending orders against candle open prices in the batch.
3. Invoke the supplied evaluation callback only after all batch candles have
   been processed.
4. Orders submitted by the callback are therefore not eligible to fill against
   the same batch; they wait for a later eligible candle.

The method requires instrument-resolved events. It does not connect to a broker,
consume live feeds, or submit real orders. The caller remains responsible for
running the strategy inside the callback and explicitly translating strategy
candidates into validated paper orders.

## Current limitation

The callback is intentionally generic. This increment does not yet add a
strategy-signal-to-order adapter, durable paper portfolio storage, transaction
rollback across a whole batch, or an end-to-end CLI. A later integration should
preflight all events and make batch portfolio changes atomic before treating the
engine as suitable for long-running simulations.
