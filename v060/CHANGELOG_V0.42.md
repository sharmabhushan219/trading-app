# v0.42 — Auditable Data Conflict Review

- Added `internal/conflictreview` to append structured review events to a local JSONL audit trail.
- Added sequential event numbering, SHA-256 hash chaining, append-time history validation, OS file locking, and file sync.
- Added explicit review outcomes and required evidence notes.
- Added `cmd/tgconflictreview` for recording review events.
- Added tests for append/read, hash-chain continuity, tamper detection, and invalid outcomes.
- Review outcomes never modify or select candle data; no source ranking, merging, or automatic resolution.
- Remains offline / synthetic / no broker orders or credentials.
