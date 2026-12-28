# Trading Gate v0.66 — Stream Reliability, Replay Recovery and Data Quality

## Scope

v0.66 adds a provider-neutral reliability monitor for sequenced quote streams and an offline Angel One-style fixture runner. It evaluates source sequence continuity, duplicate/replayed messages, exchange-time regression, quote freshness and future-dated observations before accepted quotes enter `marketpipe`.

This is a local fixture/replay feature only. It has no network client, authentication, brokerage credentials, WebSocket session or order API.

## Reliability rules

- Sequence numbers are required and strictly increasing per canonical instrument. The optional provider-neutral `Quote.SourceSequence` field carries that source sequence into the normalized quote and is included in the existing JSON payload persisted in `market_events`; no schema migration is required.
- An equal sequence is counted as a duplicate and dropped.
- A lower sequence is counted as out-of-order and dropped. When the monitor is restored from a checkpoint, lower sequences are counted as replayed and dropped.
- A forward sequence gap is counted, including the number of missing sequence values. The current quote is accepted but carries an `ACCEPTED_WITH_SEQUENCE_GAP` status in the report. A downstream research gate can decide whether a gap makes a dataset unsuitable.
- An exchange timestamp earlier than the greatest trusted (fresh, non-future) timestamp is rejected as a timestamp regression.
- Quotes older than `--max-quote-age` or later than `--as-of + --max-future-skew` are dropped.
- A rejected quote with a new sequence advances the sequence cursor, but stale/future/regressed timestamps never move the trusted exchange-time watermark. This prevents the same rejected frame from being processed repeatedly without allowing bad timestamps to poison later freshness checks.

## Replay checkpoint

`internal/marketstream/reliability` supports a strict JSON checkpoint with a per-instrument last sequence and last exchange timestamp. Checkpoints are written by temp-file + fsync + rename and use mode `0600`.

The checkpoint is local recovery metadata; it is **not** transactionally coupled to PostgreSQL. A cursor may have a zero trusted exchange timestamp if only rejected frames have been observed for that instrument; the sequence cursor is still usable for replay suppression. If the process crashes after PostgreSQL accepts a quote but before the checkpoint is replaced, a retry can publish that quote again. The delivery guarantee is therefore at-least-once across that failure window, not exactly-once. The report and documentation must not describe this as atomic DB/filesystem recovery.

## CLI

```bash
go run ./cmd/tgangelonereliability \
  --input testdata/angelone_reliability_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2 \
  --max-quote-age 5s \
  --max-future-skew 1s \
  --as-of '2026-12-28T09:15:06+05:30'
```

The `--as-of` default is fixed to the fixture's reference time so results are deterministic. Change it when evaluating a different fixture window.

Default checkpoint: `output/checkpoints/angelone-v066-reliability.json`.

A second run with the same checkpoint resumes from the stored cursor. The bundled fixture's already-seen sequences are dropped as replay/duplicate and no additional quotes are published. `--start-fresh` deliberately ignores an existing checkpoint and starts over; use it only when you intentionally want a new replay and understand that accepted quotes will be inserted again under the v0.66 provider key.

## Expected first-run fixture summary

The fixture contains 10 frames: 7 quote frames, one heartbeat, one disconnect and one reconnect. Expected reliability results:

- quotes observed: 7
- quotes accepted/published: 4
- duplicates: 1
- out-of-order sequence: 1
- sequence-gap events: 1
- missing sequence values: 2
- timestamp regressions: 1
- stale quotes: 1
- future-dated quotes: 0

The second run with the saved checkpoint should accept/publish zero quotes, count six older frames as replayed and one equal sequence as a duplicate.

## PostgreSQL verification

```sql
SELECT id, provider, instrument, event_type, exchange_time, last_price
FROM market_events
WHERE provider = 'angelone-simulated-stream-v066'
  AND instrument = 'RELIANCE'
ORDER BY id DESC;
```

The first run should add four accepted quote events. The second run should add none. To inspect sequence metadata as well:

```sql
SELECT id, payload::jsonb ->> 'source_sequence' AS source_sequence, last_price, exchange_time
FROM market_events
WHERE provider = 'angelone-simulated-stream-v066'
  AND instrument = 'RELIANCE'
ORDER BY id DESC;
```


## Database and research safety

No SQL migration is required. Existing data is unchanged. Stale/duplicate/out-of-order quote frames are not published. Sequence gaps are visible in the reliability report but the latest quote is accepted so the consumer can retain a current snapshot; research approval remains a separate gate. The fixture does not authenticate official SmartAPI payload compatibility.
