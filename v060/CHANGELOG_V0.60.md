# v0.60 — Unified Market Data Pipeline

- Added a canonical provider-neutral `marketpipe.Event` envelope for quote snapshots and historical candles.
- Added strict event validation, canonical instrument normalization, and explicit exchange-time versus received-time semantics.
- Added one pipeline entry point for read-only quote streams and another for provider-neutral historical candles.
- Added full-batch validation, half-open historical range enforcement, duplicate candle rejection, and chronological historical publication.
- Added a PostgreSQL sink adapter that routes quote snapshots to `market_events` and historical candles to immutable final rows in `candles`.
- Refactored `cmd/tgsynthstream` to use the common pipeline instead of writing directly to the repository.
- Added unit, race, failure-propagation and PostgreSQL-adapter contract tests.
- No database migration was required. No live feed, broker authentication, order API, or real execution capability was added.
