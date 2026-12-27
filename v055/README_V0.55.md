# Trading Gate v0.55 — Dashboard and UI Audit

v0.55 reviews the five embedded dashboard screens and improves request feedback, mobile navigation, keyboard navigation, and user-visible connection state. The actual TypeScript source remains `frontend/src/main.tsx`; `frontend` build scripts regenerate the embedded browser bundle at `internal/webapp/web/app.js`.

## Dashboard screens reviewed

1. **Overview** — local engine status, recognised historical CSV datasets, cash-equity instruments, module navigation, and paper-only boundaries.
2. **Paper simulation** — configure a historical replay, inspect the audit, simulated orders, next-open fills, positions and descriptive analytics.
3. **Stock decision** — evaluate one supplied 15:10 stock snapshot against the existing diagnostic entry/exit rules. It does not create an order.
4. **Stock screener** — evaluate supplied stock snapshots in a batch. It does not create orders.
5. **Stock backtest** — run the causal stock strategy across selected sessions; this is the dashboard's strategy workflow that creates internal paper orders and simulated fills.

There is no manual Buy/Sell ticket and no broker order endpoint. Dashboard orders are simulated records only.

## v0.55 improvements

- One shared API response reader handles valid JSON, JSON error messages, invalid/non-JSON responses, and empty responses. The UI no longer shows a confusing raw JSON parse error when a server returns an HTML error page.
- Each action clears its previous result before a new request so an earlier successful report is not mistaken for the latest run after a failure.
- Successful operations provide a polite status message; failures remain announced as alerts.
- The connection indicator distinguishes connecting, connected, and unavailable states. An unavailable local API shows a retry control.
- Navigation is a labelled landmark. The active screen is announced with `aria-current`, a skip-to-content link is available, and keyboard focus is visible.
- Mobile navigation remains visible as a horizontally scrollable row instead of disappearing at narrow viewport widths.
- Textareas now share the visual treatment and focus treatment of other form controls.
- Dashboard branding now identifies v0.55 instead of the stale v0.26 label.

## Verification

From the project root:

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Frontend source and browser-bundle checks (Node.js 22+ and TypeScript available):

```bash
cd frontend
npm run check
npm run build
```

`npm run check` performs TypeScript validation, JavaScript syntax validation, and seven Node built-in UI contract tests. These are static/contract checks; they do not replace real browser automation across Chrome, Firefox, Safari, and mobile devices.

Go webapp tests continue to exercise `/api/health`, `/api/config`, `/api/simulate`, `/api/stock-decision`, `/api/stock-screener`, and `/api/stock-backtest` using HTTP test requests.

## Known UI limitations carried forward

- The embedded runtime is React 16.0.x. A framework upgrade needs a separate compatibility plan and should not be mixed with a UI audit patch.
- Browser-level automated interaction tests are not yet installed. v0.55 adds deterministic UI contract tests without adding a large browser automation dependency.
- The dashboard is a local research interface, not a live brokerage terminal. It does not accept manual orders, connect to a broker, or display live market data.
- Research reporting, dataset approval, coverage audits, robustness analysis, and consolidated evidence tools remain command-line workflows in this version.

## Safety boundary

Offline historical and synthetic-data research only. Simulated orders do not leave the application. No broker credentials, real order execution, derivatives workflow, or live data transport is introduced.
