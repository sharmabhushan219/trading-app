# Dashboard and UI Audit — v0.55

## Scope

Reviewed the embedded dashboard source, bundled React runtime references, five screen renderers, API request flows, responsive CSS, static HTML shell, and the existing Go webapp HTTP tests.

## Screen-by-screen audit

| Screen | Purpose | API / interaction | Result and boundary |
|---|---|---|---|
| Overview | Summarises local datasets, instrument count and offline mode; opens other modules | `GET /api/config`; navigation buttons | Functional module overview. Metrics describe recognised local fixtures, not data quality or approval. |
| Paper simulation | Runs a causal historical replay and presents audit, orders, fills, positions and descriptive metrics | `POST /api/simulate` | Simulated paper activity only. No manual order ticket. |
| Stock decision | Evaluates one 15:10 stock snapshot and explains rule outcomes | `POST /api/stock-decision` | Diagnostic only; no order is generated. |
| Stock screener | Evaluates a supplied batch of snapshot rows | `POST /api/stock-screener` | Diagnostic only; no order is generated. |
| Stock backtest | Applies the existing stock rules across selected historical sessions and displays the paper portfolio/report | `POST /api/stock-backtest` | Generates internal simulated orders/fills; no external order is possible. |

## Findings and fixes

### Fixed in v0.55

1. **Error response parsing:** requests previously called `response.json()` before checking HTTP status. A non-JSON error page could therefore produce an unhelpful parse exception. All five configuration/action request paths now use one defensive response reader.
2. **Stale report visibility:** paper simulation could leave the previous report visible while a new run was pending or had failed. All four action paths clear their previous output at request start.
3. **Weak operation feedback:** completed actions now announce what completed. Errors are exposed through an alert region.
4. **Ambiguous connection status:** the top bar now distinguishes connecting, connected and unavailable states. A retry control appears if the configuration request fails.
5. **Mobile navigation loss:** the previous narrow-screen CSS hid all sidebar navigation controls. v0.55 keeps the navigation visible in a horizontally scrollable row.
6. **Keyboard and screen-reader cues:** added a skip link, labelled navigation landmark, `aria-current` on the active page, polite status announcements, and visible focus styling.
7. **Text area styling:** the backtest dates textarea now follows the common field and focus styling.
8. **Stale UI version text:** the dashboard labels now display v0.55 rather than v0.26.

## Verification added

- Node built-in UI contract tests validate the five screen entries, accessibility hooks, mobile navigation CSS, API response-reader usage, stale-result clearing, offline boundaries, and defensive response handling for success/error/invalid/empty bodies.
- Go embedded-asset tests ensure the served dashboard bundle and stylesheet contain the UI contract features.
- Existing Go webapp HTTP tests cover health/config and paper-simulation, stock-decision, stock-screener, and stock-backtest endpoints, including relevant invalid-input/fail-closed cases.

## Deferred findings

- No full browser automation runner is currently part of the project. Contract tests cannot prove actual rendered layout or keyboard operation in every browser. Add a separate browser automation milestone after selecting a supported tool and execution environment.
- Embedded React 16.0.x is old. Upgrade only with a separate compatibility plan, regression suite and vendor/license review.
- Dashboard research-management workflows remain CLI-only: ingestion, approval, coverage, reproducibility, robustness, consolidated reports and acceptance reporting.
- The UI's decision evaluator and screener remain diagnostic; do not add a manual order ticket under the current offline/paper-only scope.

## Audit conclusion

The five-screen dashboard has functional local API workflows and now gives clearer operation feedback, connection state, mobile navigation and accessibility semantics. v0.55 improves interface reliability but does not claim complete browser-level accessibility certification or replace the need for real device/browser testing.
