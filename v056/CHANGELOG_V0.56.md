# v0.56 — Documentation and Usability

## Added

- Added a sixth dashboard destination: **Help & guide**.
- Added quick-start steps, screen descriptions, a feature availability map, glossary, performance explanations and troubleshooting guidance.
- Bundled the complete v0.53 PDF and editable DOCX user manuals into the embedded web assets and exposed them through local static routes.
- Added contextual help panels to Overview, Paper simulation, Stock decision, Stock screener and Stock backtest.
- Added field-level explanations for common provider, symbol, interval, date, cash, quantity, risk, timestamp and price inputs.
- Added recovery guidance for local API connection failures, cross-origin rejection, missing datasets, validation failures and audit/coverage errors.

## Changed

- Updated dashboard and frontend package version metadata to v0.56.0.
- Updated the dashboard header and footer version labels.
- Added layout and focus styles for help panels, glossary terms, guidance cards and troubleshooting disclosures.

## Verified

- Go race-enabled unit and integration tests.
- `go vet ./...` and `go build ./...`.
- Frontend TypeScript check and JavaScript bundle syntax check.
- Frontend contract tests for the new help screen, contextual help, field definitions, recovery guidance and feature boundaries.
- Go HTTP tests for the embedded PDF and DOCX manual routes.
- Offline acceptance workflow using synthetic fixtures.

## Unchanged boundaries

- No manual Buy/Sell ticket or real order submission was added.
- No broker credentials, broker connection, live market feed or derivatives workflow was added.
- Research approval and historical data quality gates remain unchanged.
