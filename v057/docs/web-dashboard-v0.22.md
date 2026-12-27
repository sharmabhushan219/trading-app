# Trading Gate v0.22 — React/TypeScript local research console

## Start

Run from the project root (the directory containing `go.mod`):

```bash
go run ./cmd/tgweb
```

Open `http://127.0.0.1:8090`. The server binds to loopback by default. Stop it with `Ctrl+C`.

The release archive includes the compiled frontend and vendored browser runtime. No Node.js or npm installation is needed to run the dashboard.

## Frontend source and build

The React + TypeScript source is under `frontend/`:

- `frontend/src/main.tsx` — application and workspace components.
- `frontend/types/react.d.ts` — minimal React type declarations for the offline build.
- `frontend/tsconfig.json` — compiles TSX to `internal/webapp/web/app.js`.
- `internal/webapp/web/vendor/` — locally served React UMD runtime and third-party notice.

With TypeScript 5 installed (globally or through the frontend package), rebuild with:

```bash
cd frontend
npm install
npm run build
```

The frontend build only compiles TypeScript; the Go server continues to serve the embedded static assets and API. The current bundle vendors React 16.0.0 / ReactDOM 16.0.1 so the application can start without external network access. This is an intentionally conservative offline bootstrap and is not a production-current React baseline; upgrade the runtime and re-test before any production deployment.

## Workspaces

### Overview

Shows local API availability, recognised local CSV datasets, cash-equity instrument count, and the current offline-only boundaries.

### Paper simulation

`POST /api/simulate` calls the existing `papersimulation.Run` pipeline. It loads a CSV from `testdata/`, resolves the cash-equity instrument from `testdata/instrument_master.csv`, runs the dataset audit, delivers causal event-time batches, evaluates the demonstration close-momentum `BatchStrategy`, and accounts simulated orders/fills. Fills occur at a later eligible candle open.

This remains a plumbing smoke-test strategy, not a validated strategy. Fees, taxes, slippage, partial fills, queue position and realistic intrabar execution are not modelled.

### Stock decision

`POST /api/stock-decision` calls the existing `stockdecision.Evaluate` package and, for flat portfolios, `stockath.Evaluate` to return detailed daily/weekly/monthly ATH checks.

Request fields:

- `provider`, `exchange`, `segment`, `instrument` — must resolve to a cash-equity record in the local instrument master.
- `observed_at` — RFC3339 timestamp inside 15:10:00–15:10:59 Asia/Kolkata.
- `current_price`, `previous_day_high`, `previous_day_low` — positive numeric snapshot inputs.
- `position_open` — if true, the existing exit/hold rule runs and ATH history is skipped.
- `daily_dataset`, `weekly_dataset`, `monthly_dataset` — local CSV filenames under `testdata/`; required only when no position is open.

The evaluator requires completed daily, weekly and monthly bars strictly before the decision periods. A flat account receives an `ENTRY_CANDIDATE` only when all three ATH checks pass and the observed price is strictly above the previous trading day's high. An open position receives an `EXIT_CANDIDATE` only when the observed price is strictly below the previous day's low; otherwise it receives `HOLD`.

**Important integration boundary:** this endpoint is a diagnostic evaluator. It does not create an order, persist a scheduled decision, or feed the candidate into `papersimulation`. The existing scheduler's live snapshot provider and authoritative exchange calendar are not implemented here. No real-time price or position data is read.

## API

- `GET /api/health` — local service state and offline mode.
- `GET /api/config` — recognised local datasets, cash-equity instruments and example defaults.
- `POST /api/simulate` — audited causal offline paper simulation.
- `POST /api/stock-decision` — one historical stock-decision diagnostic.

Both POST endpoints accept JSON, reject unknown fields, cap request bodies, and restrict dataset inputs to filenames within the project `testdata` directory. The stock-decision endpoint resolves the instrument identity and rejects non-equity instruments.

## Safety and limitations

- Loopback local server; do not expose it to a public network.
- Local historical CSVs and synthetic fixtures only.
- Cash-equity, long-only paper simulation scope.
- No broker authentication, broker API, live market data, order placement, or real-money execution endpoint.
- Decision candidates are not recommendations and do not imply profitability.
- Current stock decision UI requires the user to provide a historical snapshot's price and previous-day range; it does not fetch quotes.
- The vendored React 16 runtime is old and must be upgraded before production use.
