# Trading Gate v0.56 — Documentation and Usability

v0.56 adds an in-dashboard help centre and bundles the complete v0.53 user manual in PDF and editable Word formats. It keeps the existing offline / synthetic / paper-only operating boundary.

## Start the application

From this directory (the directory containing `go.mod`):

```bash
go run ./cmd/tgweb
```

Open `http://127.0.0.1:8090` in a browser. Keep the terminal running while using the dashboard.

## New user-facing features

- **Help & guide** navigation screen with quick-start instructions.
- Screen-by-screen explanations for Overview, Paper simulation, Stock decision, Stock screener and Stock backtest.
- Feature availability map separating dashboard features, CLI-only tools and unavailable functionality.
- Plain-language glossary for datasets, candles, ATH, candidates, paper orders, fills, equity, P&L, drawdown, coverage and approval.
- Performance report explanations and cautions about costs and data limitations.
- Troubleshooting guidance for connection, dataset, audit, approval, fill and origin errors.
- Contextual help panels on all five original workspace screens.
- Field-level explanations for frequently used numeric and date/time inputs.
- Error-specific recovery guidance beneath dashboard error messages.
- Bundled manuals at:
  - `/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf`
  - `/manual/Trading_Gate_v0.53_Complete_User_Manual.docx`

The full manual is the v0.53 edition. The v0.56 help screen explicitly warns that some screenshots or labels may differ.

## Feature boundaries

| Feature | Availability |
|---|---|
| Overview | Dashboard |
| Historical paper simulation | Dashboard; simulated orders/fills only |
| Single stock decision evaluation | Dashboard; diagnostic only, no order |
| Historical stock screener | Dashboard; diagnostic only, no order |
| Multi-session stock strategy backtest | Dashboard; internal paper orders/fills only |
| Ingestion, coverage, approval, run records, robustness, consolidated reports and acceptance | CLI-only |
| Manual real Buy/Sell, broker connection, live market data, live order execution and derivatives order workflow | Not available |

## Verification

From the project root:

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Frontend checks (Node.js and TypeScript must be available):

```bash
cd frontend
npm run check
npm run build
```

The Go webapp tests also verify that the embedded PDF and DOCX manuals are served from the local application.

## Important limitations

- The dashboard does not provide manual order entry or any broker order connection.
- The stock decision evaluator and screener provide diagnostic candidates, not orders.
- The stock backtest creates simulated paper orders only.
- Historical results are not predictive. Data approval and coverage safeguards remain independent of this help layer.
- The manual is versioned v0.53; use the v0.56 in-app explanations for changes introduced in this release.
