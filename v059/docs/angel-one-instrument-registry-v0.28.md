# Angel One local instrument registry — v0.28

## Purpose and boundary

This milestone connects the existing local Angel One scrip-master importer to the read-only historical-candle request contract. It is a local-file workflow only. It does not download the scrip master, authenticate, call SmartAPI, retrieve quotes, open a WebSocket, or submit orders.

## Implemented

- `ResolveCashEquity` resolves an exact `(provider, exchange, segment, token)` tuple through the validated provider-neutral instrument master.
- Only `NSE` / `NSE-EQ` cash equities are accepted. Index and derivatives tokens are rejected by the lookup boundary.
- Provider symbols ending in `-EQ` are normalized to the canonical strategy identity (for example, synthetic fixture `RELIANCE-EQ` becomes `RELIANCE`).
- `HistoricalRequestForToken` constructs the existing validated historical request only after successful local token resolution.
- `cmd/tgangelregistry` reports local import counts and can optionally resolve one token.

## Run against the synthetic fixture

```bash
go run ./cmd/tgangelregistry
go run ./cmd/tgangelregistry --token 2885
```

The token is an illustrative fixture value only, not a verified current provider token. The fixture contains non-production data.

## Explicit exclusions

No HTTP client, authentication, API keys, WebSocket, live market data, order endpoint, or real-money execution is present. The CLI reads only a path on local disk. It does not establish current account permissions or provider availability.

## Verification

Tests cover successful NSE equity resolution, rejection of index and option tokens, and creation of a historical request with the canonical instrument identity. All tests use the checked-in synthetic fixture.
