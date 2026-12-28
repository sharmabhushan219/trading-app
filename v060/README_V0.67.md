# Trading Gate v0.67

## Durable Stream Cursor Reconciliation

v0.67 improves v0.66 replay recovery by reconstructing the latest accepted source sequence per instrument from persisted PostgreSQL quote events and reconciling it with the local checkpoint before replay starts.

### Features

- PostgreSQL recovery cursor derived from existing `market_events.payload.source_sequence` JSONB values.
- Local and database cursor reconciliation, preserving the higher sequence per instrument.
- Integrity failure on equal-sequence, non-zero exchange-time conflicts.
- Recovery when the local checkpoint file is missing or behind the persisted quote history.
- Explicit report of local/database cursor counts and reconciliation decisions.
- `--start-fresh` ignores only the local file; database recovery remains enabled.
- No database migration; migration version remains 4.

### Install and verify

Extract the v0.67 overlay into the existing project root. It does not replace `go.mod`, `go.sum`, `.env`, migrations or existing data.

```bash
go test -race -count=1 ./internal/marketstream/reliability ./internal/marketstream/angelonefixture ./internal/marketdata
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

### Run

Load the existing `TRADING_GATE_DATABASE_URL`, then run:

```bash
go run ./cmd/tgangelonereliability \
  --input testdata/angelone_reliability_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

See `docs/STREAM_CHECKPOINT_DATABASE_RECONCILIATION_V067.md` for recovery semantics, test cases and SQL verification.

All functionality remains local-fixture/offline and paper-only. No live market connection, credentials or order execution is provided.
