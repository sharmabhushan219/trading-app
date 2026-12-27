# Angel One read-only market-data adapter — v0.27

## Purpose and boundary

This milestone adds the first provider-specific boundary for Angel One SmartAPI historical candles, restricted to NSE cash-equity data. It is a **decoder and request-contract scaffold only**. It does not authenticate, make HTTP requests, open WebSockets, retrieve account information, or submit orders. The rest of Trading Gate continues to consume `marketdata.Candle` and the existing `MarketDataSource` contracts; strategy and paper-simulation packages do not import Angel One types.

The project remains offline-first and paper-only. All automated tests use synthetic response fixtures.

## What is implemented

Package: `internal/marketdata/angelone`.

- `HistoricalRequest` holds provider identifiers plus the Trading Gate canonical instrument name. Only the `NSE` exchange is accepted in this milestone; non-NSE segments are rejected.
- `HistoricalRequest.Payload()` creates the SmartAPI historical-candle request body using `exchange`, `symboltoken`, `interval`, `fromdate`, and `todate`.
- Request dates are formatted in `Asia/Kolkata` at minute precision.
- Supported intervals are mapped to SmartAPI names: `1m`, `3m`, `5m`, `10m`, `15m`, `30m`, `1h`, and `1d`.
- The documented per-request date-range limits are checked before a payload is produced: 30, 60, 100, 100, 200, 200, 400, and 2000 days respectively.
- `ParseHistoricalResponse` decodes the documented row shape `[timestamp, open, high, low, close, volume]` into the existing canonical `marketdata.Candle` type.
- Provider timestamps are normalized to `Asia/Kolkata`; canonical interval names are lower-case (`1m`, `5m`, etc.).
- Invalid OHLCV, duplicate timestamps, malformed rows, provider failure responses, and timestamps outside the requested half-open range are rejected.

## Data flow

```text
Angel One historical response (future transport boundary)
                 |
                 v
internal/marketdata/angelone decoder
                 |
                 v
canonical marketdata.Candle
                 |
                 v
existing validation / dataset audit / causal replay
                 |
                 v
existing stock strategy and paper simulation
```

Provider-specific symbol tokens must be resolved to the Trading Gate canonical instrument and checked against the local cash-equity instrument registry before strategy evaluation. This milestone accepts the canonical instrument explicitly in `HistoricalRequest`; a later instrument-master adapter can supply that mapping.

## Provider facts used

The official SmartAPI documentation describes the historical candle endpoint, supported intervals, maximum request windows, and six-value candle rows. The official live-market-data documentation separately describes quote modes, while WebSocket Streaming 2.0 describes a streaming feed. Those are deliberately not implemented in this first milestone; streaming tick aggregation needs its own design and data-quality tests.

## Not implemented / acceptance gates

1. No HTTP transport or authentication implementation.
2. No instrument-master download or token-to-symbol resolver.
3. No live quote polling or WebSocket streaming.
4. No tick-to-candle aggregation from streaming events.
5. No retry, throttling, pagination, or provider availability policy.
6. No UI control that enables external data access.

Before a future transport is considered, tests must prove symbol-token identity, timezone handling, candle timestamp convention, missing/duplicate bar handling, date-window splitting, bounded request behavior, and safe redaction of sensitive headers. The live-data transport must remain read-only and must have no dependency path to order APIs.

## Verification

The package tests exercise payload construction, timezone formatting, interval mapping, successful response decoding, canonical candle conversion, and rejection of malformed/provider-error/duplicate data. They use synthetic JSON only and perform no network access.
