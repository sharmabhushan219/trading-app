# Trading Gate v0.42 — Auditable Data Conflict Review

## Purpose

v0.42 adds a human-authored review trail for conflicts found by v0.41. It records the conflict identity, both dataset IDs, candle key, outcome, evidence examined, optional reviewer label, and review time.

## Review outcomes

- `UNRESOLVED`
- `NEEDS_EXTERNAL_EVIDENCE`
- `LEFT_SOURCE_SUPPORTED`
- `RIGHT_SOURCE_SUPPORTED`
- `INSUFFICIENT_EVIDENCE`

A supported-source outcome records a reviewer assessment only. It does not certify a publisher, change the investigation report, alter candles, rank datasets, or authorize a research run to consume one source over another.

## Append a review event

Use the exact dataset IDs and candle timestamp from the v0.41 investigation report. Example values below refer to synthetic fixtures only:

```bash
go run ./cmd/tgconflictreview \
  --log output/research/conflict-reviews.jsonl \
  --conflict-id INFY-1d-2026-12-15-base-alternate \
  --left-dataset-id sha256:6c03bf19b341e80d07f253d425b5fcb1f3008c1408c45c1fff8bb8c9eee3f3e7 \
  --right-dataset-id sha256:dec79597509311069f6fcaa0deaa50dd43dbe3d50f4b451d2ed73e902db03267 \
  --instrument INFY \
  --interval 1d \
  --timestamp '2026-12-15T09:15:00+05:30' \
  --outcome UNRESOLVED \
  --evidence 'Compared local synthetic fixture values; no independent authoritative source was supplied.'
```

The log is JSON Lines, append-only through this command, protected by an OS file lock while appending, and hash-chained. Every append validates the existing history first; malformed, tampered, or broken history blocks further appends. Keep backups of the log. Hash chaining detects accidental or unsophisticated edits, but is not a digital signature and cannot prove who authored an event.

## Verify the review log

```bash
go run ./cmd/tgconflictreview \
  --log output/research/conflict-reviews.jsonl \
  --verify
```

Verification checks JSONL structure, sequential event numbers, previous-record links, allowed review outcomes, and each event's SHA-256 record hash. It does not prove reviewer identity or publisher authenticity.

## Safety and scope

Offline local files only. No broker connection, credentials, orders, automatic source selection, candle correction, or data mutation. Fixture prices are synthetic and are not historical-market evidence.
