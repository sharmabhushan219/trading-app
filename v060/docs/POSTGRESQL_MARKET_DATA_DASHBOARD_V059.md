# PostgreSQL Market Data Dashboard (v0.59)

## Start prerequisites

1. Start the local PostgreSQL container.
2. Load `.env` in the shell and export `TRADING_GATE_DATABASE_URL` with the Docker host port (5433 by default; this avoids colliding with a local PostgreSQL service on 5432).
3. Apply migrations with `go run ./cmd/tgdb migrate-up`.
4. Start `go run ./cmd/tgweb --require-database`.

## Generate sample events

In another terminal, load the same environment and run:

```bash
go run ./cmd/tgsynthstream --symbols INFY,RELIANCE,TCS --ticks 5 --interval 250ms
```

The command writes 15 synthetic quote events when given three symbols and five ticks per symbol. It does not call a market-data service.

## Use the dashboard

1. Open `http://127.0.0.1:8090`.
2. Choose **Market data** in the sidebar.
3. Confirm the persisted event count and newest received timestamp.
4. Filter by provider and/or instrument, then choose **Apply filters**.
5. Use Previous and Next to browse pages of 25 rows.

The event table shows provider, instrument, event type, last price, optional bid/ask, exchange timestamp and received timestamp. Exchange time is the time supplied by the event; received time records when Trading Gate stored it.

## HTTP API

`GET /api/market-data/events`

Parameters:

| Parameter | Default | Limits |
|---|---:|---|
| `provider` | all | Up to 32 characters |
| `instrument` | all | Up to 100 characters; normalized to uppercase |
| `limit` | 25 | 1–100 |
| `offset` | 0 | 0–100000 |

The response includes `items`, `total`, `limit`, `offset`, `has_more`, `latest_received_at`, `providers` and `instruments`. Raw provider payload JSON is not returned. Events are sorted by `received_at DESC, id DESC`.

Example:

```bash
curl 'http://127.0.0.1:8090/api/market-data/events?provider=synthetic-stream&instrument=INFY&limit=25&offset=0'
```

## Troubleshooting

- HTTP 503: check that `TRADING_GATE_DATABASE_URL` was exported in the same terminal before starting `tgweb`.
- Empty result: run `tgsynthstream`, then refresh the screen.
- Connection refused: check `sudo docker compose ps` and confirm the host port in the DSN matches the Compose mapping.
- Invalid pagination: limit must be 1–100 and offset must be 0–100000.

This screen shows persisted history only. It does not poll continuously, represent real-time feed health, fetch external market data, or place orders.
