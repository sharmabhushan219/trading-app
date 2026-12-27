# v0.55 changelog — Dashboard and UI audit

- Audited the Overview, Paper simulation, Stock decision, Stock screener, and Stock backtest screens and documented the purpose and boundaries of each.
- Added a shared defensive API response reader for dashboard configuration and all four action endpoints. JSON errors, non-JSON error pages, and empty responses now produce useful messages.
- Cleared previous action output when a new run starts to avoid showing stale results after a failed run.
- Added success feedback and accessible status/error announcement regions.
- Added explicit connected/connecting/unavailable states and a retry control when local configuration cannot be loaded.
- Added a labelled navigation landmark, active-page semantics, keyboard skip link, and visible focus styling.
- Kept all five navigation items visible on narrow screens using a horizontally scrollable navigation row.
- Applied standard form/focus styling to the stock-backtest session-date textarea.
- Updated dashboard release labels and frontend package metadata to 0.55.0.
- Added seven Node built-in UI contract tests and Go embedded-asset UI contract tests.
- Added `README_V0.55.md` and `docs/DASHBOARD_UI_AUDIT_V0.55.md`.

## Safety boundary

No new order workflow was added. Stock decision and screener remain diagnostic; simulated orders are created only by the existing offline paper-simulation and stock-backtest workflows. No broker connection, credentials, live feed, or external order API was introduced.
