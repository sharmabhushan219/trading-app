# v0.62 — Registered Dataset Selection & Research Readiness

## Added
- Read-only dataset resolution and research-readiness assessment for registered PostgreSQL datasets.
- Reconciliation of registry candle count, actual stored candle count, final-candle count, coverage boundaries, and completed import audit links.
- Explicit outcomes for integrity failure, insufficient daily history, exploratory-only daily screening, and interval-specific review.
- Gin API endpoint `GET /api/research/datasets/:id/readiness`.
- CLI `cmd/tgresearchdataset`.

## Safety and research boundaries
- No backtests, strategies, broker connections, credentials, live feeds, or orders are invoked.
- Strict strategy validation remains `NOT_ESTABLISHED`.
- Daily minimum-bar screening defaults to 200 and does not prove listing-to-date history or complete lifetime ATH coverage.
- Intraday data is not assessed using a daily-bar threshold.
- No database migration or existing data mutation is included.
