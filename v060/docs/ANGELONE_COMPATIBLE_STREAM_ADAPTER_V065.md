# v0.65 — Angel One-compatible stream adapter architecture (offline fixture only)

## Scope

v0.65 adds `internal/marketstream/angelonefixture`, a fixture replay adapter that implements the existing `marketstream.QuoteStreamProvider` interface. It normalizes local simulated quote messages into `marketdata.Quote`, then the existing `marketpipe.Pipeline` wraps them as canonical events and the existing PostgreSQL sink persists them.

This is not an Angel One SmartAPI wire-protocol implementation. The JSONL frame format is a Trading Gate test envelope. It does not open sockets, make HTTP/WebSocket requests, authenticate, read or store brokerage credentials, create broker sessions, or expose order functionality. The existing historical decoder under `internal/marketdata/angelone` remains a separate local payload decoder.

## Components

- `internal/marketstream/angelonefixture`: strict JSONL fixture loader, explicit token-to-canonical-instrument mapping, quote validation and connection-state replay.
- `cmd/tgangelonefixture`: local fixture replay into PostgreSQL through the common market pipeline.
- `testdata/angelone_stream_fixture.jsonl`: three simulated quotes, a heartbeat, a disconnect and a reconnect.
- `testdata/angelone_stream_token_map.json`: local token mapping used by the fixture only.

## Replay semantics

The provider starts in `DISCONNECTED`, enters `CONNECTED` when replay begins, accepts quote and heartbeat frames only while connected, enters `DISCONNECTED` on a disconnect frame, and requires a reconnect frame before accepting later quotes. Reconnect transitions are explicitly bounded by `--max-reconnects`. A fixture that ends while disconnected is rejected. The provider is single-use so a replay cannot silently reuse mutated connection state.

Exchange timestamps are parsed as RFC3339/RFC3339Nano and normalized to UTC. Receipt timestamps come from the injectable local clock and are also normalized to UTC. Provider tokens are resolved only through the supplied local map; unmapped tokens and unrequested canonical instruments are rejected.

## Run

From the project root, load the existing PostgreSQL environment, then:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"

go run ./cmd/tgangelonefixture \
  --input testdata/angelone_stream_fixture.jsonl \
  --token-map testdata/angelone_stream_token_map.json \
  --symbols RELIANCE \
  --max-reconnects 2
```

The command writes provider `angelone-simulated-stream` quote events through the existing PostgreSQL market-event sink. Replaying the same fixture again is expected to create additional quote-event rows; this fixture replay is an event log, not an idempotent historical candle import.

Inspect the most recent events:

```sql
SELECT id, provider, instrument, event_type, exchange_time, last_price
FROM market_events
WHERE provider = 'angelone-simulated-stream'
ORDER BY id DESC
LIMIT 10;
```

## Safety and interpretation

Every emitted event is synthetic fixture data. It must never be described as a live Angel One quote or used to infer actual market prices. It is suitable for testing token normalization, quote validation, timestamp handling, pipeline delivery, PostgreSQL persistence and deterministic reconnect-state behavior only. No migration is required.
