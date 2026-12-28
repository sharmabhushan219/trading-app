# Trading Gate v0.66

## Stream Reliability, Replay Recovery and Data Quality

v0.66 adds a sequence-aware monitor for the offline Angel One-style fixture adapter.

### Features

- Duplicate and checkpoint-replay suppression.
- Per-instrument sequence-gap detection and missing-sequence counts.
- Out-of-order sequence and exchange-timestamp regression rejection.
- Stale and future-dated quote rejection.
- Atomic local replay checkpoint replacement using mode `0600`.
- Source sequence is persisted in the existing quote JSON payload for accepted events; no table migration is needed.
- Guarded provider adapter feeding only accepted quotes to the common market pipeline.
- Synthetic fixture CLI and regression tests.

### Install

Extract `Trading_Gate_v0.66_stream_reliability_recovery_overlay.zip` into the existing project root. The overlay does not replace `go.mod`, `go.sum`, `.env`, existing migrations or existing database records.

No database migration is required; migration version remains 4.

### Verify

```bash
go test -race -count=1 ./internal/marketstream/angelonefixture ./internal/marketstream/reliability ./internal/marketpipe/...
go vet ./internal/marketstream/angelonefixture ./internal/marketstream/reliability ./internal/marketpipe/...
go build ./internal/marketstream/angelonefixture ./internal/marketstream/reliability ./internal/marketpipe/...

go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

### Run

Load `TRADING_GATE_DATABASE_URL`, then run:

```bash
go run ./cmd/tgangelonereliability \
  --input testdata/angelone_reliability_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

The tool uses a deterministic `--as-of` fixture timestamp and stores a local checkpoint at `output/checkpoints/angelone-v066-reliability.json`. Run it again to verify replay suppression.

See `docs/STREAM_RELIABILITY_RECOVERY_V066.md` for expected counters, checkpoint semantics and PostgreSQL verification.

All behavior is offline/synthetic/paper-only. There is no live market connection, credential access or order execution.
