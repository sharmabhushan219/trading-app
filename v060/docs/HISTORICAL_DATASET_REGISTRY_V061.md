# Historical Dataset Registry — v0.61

## Data model

`historical_datasets` records a successfully captured historical dataset slice.
The deterministic dataset key is derived from provider, instrument, interval,
source-file SHA-256 and requested time range. Coverage bounds and candle count
come from the events actually published by the pipeline.

`historical_import_runs` records each import attempt. The run begins in STARTED
state. A successful candle batch is followed by one transaction that creates
the dataset row and marks the run COMPLETED. A duplicate/contract rejection is
recorded as REJECTED; other capture errors are FAILED.

The source filename is stored as a basename, not an absolute local path. No
credentials or full source file contents are stored in these tables.

## Consistency boundary

Historical candle persistence is an atomic batch. Dataset registration and run
completion are atomic with each other, but they follow the candle transaction.
If the second transaction fails, the CLI makes that limitation explicit and
tries to mark the run FAILED. The stored candles are never silently removed or
rewritten. Investigate such a case before re-importing the same rows.

## Volume semantics

Historical CSV rows carry a volume value and are marked `PROVIDED`. Quote
snapshot-derived candles continue to use `UNAVAILABLE`; v0.61 does not change
that distinction.

## Migration policy

Migration 000003 is additive. It creates two registry/audit tables and indexes.
No `ALTER`, `UPDATE` or `DELETE` is performed on existing candles or events.
Migration rollback drops only the newly introduced registry tables and should
not be used after import audit data has become important.
