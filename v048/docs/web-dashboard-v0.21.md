# Trading Gate v0.21 — Local research dashboard

v0.21 adds a browser interface for exercising the existing offline historical-data and paper-simulation pipeline.

## Start the dashboard

Run from the project root (the directory containing `go.mod`):

```bash
go run ./cmd/tgweb
```

Open `http://127.0.0.1:8090` in a browser. The server binds to loopback by default and uses the project's local `testdata` directory. Stop it with `Ctrl+C`.

No Node.js, npm install, frontend build, external CDN, or third-party frontend dependency is required. The UI is static HTML/CSS/JavaScript embedded into the Go binary; the API and domain logic remain in Go.

## Dashboard capabilities

- Reports local API health and offline-only mode.
- Lists recognised candle CSV files and cash-equity instruments from the local instrument master.
- Runs the existing dataset audit and causal paper simulation with configurable symbol, interval, session window, starting cash, entry quantity and optional risk caps.
- Displays audit status/findings, ending equity, cash, realised/unrealised P&L, simulated orders, next-open fills, open positions, and the complete JSON report.
- Provides no broker authentication, live market-data, order placement, or real-money execution endpoints.

## API

- `GET /api/health` — local service status and explicit offline mode.
- `GET /api/config` — available local candle CSVs, cash-equity instruments, strategies and default test settings.
- `POST /api/simulate` — runs `papersimulation.Run` using the local CSV dataset and the built-in close-momentum smoke-test strategy.

The simulation endpoint accepts only a CSV filename (not a path) from the project's `testdata` directory. The instrument master is loaded from `testdata/instrument_master.csv`. Dataset audit must pass before causal replay begins.

## Current limitations

The first dashboard release uses the existing `close-momentum-demo` plumbing strategy. It is not a recommendation or a validated strategy. The interface is a local testing console, not a production trading terminal. It currently supports the fixed intraday resolver and the same idealised next-candle-open paper fills as v0.20. Fees, taxes, slippage, partial fills and realistic intrabar execution remain unmodelled.
