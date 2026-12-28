# Changelog — v0.68

## Added
- Final offline MVP acceptance matrix and release checklist.
- Historical milestone ledger to prevent duplicate feature work.
- Repeatable local Go verification script with timestamped evidence log.
- Release boundary and known-limitations documentation.

## Deliberately unchanged
- Go application packages and strategy behavior.
- PostgreSQL schema; migration version remains expected at 4 unless a separately approved migration is introduced later.
- Existing dataset, import, binding, trace, simulation, stream and checkpoint records.
- `go.mod`, `go.sum`, `.env`, local credentials and user data.

## Acceptance status
- Implementation of prior milestones through v0.67: recorded as completed according to user-run evidence.
- v0.68 local release gate: pending execution in the user's `v060` checkout.
- Full MVP acceptance: pending completion of the manual checks in `docs/V068_FINAL_ACCEPTANCE.md`.
