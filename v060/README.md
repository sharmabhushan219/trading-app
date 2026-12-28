## Current release: v0.60 — Unified Market Data Pipeline

See [README_V0.60.md](README_V0.60.md), [CHANGELOG_V0.60.md](CHANGELOG_V0.60.md), and [docs/UNIFIED_MARKET_DATA_PIPELINE_V060.md](docs/UNIFIED_MARKET_DATA_PIPELINE_V060.md). Adds one normalized event envelope and shared read-only ingestion path for streamed quote snapshots and historical candles. The project remains offline / synthetic / paper-only.

See [README_V0.59.1.md](README_V0.59.1.md) and [CHANGELOG_V0.59.1.md](CHANGELOG_V0.59.1.md). Adds deterministic, idempotent 1m/5m/15m candle snapshots from persisted PostgreSQL quote events, source-event digests, explicit unavailable-volume metadata, a read-only candle API, and an in-dashboard build/list workflow. These are quote-snapshot bars, not exchange trade candles.

## Current release: v0.59 — Gin, GORM and PostgreSQL Foundation

See [README_V0.59.md](README_V0.59.md), [CHANGELOG_V0.59.md](CHANGELOG_V0.59.md), [docs/ARCHITECTURE_V0.59.md](docs/ARCHITECTURE_V0.59.md), and [docs/UPGRADE_V0.59_MARKET_DATA_DASHBOARD.md](docs/UPGRADE_V0.59_MARKET_DATA_DASHBOARD.md). Introduces Gin as the dashboard HTTP front door, GORM-backed PostgreSQL access, reviewed SQL migrations, deterministic synthetic quote capture, and a read-only PostgreSQL-backed Market data dashboard. This remains synthetic/offline/paper-only; no live broker connection or order API is included.

## Current release: v0.58 — Historical Data Quality Certification

See [README_V0.58.md](README_V0.58.md) and [CHANGELOG_V0.58.md](CHANGELOG_V0.58.md). Adds integrity-first, instrument-level historical data quality assessment, explicit-calendar coverage, OHLCV checks, corporate-action limitations, a dashboard Data quality screen, and immutable fingerprinted reports. Quality assessments do not grant research approval.

## Previous release: v0.57 — Historical Data Import Improvements

See [README_V0.57.md](README_V0.57.md). Adds local candle CSV preview and immutable dataset publishing, provider instrument-master mapping, and dataset discovery in the dashboard.

## v0.56 — Documentation and usability

See [README_V0.56.md](README_V0.56.md), [CHANGELOG_V0.56.md](CHANGELOG_V0.56.md), and [docs/IN_APP_HELP_AND_FEATURE_AVAILABILITY_V0.56.md](docs/IN_APP_HELP_AND_FEATURE_AVAILABILITY_V0.56.md). This release adds a Help & guide dashboard screen, contextual help on every workspace screen, field explanations, error recovery guidance, an explicit dashboard/CLI-only/unavailable feature map, and bundled PDF/DOCX user manuals.

## Previous release: v0.55 — Dashboard and UI audit

See [README_V0.55.md](README_V0.55.md) and [docs/DASHBOARD_UI_AUDIT_V0.55.md](docs/DASHBOARD_UI_AUDIT_V0.55.md). It improves API response handling, visible success/error and connection states, keyboard and screen-reader navigation cues, and mobile navigation.

## v0.54 — Technical audit and integrity hardening

See [README_V0.54.md](README_V0.54.md) and [docs/TECHNICAL_AUDIT_V0.54.md](docs/TECHNICAL_AUDIT_V0.54.md). This release rejects ambiguous JSON API bodies and cross-origin browser POSTs, and protects saved paper-simulation reports from accidental replacement.

## v0.53 — End-to-end offline acceptance testing

See [README_V0.53.md](README_V0.53.md) and [CHANGELOG_V0.53.md](CHANGELOG_V0.53.md). Adds a nine-check offline acceptance runner covering ingestion, provenance, fail-closed approval, coverage gaps, causal event timing, reproducibility, report integrity, tamper detection and no-overwrite behavior.

## Earlier release notes

See [README_V0.52.md](README_V0.52.md), [README_V0.51.md](README_V0.51.md), [README_V0.47.md](README_V0.47.md), and [README_V0.46.md](README_V0.46.md) for the research reporting, sensitivity, multi-session orchestration and explicit strategy configuration milestones.

# Trading Gate — Offline Cash-Equity Research Console

Trading Gate is currently an **offline, educational historical-data and simulation prototype**. The current v0.58 release adds integrity-first historical data quality certification on top of v0.57 local imports, v0.56 in-app help, and the v0.55 dashboard usability work, while continuing the offline research and paper-accounting work. Completed candles are delivered only at their computed availability time, and same-time cross-instrument completions are delivered as one batch.

## Scope and safety

- Synthetic fixtures and local files only.
- No broker authentication, network market-data connection, live feed, or real broker order endpoint. Internal paper-simulation modules can generate simulated orders and fills only.
- No claim of strategy profitability or backtest validity using synthetic fixtures.
- The stock evaluator produces diagnostic candidates only.
- The legacy replay path retains candle-start ordering for diagnostics. Use the new `--causal` mode and `BatchStrategy` contract for any multi-timeframe or multi-instrument strategy evaluation.
- The causal path models idealized bar-completion times; it does not simulate network delivery latency or tick/quote events.

## Local web dashboard

Start the embedded local dashboard:

```bash
go run ./cmd/tgweb
```

Open `http://127.0.0.1:8090`. The dashboard includes an overview, causal paper simulation, single-stock decision diagnostics, a batch historical stock screener, a multi-session stock strategy backtest, local Data import and Data quality screens, a PostgreSQL-backed Market data screen for persisted quote events, and an in-app Help & guide screen. Stock-decision and screener candidates are diagnostic only and are not wired into paper-order generation. The screener reads a local snapshot CSV with columns `provider,exchange,segment,instrument,observed_at,current_price,previous_day_high,previous_day_low,position_open`; it evaluates each row independently using the existing Go stock-decision and ATH logic. Sample file: `testdata/stock_scan_snapshots.csv`. Shared ATH history files can contain multiple symbols; the screener isolates each requested instrument. Sample prices are synthetic.

## Local frontend

The React + TypeScript dashboard is embedded in the Go server and runs locally.
To rebuild its bundle, install the frontend development dependencies and run:

```bash
cd frontend
npm ci
npm run build
```

The complete PDF and editable Word user manuals are served locally from the Help & guide screen. Research ingestion, approval, reproducibility, robustness and consolidated reporting remain CLI-only workflows. Data-quality reports can be generated from both the dashboard and `cmd/tgdatacertify`. The server binds to loopback only. This release intentionally has no live market-data bridge, broker credentials, broker authentication, or real order endpoints. Internal simulation orders remain local paper records only. A new Angel One package only defines and tests an offline historical-candle request/response contract; it does not make network requests. See `docs/angel-one-readonly-adapter-v0.27.md`, `docs/angel-one-instrument-registry-v0.28.md`, and `docs/historical-ingestion-v0.29.md`.

## Calendar-aware historical research quality (v0.33)

The `tgresearchcontext` command can optionally compare daily observations against an explicit offline exchange calendar. Supply `--calendar testdata/session_calendar_fixture.json` to report expected sessions, observed sessions, missing sessions, and unexpected dates. Without a calendar, the report explicitly marks calendar coverage `NOT_ASSESSED`; source-day counts alone do not establish completeness. See `README_V0.33.md`.

## Requirements

- Go 1.23 or newer.
- Run commands from the directory containing `go.mod`.
- Linux/WSL is the recommended development environment in this repository setup.

## Angel One local instrument registry (v0.28)

Inspect the checked-in synthetic scrip-master fixture and optionally resolve a token:

```bash
go run ./cmd/tgangelregistry
go run ./cmd/tgangelregistry --token 2885
```

This is a local-file diagnostic. The example token is fixture data, not a verified current token. Only NSE cash equities resolve; indexes and derivatives are rejected. No network, credentials, quotes, or orders are used.

## Local historical dataset ingestion (v0.29)

Normalize a supplied candle CSV into a new immutable dataset directory:

```bash
go run ./cmd/tgingest \
  --input testdata/sample_candles.csv \
  --dataset output/datasets/sample \
  --timestamp-convention start
```

The command writes canonical `candles.csv` plus a SHA-256 `manifest.json`. It
refuses to overwrite an existing dataset. Exit code `2` means the dataset was
published with data-quality warnings; inspect the report. This remains a local
file workflow and makes no provider requests. See
`docs/historical-ingestion-v0.29.md`.


## Local dataset management (v0.30)

List, inspect, verify, compare, and pin local historical datasets without modifying them:

```bash
go run ./cmd/tgdatasets list --root output/datasets
go run ./cmd/tgdatasets inspect --dataset output/datasets/sample
go run ./cmd/tgdatasets verify --dataset output/datasets/sample
go run ./cmd/tgdatasets pin --dataset output/datasets/sample --output output/refs/sample.dataset.json
go run ./cmd/tgdatasets verify-ref --ref output/refs/sample.dataset.json
```

Verification recomputes the normalized candle-file SHA-256 and checks the manifest against the parsed CSV. Dataset status is `valid`, `warnings`, or `rejected`; warnings are not proof of exchange-calendar incompleteness. See `docs/dataset-management-v0.30.md` for comparison and reference semantics.

## Verified dataset-to-paper-simulation integration (v0.31)

`tgpaper` can now consume an integrity-verified dataset directly. The loader rejects datasets with warnings or integrity errors, resolves the requested symbol through the instrument master, and accepts cash equities only.

```bash
go run ./cmd/tgingest \
  --input testdata/paper_equity_fixture.csv \
  --dataset output/datasets/reliance-fixture \
  --timestamp-convention start

go run ./cmd/tgpaper \
  --dataset output/datasets/reliance-fixture \
  --provider fixture \
  --symbol RELIANCE \
  --interval 1m \
  --date 2026-12-18 \
  --from 09:15 \
  --to 09:20 \
  --report output/reports/reliance-fixture.json
```

The resulting report records the dataset ID and SHA-256. The simulation still runs the existing session audit and causal replay before paper-account processing. The `--input` CSV mode remains for compatibility. See `docs/dataset-to-simulation-v0.31.md`.

## Angel One read-only adapter scaffold

The `internal/marketdata/angelone` package currently builds SmartAPI historical-candle payloads and parses synthetic response fixtures into canonical candles. It has no authentication, HTTP transport, WebSocket, account access, or order API.

## Verify the project

```bash
find cmd internal -type f -name '*.go' -print0 | xargs -0 gofmt -w
go test ./...
go test -race ./...
go vet ./...
go test -cover ./...
```

## Timestamp rules

- Internal candle timestamps are canonical **candle-start** timestamps.
- CSV timestamps without an explicit offset are interpreted in `Asia/Kolkata` by default.
- CSV timestamps with an explicit offset preserve their instant and are represented in the configured exchange location.
- `--timestamp-convention=end` is supported only for fixed-duration intraday intervals where subtracting the interval duration is unambiguous.
- End-labelled daily, weekly, or monthly bars require a session-aware source adapter and are rejected by the generic normalizer.

Example:

```bash
go run ./cmd/tgdata \
  --input testdata/sample_candles.csv \
  --timestamp-convention start
```

## Stock ATH diagnostic

The ATH evaluator now requires a decision timestamp and accepts only completed prior periods: daily bars before the decision date, weekly bars before the decision ISO week, and monthly bars before the decision month.

```bash
go run ./cmd/tgstockath \
  --instrument RELIANCE \
  --as-of 2026-12-18T15:10:05+05:30 \
  --daily testdata/stock_ath_daily.csv \
  --weekly testdata/stock_ath_weekly.csv \
  --monthly testdata/stock_ath_monthly.csv \
  --price 106 \
  --previous-day-high 105
```

The values above are synthetic fixture inputs, not market advice or live prices.

## Legacy start-time-ordered diagnostic simulation

```bash
go run ./cmd/tgsimulation \
  --master testdata/instrument_master.csv \
  --provider fixture \
  --input testdata/complete_intraday_candles.csv \
  --date 2026-12-18 \
  --from 09:15 \
  --to 09:45 \
  --series NIFTY50:15m,SYNTH_NIFTY_20261222_26000_CE:1m,SYNTH_NIFTY_20261222_26000_PE:5m \
  --report-json output/simulation-report.json
```

Expected fixture result: `PASS`, 38 valid candles, zero missing bars, and 38 replay events. This mode orders events by candle-start time and is retained for diagnostics; do not use it to evaluate multi-timeframe strategies.

## Causal event-time simulation (recommended for strategies)

The older replay commands order by candle-start timestamp and are retained for diagnostics. They should not be used to evaluate strategies that combine multiple timeframes or instruments.

Use the causal mode for strategy-oriented replay:

```bash
go run ./cmd/tgsimulation --causal \
  --master testdata/instrument_master.csv \
  --provider fixture \
  --input testdata/complete_intraday_candles.csv \
  --date 2026-12-18 \
  --from 09:15 \
  --to 09:45 \
  --series NIFTY50:15m,SYNTH_NIFTY_20261222_26000_CE:1m,SYNTH_NIFTY_20261222_26000_PE:5m \
  --report-json output/causal-simulation-report.json
```

The fixed intraday availability resolver calculates `AvailableAt = candle start + interval duration`. For example, a 09:15 1-minute candle becomes available at 09:16, while a 09:15 15-minute candle becomes available at 09:30. Events that share an availability time are delivered together in an `EventBatch`.

Daily, weekly and monthly bars are rejected by the fixed-duration resolver; they need a session-aware calendar resolver. The older `replay.Run` and `instrumentreplay.Run` APIs are retained for diagnostics and deprecated for multi-timeframe strategy evaluation.

See `docs/causal-event-time-replay-v0.15.md` for the time model, assumptions, limitations and examples.

## Architecture review

Read `docs/architecture-review-v0.15.md` for the current causal replay design, what v0.15 resolved, and what remains open. `docs/architecture-review-v0.14.1.md` preserves the prior-release audit baseline.

The v0.14.1 baseline review covers:

- Correctness fixes in timestamp parsing and numeric validation.
- The canonical replay event contract.
- Completed-period checks for daily/weekly/monthly ATH history.
- Test results and remaining limitations.
- The event-time/availability-time work required before multi-timeframe NIFTY strategy evaluation.

## v0.16 — Exchange session calendar

v0.16 adds an offline exchange-session calendar and session-aware candle-availability resolver. It supports intraday, daily, weekly, monthly, shortened sessions, split sessions, weekend rules, and explicit closures. The calendar requires every date in its declared coverage to be classified as a session, weekend, or closure.

The included calendar is synthetic and is not an official NSE holiday/session schedule.

Try:

```bash
go run ./cmd/tgsessiondemo --interval 15m --timestamp 2026-12-18T09:15:00+05:30
go run ./cmd/tgsessiondemo --interval 1d --timestamp 2026-12-18T09:15:00+05:30
go run ./cmd/tgsessiondemo --interval 1w --timestamp 2026-12-14T09:15:00+05:30
go run ./cmd/tgsessiondemo --interval 1mo --timestamp 2026-12-01T09:15:00+05:30
```

For causal simulation, pass `--calendar testdata/session_calendar_fixture.json` together with `--causal` to `cmd/tgsimulation`.

See `docs/session-calendar-v0.16.md` for calendar format, availability rules, examples, and limitations.

## v0.17 — Strategy state management

v0.17 adds a versioned strategy-instance state manager and append-only local JSONL journal. It is intended for deterministic offline simulations only.

- Lifecycle states: `created`, `running`, `paused`, `completed`, and `faulted`.
- State snapshots carry a schema version and optimistic concurrency version.
- Causal batches are checkpointed monotonically by sequence and availability time.
- Snapshot updates and inert JSON outputs are committed with one journal record.
- Duplicate batches are rejected before the processor is called; concurrent competing commits are resolved with version checks.
- File recovery replays and validates the append-only journal, including state hashes.

Run the demonstration twice:

```bash
go run ./cmd/tgstate-demo
go run ./cmd/tgstate-demo
```

The first run commits one synthetic batch. The second should report `ALREADY_PROCESSED` without changing the state or journal. A second distinct synthetic batch can be tested with:

```bash
go run ./cmd/tgstate-demo --batch-sequence 2 --available-at 2026-12-18T09:17:00+05:30
```

The default journal is `output/strategy-state-demo.jsonl`. Remove that file only when intentionally resetting the local demonstration. Use `--key` and `--store` for an independent demo instance.

**Limitations:** the JSONL store is single-process and intended for local learning; it is not a multi-process database. State payload migrations are not implemented. The demo processor only counts synthetic observations and does not implement a trading strategy. There is no broker connection, live feed, order execution, portfolio accounting, or claim of profitability. See `docs/strategy-state-management-v0.17.md` for detailed semantics and limitations.


## v0.20 — End-to-end offline paper simulation

The new `cmd/tgpaper` command connects the integrity audit, causal event-time replay, a `BatchStrategy`, simulated long-only cash-equity orders, next-candle-open fills, and a JSON portfolio report. It is intended for historical CSV research only.

Run the synthetic smoke test:

```bash
go run ./cmd/tgpaper \
  --master testdata/instrument_master.csv \
  --input testdata/paper_equity_fixture.csv \
  --provider fixture --symbol RELIANCE --interval 1m \
  --date 2026-12-18 --from 09:15 --to 09:20 \
  --cash 100000 --quantity 2 \
  --report output/paper-simulation-report.json
```

The included momentum example is a plumbing smoke test, not an investment strategy. The engine remains offline: no live market feed, broker authentication, or real order execution. Fees, taxes, slippage, partial fills, and realistic intrabar execution are not modelled. See `docs/paper-simulation-v0.20.md`.

## v0.22 — React + TypeScript research dashboard

Start the local dashboard from the project root:

```bash
go run ./cmd/tgweb
```

Then open `http://127.0.0.1:8090`. The React/TypeScript interface has three workspaces:

- **Overview:** local engine status, available datasets and instrument counts.
- **Paper simulation:** configure historical CSV replay, audit settings, starting cash and simulated risk limits; inspect orders, next-open fills, positions and the JSON report.
- **Stock decision:** run the existing 15:10 IST `stockdecision` rules against selected local daily, weekly and monthly history CSVs; inspect each ATH threshold and the decision reasons.

The stock-decision evaluator produces an informational candidate only. It does not create a paper order or automatically feed the paper-simulation strategy. The dashboard validates instrument identity against the local master and accepts cash equities only.

The compiled React application and its offline runtime are embedded in the Go server, so starting the dashboard does not require Node.js or npm. Frontend source lives in `frontend/`; see `docs/web-dashboard-v0.23.md` for build instructions, API details, and the legacy vendored React runtime note.

The dashboard is loopback-first and offline-only. It does not connect to brokers, fetch live market data, or place real orders.


## v0.25 review notes

- Paper simulation and stock screening are separate workflows. The stock screener remains diagnostic and is not automatically converted into paper orders.
- Performance ratios are per-event-batch descriptive values. They are deliberately not annualised because replay batches are not uniformly spaced observations.
- The local dashboard rejects non-loopback listen addresses and resolves dataset paths to prevent symlink escapes from `testdata`.
- The included React UMD runtime is an older vendored version; replace it with a currently maintained React runtime before considering broader deployment.
- The current simulation audit is configured for one exchange session. Multi-session portfolio backtests and daily risk-limit resets remain pending.


## v0.26 — Causal stock-strategy and multi-session paper backtest

v0.26 connects the existing stock rules to the causal paper portfolio. The new
`stockstrategy` adapter evaluates only a completed 1-minute candle whose
availability timestamp is exactly 15:10:00 Asia/Kolkata. With canonical
candle-start timestamps, this is the candle starting at 15:09 and completing
at 15:10. It never reads an unfinished 15:10 candle to make the decision.

Entry conditions remain the agreed rules: the current snapshot price must be
at or above the completed historical daily, weekly and monthly highs and
strictly above the previous completed daily bar's high. If a long position is
already open, exit evaluation takes precedence and emits an exit candidate
only when the 15:10 snapshot is strictly below the previous completed daily
bar's low. Exit orders close the full current position. Only cash-equity
instruments resolved by the local instrument master are accepted.

The `papersimulation.RunSessions` API audits each session independently but
carries one portfolio, strategy instance, order sequence and mark set across
all sessions. Sessions must be unique and strictly chronological. The daily
loss reference is reset to marked portfolio equity at each session boundary.
Existing positions and pending orders are not silently discarded between
sessions. Causal replay is restricted to the audited session window.

### Dashboard stock backtest

Start `go run ./cmd/tgweb`, open `http://127.0.0.1:8090`, and select
**Stock backtest**. The new `POST /api/stock-backtest` endpoint accepts:

- A local multi-date 1-minute cash-equity candle CSV in `testdata`.
- One or more unique session dates (comma/newline separated in the UI).
- Completed daily, weekly and monthly history CSV files.
- Starting cash, entry quantity and optional portfolio risk limits.

The selected date range must contain the same equity universe on every
session; missing symbol/session coverage fails the audit. The default audit
window is 09:15–15:30 IST. The bundled `stock_strategy_multi_session_fixture.csv`
contains two complete synthetic sessions for three cash equities, with matching
completed daily/weekly/monthly history files. Select dates `2026-12-18` and
`2026-12-21` to verify the complete entry/exit workflow. This fixture proves
plumbing and timing only; it is not market data and says nothing about strategy
profitability. Supply your own properly timestamped historical CSV files under
`testdata` after checking their provenance.

### Timing and interpretation constraints

- Signals are evaluated at the 15:10:00 availability instant using the
  completed 15:09–15:10 one-minute candle.
- Orders are queued after the signal batch and can fill only at the next
  eligible candle open; they cannot fill on the candle that generated the
  signal.
- At each later session, the daily-loss baseline is reset to the prior
  session's marked portfolio equity. Other portfolio limits remain active.
- Completed-period history is filtered as-of each decision; current daily,
  weekly and monthly periods are excluded.
- The backtest does not automatically adjust for corporate actions, validate
  survivorship bias, or know official exchange holidays. Use a trusted
  adjusted/unadjusted data policy consistently and exclude non-session dates.
- Fees, taxes, spread, slippage, partial fills, market impact, intrabar path
  and liquidity constraints are not modelled. Results are educational
  simulations, not performance forecasts.

The stock screener remains a separate diagnostic tool. The new stock
backtest is the first path that connects the actual 15:10 rules to simulated
orders and a portfolio carried across multiple dates.

## v0.39 — Historical Research Evidence Consolidation

See [README_V0.39.md](README_V0.39.md) for the consolidated dataset integrity,
provenance, historical-depth, and calendar-evidence report command. This remains
exploratory offline research; strict strategy validation is not established.


## v0.40 — Historical research dataset comparison

See [README_V0.40.md](README_V0.40.md) for `tgdatasetcompare`, which compares
verified local dataset coverage, overlapping timestamps, conflicting candle
values, and manifest source-hash evidence. It does not automatically select
or merge datasets. Offline research only.

## v0.41 — Historical Data Conflict Investigation

See [README_V0.41.md](README_V0.41.md) for the field-level conflict investigation command and its conservative, offline-only behavior.

## v0.42 — Auditable Data Conflict Review

See [README_V0.42.md](README_V0.42.md) for recording and validating an append-only conflict review trail. Reviews are annotations only; source datasets and candle values remain unchanged.

## v0.49 historical coverage audit

See [README_V0.49.md](README_V0.49.md) for the explicit-calendar coverage auditor and `tgcoverageaudit` command. It reports missing daily sessions and intraday candle starts, weekly/monthly period presence, and data-quality issues without modifying datasets or bypassing research approval.

## v0.53 — End-to-End Offline Acceptance Testing

See [README_V0.53.md](README_V0.53.md) for the complete acceptance workflow, nine integration checks, output layout, and interpretation. The `internal/acceptance` package and `cmd/tgacceptance` command run a repeatable end-to-end synthetic acceptance profile across dataset ingestion, provenance, fail-closed approval, calendar coverage, causal availability, reproducibility identity, consolidated reporting, tamper detection, and no-overwrite protections.

Run the full checks with `go test -race -count=1 ./...`, `go vet ./...`, and `go build ./...`. Then run `go run ./cmd/tgacceptance --output-dir output/acceptance/v053-run-001`. The output directory must be new. Read `README_V0.53.md` for the detailed workflow and interpretation.

A successful acceptance run is not a strategy validation certificate: the supplied short-history fixture remains blocked, coverage remains incomplete, and strategy validation remains `NOT_ESTABLISHED`.


## v0.57 — Historical Data Import Improvements

See [README_V0.57.md](README_V0.57.md) for the Data import dashboard workflow, candle CSV preview/publishing, Angel One and Zerodha instrument mapping, immutable output locations, safeguards and limitations.


## v0.58 — Historical Data Quality Certification

See [README_V0.58.md](README_V0.58.md) for the new data-quality certification CLI and dashboard screen, report statuses, limitations, and verification commands.


## v0.63 — Research Run Dataset Binding

v0.63 links verified immutable research artifacts to exact registered
PostgreSQL historical datasets using a manifest-verified source checksum
bridge. It adds migration 000004, the `tgresearchbinding` CLI, and a read-only
`/api/research/dataset-bindings` endpoint. Bindings are immutable. See
`README_V0.63.md` and `docs/RESEARCH_RUN_DATASET_BINDING_V063.md`.
