## 0.60 — Unified Market Data Pipeline

See [CHANGELOG_V0.60.md](CHANGELOG_V0.60.md) and [docs/UNIFIED_MARKET_DATA_PIPELINE_V060.md](docs/UNIFIED_MARKET_DATA_PIPELINE_V060.md). Adds a canonical event envelope and common ingestion pipeline for streamed quotes and historical candles, with strict normalization and validation plus a PostgreSQL sink adapter. No database migration or live-data connection is introduced.


See [CHANGELOG_V0.59.1.md](CHANGELOG_V0.59.1.md). Adds deterministic 1m/5m/15m quote-snapshot candle aggregation from PostgreSQL market events, additive migration 000002 with source provenance and volume availability metadata, immutable/idempotent candle persistence, Gin list/build APIs, and dashboard controls. Quote snapshots contain no traded quantity; derived candle volume is marked UNAVAILABLE and must not be interpreted as zero trading volume.

## 0.56 — Documentation and usability

See [CHANGELOG_V0.56.md](CHANGELOG_V0.56.md) and [docs/IN_APP_HELP_AND_FEATURE_AVAILABILITY_V0.56.md](docs/IN_APP_HELP_AND_FEATURE_AVAILABILITY_V0.56.md). Adds in-dashboard help, per-screen contextual guidance, field definitions, error recovery instructions, a dashboard/CLI-only/unavailable feature guide, and bundled PDF/DOCX manuals.

## 0.55 — Dashboard and UI audit

See [CHANGELOG_V0.55.md](CHANGELOG_V0.55.md) and [docs/DASHBOARD_UI_AUDIT_V0.55.md](docs/DASHBOARD_UI_AUDIT_V0.55.md). Added robust dashboard API response handling, success/error feedback, connection-state clarity, accessible keyboard navigation, mobile navigation, and UI contract tests.

## v0.51 — Controlled strategy configuration sensitivity

See [CHANGELOG_V0.51.md](CHANGELOG_V0.51.md). Adds an immutable-artifact sensitivity report and `tgrobustness`; all shared controls remain fixed and no configuration is ranked or recommended.

## v0.50 — Reproducible backtest runs and result comparison

See [README_V0.50.md](README_V0.50.md). Adds immutable, approval-gated run artifacts, canonical run identity, dataset and input re-verification, tamper detection, and structured run comparisons with attribution metric deltas. Existing approval and offline-only boundaries remain unchanged.

## 0.43 — Research Dataset Approval Gate

See [CHANGELOG_V0.43.md](CHANGELOG_V0.43.md). Adds fail-closed exploratory research eligibility checks and exact dataset-bound conflict review matching.

## v0.40 — Historical Research Dataset Selection & Evaluation

See `CHANGELOG_V0.40.md` for multi-dataset integrity, coverage, overlap, and
conflict comparison. Automatic source selection and dataset merging remain
disabled.


## v0.36 — Multi-Stock Historical Research

- Added batch stock research, item-level error isolation, deterministic action-category ordering, and JSON batch CLI input.
## v0.31 — Verified dataset-to-simulation integration

- Added `internal/datasetloader`, which verifies immutable datasets before reading candles and selects a provider-resolved cash-equity symbol/interval.
- Refuses warning/rejected datasets, unknown instruments, indexes, derivatives, and empty selections.
- Added `tgpaper --dataset` while preserving the existing `--input` compatibility path.
- Paper-simulation reports now preserve dataset ID, SHA-256, and path provenance when a verified dataset is used.
- Added loader tests for valid cash-equity selection, tampering, index rejection, and missing series.
- No broker connectivity, credentials, live data, or order functionality added.
# 0.28 — Angel One local cash-equity token registry

- Added strict provider-token resolution through the validated local instrument master for NSE cash equities only.
- Normalized provider `-EQ` symbols to canonical instrument identities before creating historical-candle request contracts.
- Added `HistoricalRequestForToken` to prevent unresolved or non-equity tokens from reaching the historical request boundary.
- Added `cmd/tgangelregistry` for offline fixture/file inspection and optional token resolution.
- Added synthetic-fixture tests for valid equity resolution, index/derivative rejection, and canonical request construction.
- No network, authentication, live data, or order functionality.

# 0.25 — Offline-only hardening and accounting correctness\n\n- Removed the optional live-data bridge, its credential templates, and live quote API routes to keep the application aligned with the offline-only project boundary.\n- Enforced loopback-only dashboard binding and testdata symlink-escape protection.\n- Added overflow-checked money, position, exposure, valuation and realised/unrealised P&L arithmetic.\n- Enforced instrument lot-size multiples and transactional rollback for direct candle processing.\n- Corrected trade count to count completed exit fills and changed event-batch metrics to explicitly non-annualised per-observation statistics.\n- Added screener row limits and duplicate decision-key rejection.\n- Partial simulation reports now mark open positions using the latest causal marks available at failure time.\n\n## 0.24 — Offline backtest analytics and centralized risk controls

- Added equity-curve, return, drawdown, volatility, Sharpe and Sortino analytics to paper-simulation reports.
- Added gross-exposure and starting-equity loss limits to simulated portfolio configuration.
- Added emergency-stop state that cancels pending orders and preserves a JSON report.
- Added local JSON report persistence for dashboard and CLI simulations.
- Added dashboard controls and result cards for the new risk and analytics features.
- Exit candidates without an open position now act as a no-op instead of failing replay after a rejected entry.

## 0.23 — Historical stock screener

- Added a local batch screener endpoint that evaluates timestamped stock snapshots independently using the existing cash-equity identity checks, 15:10 IST decision rules, and completed-period ATH validation.
- Added a React + TypeScript screener workspace with candidate/rejection counts, per-instrument reasons, and JSON diagnostics.
- Added a synthetic sample snapshot CSV and API tests, including path traversal rejection.
- Screener output is diagnostic only; it does not generate paper orders or connect to a broker.

## 0.22 — React/TypeScript research dashboard and stock-decision diagnostics

- Replaced the v0.21 imperative browser script with a React class-component UI written in TypeScript/TSX; the compiled application is embedded in the Go server.
- Added workspace navigation for system overview, causal paper simulation, and the existing 15:10 IST stock-decision evaluator.
- Added `POST /api/stock-decision`, which resolves the requested instrument through the local master, restricts evaluation to cash equities, validates local daily/weekly/monthly history files, and calls the existing `stockdecision.Evaluate` and `stockath.Evaluate` packages.
- Added detailed ATH timeframe results and decision reasons to the UI; existing-position exits skip ATH history as the domain logic specifies.
- Stock-decision outputs remain diagnostic candidates only and are not automatically converted into paper orders.
- Added API tests for entry, exit, history-path traversal, and frontend browser smoke coverage; no broker or live-data features.
- React 16 UMD runtime is vendored for offline startup; upgrade the legacy runtime before production use.

# Changelog

## 0.21 — Local browser research dashboard

- Added `cmd/tgweb` and `internal/webapp` with a loopback-first local HTTP server and embedded browser UI.
- Added health/configuration and offline paper-simulation API endpoints with request validation and dataset path-traversal protection.
- Added dashboard views for dataset selection, simulation settings, audit findings, portfolio metrics, orders, fills, positions and raw JSON reports.
- Added HTTP integration tests for static UI delivery, API configuration, end-to-end paper simulation and unsafe dataset paths.
- No broker authentication, live market data, or real order execution.

## 0.20 — End-to-end offline cash-equity paper simulation

- Added `internal/papersimulation` to compose dataset audit, causal replay, strategy signals, paper orders/fills, and end-of-data valuation.
- Added `cmd/tgpaper`, a command-line runner with configurable starting cash, entry quantity, and risk caps.
- Added a synthetic RELIANCE intraday fixture and an example close-momentum strategy to exercise next-candle-open entry and exit fills.
- Added integration coverage for audit gating, order/fill sequencing, and flat end-of-run accounting.
- Offline only: no broker, live feed, or external order execution.

## 0.18 — Initial cash-equity paper accounting core

- Added offline `internal/papertrading` domain types for orders, fills, long
  positions, paise-based money, cash ledger, portfolio and risk limits.
- Added next-eligible-candle-open paper fills, cash checks, long-only sell
  validation, realised/unrealised P&L calculations and ledger entries.
- Added unit tests for money precision, buy/sell accounting, fill timing,
  unsupported instruments, short-sale prevention and insufficient cash.
- No broker connectivity, live market feed, or real order execution.


## 0.17

- Added strategy-instance lifecycle management (`created`, `running`, `paused`, `completed`, `faulted`).
- Added versioned JSON state snapshots and monotonic causal-batch checkpoints.
- Added append-only JSONL file persistence with state hashes and fail-closed recovery.
- Added atomic snapshot-plus-journal commits and optimistic version checks.
- Added batch processor contract for deterministic, side-effect-free state transitions.
- Added duplicate-batch prevention and recovery tests.
- Added offline `tgstate-demo` command; no broker, live feed, or order functionality.

## 0.16

- Added offline exchange session calendar and session-aware candle availability.


## 0.26 — 2026-12-23

- Added causal `stockstrategy` adapter for the 15:10 IST ATH breakout and previous-day-low exit rules.
- Uses the completed 15:09–15:10 one-minute candle as the 15:10 snapshot; excludes current/future daily, weekly and monthly periods.
- Connects the actual stock rules to long-only cash-equity paper orders.
- Added multi-session orchestration with one shared portfolio and strict chronological unique session dates.
- Added daily-loss baseline reset to marked equity at each exchange-session boundary.
- Added multi-session report persistence and portfolio-level analytics.
- Added `POST /api/stock-backtest` and a React dashboard workspace for multi-stock, multi-date strategy testing.
- Requires consistent stock universe coverage across selected sessions and fails closed on incomplete audits.
- Restricted causal replay to the audited session/date/time window.
- Added end-to-end tests proving entry and exit fills occur at next eligible candle opens across different sessions.
- No broker connectivity, live data, derivatives, short positions or real orders added.

## 0.27 — Angel One read-only historical-data contract scaffold

- Added an isolated `internal/marketdata/angelone` package for SmartAPI historical-candle payload construction and response decoding.
- Normalizes provider candle rows into the existing canonical `marketdata.Candle` model and Asia/Kolkata timestamps.
- Validates supported intervals, documented request-window limits, response status, OHLCV, duplicate timestamps, and requested time range.
- Added synthetic fixture tests and architecture documentation.
- Deliberately no authentication, network transport, WebSocket, account access, live quote access, or order APIs.

## v0.30 — Dataset management and reproducibility

- Added read-only local dataset listing, inspection, SHA-256 verification, and metadata comparison.
- Added relative-path dataset references with create-without-overwrite and later verification.
- Added valid/warnings/rejected integrity status and tests for tampering and symlink rejection.
- No network, broker authentication, credentials, live data, or order functionality.


## 0.33 — Calendar-aware historical research quality

- Added explicit exchange-calendar completeness audits for daily research candles.
- Reports expected/observed sessions, missing sessions, unexpected dates, and per-instrument completeness.
- Added optional `--calendar` to `tgresearchcontext`; absent calendars are clearly marked `NOT_ASSESSED`.
- Calendar coverage and timezone are checked; no weekday or holiday assumptions are introduced.
- Added tests for complete and incomplete calendar coverage.
- No live data, broker authentication, credentials, derivatives, or order functionality.

## v0.37

See `CHANGELOG_V0.37.md` for historical data quality and eligibility assessment.

## v0.41

- Added `internal/datasetinvestigation` and `cmd/tgconflictinvestigate` for auditable field-level candle conflict evidence.

## v0.42 — Auditable Data Conflict Review

See [CHANGELOG_V0.42.md](CHANGELOG_V0.42.md). Adds append-only, hash-chained review events for v0.41 data conflicts. Review decisions are audit annotations only and never alter or select candle data.

## v0.47 — Multi-session causal research orchestration

See [CHANGELOG_V0.47.md](CHANGELOG_V0.47.md). Adds approval-gated multi-session causal evaluation, per-session audits, chronological validation, persistent paper portfolio/strategy state, and the `--session-dates` CLI option.

## v0.48

See `README_V0.48.md` and `CHANGELOG_V0.48.md` for session-level evidence and descriptive performance attribution.

## v0.49

- Added explicit-calendar historical coverage auditing and `tgcoverageaudit` CLI.
- Added daily/intraday expected-start coverage and weekly/monthly period-presence checks.
- Added structured quality issues for duplicate, invalid, missing-identity, and out-of-calendar rows.
- Kept approval and strategy-validation safeguards unchanged.

## v0.52 — Consolidated Research Reports and Analytics

See [README_V0.52.md](README_V0.52.md) and [CHANGELOG_V0.52.md](CHANGELOG_V0.52.md). Adds `tgresearchreport` to consolidate and cross-check approval, coverage, immutable run, run-comparison, multi-session and robustness evidence. The report is sealed with SHA-256 and preserves all existing approval safeguards.

## v0.53 — End-to-End Offline Acceptance Testing

- Added `internal/acceptance` and `cmd/tgacceptance` for a nine-check synthetic end-to-end acceptance run.
- Acceptance checks ingestion, provenance, fail-closed approval, explicit-calendar coverage, causal availability ordering, deterministic run identity, consolidated-report verification, dataset tamper detection, and no-overwrite behavior.
- Acceptance PASS describes software integration only; research approval and strategy validation statuses are preserved and never upgraded by the test harness.
- Added `README_V0.53.md` with command usage, output layout, and limitations.


## 0.57 — Historical Data Import Improvements

See [README_V0.57.md](README_V0.57.md). Adds candle preview and immutable publishing, provider-specific instrument-master mapping preview and normalized output, local import catalogue and integrity-aware dataset discovery in the dashboard.

## 0.58 — Historical Data Quality Certification

- Added `internal/datacertification` and `cmd/tgdatacertify` for integrity-first, instrument-level historical data quality assessments.
- Added daily-history depth, OHLCV validation, zero-volume review flags, explicit-calendar coverage, and per-instrument/per-interval summaries.
- Added explicit corporate-action and adjusted-price limitations (`NOT_ASSESSED` / `UNKNOWN`) because source candles alone cannot establish adjustment history.
- Added dashboard Data quality catalog and certification workflow using local project files only.
- Added deterministic report fingerprints and verification; reports are created without overwriting existing evidence.
- Quality reports never grant research approval; the existing 200-daily-bar approval requirement and separate approval gate remain unchanged.
- No broker connectivity, credentials, live feeds, derivatives, or external orders added.


## v0.63 — Research Run Dataset Binding

See `CHANGELOG_V0.63.md` for the immutable research-run-to-dataset provenance
binding, migration, CLI, API, and validation requirements.
