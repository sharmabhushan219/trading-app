# Trading Gate v0.67 — Durable Stream Cursor Reconciliation

## Scope

v0.67 complements the v0.66 local replay checkpoint with a startup recovery cursor reconstructed from PostgreSQL `market_events`. Accepted normalized quote events already store `Quote.SourceSequence` in their JSONB payload, so the durable cursor can be recovered without a new table or migration.

The CLI now combines two sources:

1. The local checkpoint file, which can include sequences consumed from rejected observations.
2. The highest persisted accepted source sequence and its exchange timestamp for each instrument, read from PostgreSQL.

For each instrument, the higher sequence is retained. If both sources report the same non-zero sequence but disagree on a non-zero exchange timestamp, startup fails with an integrity error instead of guessing. A local cursor can legitimately be ahead of PostgreSQL when the last observations were rejected and therefore were not stored as quote events.

## Crash-recovery behavior

In v0.66, a process could commit a quote row and stop before replacing the local checkpoint. On the next run, the old file alone could not prove that the quote had already been stored.

In v0.67, startup reads the highest accepted sequence from PostgreSQL and reconciles it with the local file before the monitor begins observing fixture frames. If PostgreSQL is ahead, its sequence advances the restored cursor. Replayed fixture frames at or below that sequence are suppressed by the existing monitor.

This is recovery by reconciliation, not a distributed transaction between PostgreSQL and the filesystem. PostgreSQL contains accepted quote events and is the durable source for accepted sequences; the local file remains useful for sequences consumed by rejected observations. Rejected observations are not persisted as quote events, so if the local file is unavailable, such observations may be evaluated again. They still pass through the same reliability checks before publication.

## PostgreSQL query semantics

`Repository.LoadQuoteStreamCursors`:

- scopes reads to one exact provider and `event_type = 'QUOTE'`;
- reads numeric, positive `payload.source_sequence` values only;
- returns the highest sequence per canonical instrument;
- uses `exchange_time` from that persisted quote;
- ignores older quote rows and legacy quote payloads without sequence metadata.

No schema migration is required. The database migration version remains 4.

## CLI

Use the same local-fixture command as v0.66:

```bash
go run ./cmd/tgangelonereliability \
  --input testdata/angelone_reliability_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

The output now includes `checkpoint_reconciliation` with counts for local cursors, database cursors, database-advanced cursors, local-ahead cursors and final reconciled cursors.

`--start-fresh` now means **ignore only the local checkpoint file**. Durable PostgreSQL cursors are still loaded and restored. This prevents that flag from accidentally re-publishing quote sequences already accepted by the database.

To test recovery when the local checkpoint file is absent without deleting or changing the existing file, provide a new path:

```bash
go run ./cmd/tgangelonereliability \
  --checkpoint output/checkpoints/v067-missing-file-test.json \
  --input testdata/angelone_reliability_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

When the existing database already contains the v0.66 accepted `RELIANCE` sequence 106 for provider `angelone-simulated-stream-v066`, this run should reconcile from PostgreSQL and publish zero new quote rows for the old fixture. The result depends on that persisted state; do not treat this expectation as a clean-database first-run result.

## Verification query

```sql
SELECT id,
       payload::jsonb ->> 'source_sequence' AS source_sequence,
       last_price,
       exchange_time
FROM market_events
WHERE provider = 'angelone-simulated-stream-v066'
  AND instrument = 'RELIANCE'
ORDER BY id DESC;
```

Compare row count before and after a replay. A recovered run should not append rows for source sequences already persisted.

## Limitations and safety

- Sequence identity is currently scoped by provider and instrument. A provider sequence reset across sessions would require a future session-aware cursor identity.
- The recovery query uses PostgreSQL JSONB and is intentionally specific to this repository.
- A missing local checkpoint means rejected-only sequence progress is not recoverable from PostgreSQL; those frames can be re-evaluated.
- No exactly-once guarantee is claimed for arbitrary providers or sequence-reset behavior.
- This remains offline fixture replay only. It adds no network client, live data session, authentication, credentials, broker session, or order capability.
