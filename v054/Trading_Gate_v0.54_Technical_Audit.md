# Trading Gate technical audit — v0.54

## 1. Purpose and audit boundary

This is an engineering review of the v0.53 source tree used to create v0.54. It is not a formal penetration test, external security certification, strategy validation, or review of data from a live exchange.

The review covers the Go module layout, command-line entry points, embedded local dashboard, report persistence, test organisation, dependency declarations, and the offline-only boundary.

## 2. Project inventory

The inspected v0.53 tree contained:

| Item | Count / observation |
|---|---:|
| Internal Go packages | 39 |
| CLI / application command directories | 38 |
| Go source files under `cmd` and `internal` | 148 |
| Go source lines under `cmd` and `internal` | approximately 25,860 |
| Go test files | 48 |
| Internal packages with at least one package-level test file | 39 of 39 |
| Third-party Go modules in `go list -m all` | 0 |
| Go module directive | `go 1.23` |
| React runtime in frontend lockfile | React 16.0.0 / ReactDOM 16.0.1 |
| Locked TypeScript version | 5.9.3 |

The source is organised around market-data normalisation, instruments, ingestion and provenance, time/session processing, replay and simulation, strategy and paper accounting, research approval and reporting, and the embedded web dashboard.

## 3. Architecture map

| Area | Main packages / directories | Responsibility |
|---|---|---|
| Instrument and market data | `internal/instruments`, `internal/marketdata`, `internal/aggregation` | Canonical instruments, candles and aggregation |
| Data ingestion and trust | `internal/ingestion`, `internal/datasetprovenance`, `internal/datasetregistry`, `internal/datasetloader`, `internal/datasetaudit`, `internal/coverageaudit` | Import, fingerprint, verify and measure local datasets |
| Time and replay | `internal/sessioncalendar`, `internal/replay`, `internal/instrumentreplay`, `internal/providerreplay`, `internal/simulation` | Exchange-session context and causal availability |
| Strategy and simulated accounting | `internal/strategy`, `internal/stockstrategy`, `internal/stockdecision`, `internal/papertrading`, `internal/papersimulation`, `internal/paperanalytics` | Diagnostic decisions and offline paper simulation |
| Research governance | `internal/researchapproval`, `internal/researchpipeline`, `internal/reproducibility`, `internal/robustness`, `internal/researchreport`, `internal/acceptance` | Approval, immutable run evidence, comparison and acceptance |
| Application interface | `internal/webapp`, `frontend`, `cmd/tgweb` | Loopback-only HTTP API and embedded browser UI |
| Executable tools | `cmd/*` | Explicit CLI entry points for individual workflows |

The Go compiler enforces an acyclic import graph. The web application is a composition layer and imports several domain packages directly; a future service/use-case layer may make this easier to maintain, but that refactor is deferred until the UI audit identifies concrete pressure points.

## 4. Positive findings

1. **Offline boundary is explicit.** `cmd/tgweb` validates that the listen address is loopback. The health endpoint reports offline mode and no broker/live-data connection. The Angel One adapter remains a local request/response contract, not an HTTP client.
2. **Dataset paths are constrained.** Dashboard CSV lookups resolve symlinks and ensure the final file remains inside the project's `testdata` directory.
3. **Request size is bounded.** JSON POST handlers use `http.MaxBytesReader` with a 1 MiB limit.
4. **Useful HTTP security headers exist.** The dashboard applies `nosniff`, frame denial, a restrictive content-security policy, a no-referrer policy and `no-store` caching.
5. **Core package tests are widespread.** Every internal package has a test file; the race-enabled suite completed successfully.
6. **Go dependency surface is small.** The project has no third-party Go modules, and `go mod tidy -diff` produced no changes.
7. **Research approval fails closed.** Short, incomplete or conflicted datasets do not proceed to strategy evaluation.

## 5. Findings fixed in v0.54

### F-01 — HTTP request decoders accepted trailing content

**Severity: Medium. Status: Fixed.**

Before v0.54, dashboard handlers decoded one JSON value and returned without checking whether another JSON value or arbitrary bytes followed it. This allowed an ambiguous body to be partially accepted.

All dashboard JSON handlers now use `decodeJSONRequest`, which rejects unknown fields and requires end-of-file after exactly one JSON value. Regression tests cover valid whitespace, a second JSON value, trailing non-JSON data and unknown fields.

### F-02 — Browser POST endpoints did not validate Origin

**Severity: Medium. Status: Fixed.**

The dashboard binds to loopback, but browser-originated POSTs were not checking the supplied `Origin`. v0.54 rejects a POST to `/api/*` when a non-empty Origin does not exactly match the request's local HTTP host. Origin-less requests remain supported for local CLI tools and automated tests. The server remains loopback-only.

Regression tests cover a cross-origin POST, a same-origin POST, and an Origin-less local request. This is a browser request-boundary safeguard, not authentication; the dashboard must remain a local trusted-user application.

### F-03 — Paper-simulation report writers could replace prior files

**Severity: Medium. Status: Fixed.**

The previous `SaveReportAt` and `SaveMultiSessionReportAt` implementations used `os.WriteFile`, which replaces an existing file. This could destroy a previous report when a path was reused. The automatic filename used only second-level time precision, creating a collision possibility for rapid runs.

v0.54 uses exclusive file creation (`O_EXCL`) and refuses an existing target. New report files are created with owner-only permissions (`0600`), new report directories with owner-only permissions (`0700`), and automatic filenames include nanoseconds. Tests prove that a second write cannot alter the first report.

Note: permissions of directories that already existed before v0.54 are not automatically changed.

## 6. Remaining findings and recommended work

| ID | Priority | Finding | Recommended follow-up |
|---|---|---|---|
| R-01 | Medium | The frontend runtime is pinned to React 16.0.0 and ReactDOM 16.0.1, while TypeScript is locked at 5.9.3. | Plan a compatibility-led runtime upgrade and verify the embedded vendor files, TypeScript output and CSP together. Do not upgrade blindly. |
| R-02 | Medium | The frontend has TypeScript build/check scripts but no automated browser/component test suite. | Add UI tests for navigation, API errors, form validation, empty states and report rendering in v0.55. |
| R-03 | Medium | Coverage is weakest in several key packages: `papersimulation` 56.2%, `datasetprovenance` 57.4%, `simulation` 64.3%, `datasetregistry` 65.7%, and `marketdata` 66.3%. | Add tests for failure paths, malformed inputs, cancellation and edge-case accounting before increasing features. |
| R-04 | Medium | The 38 command directories have no direct `main` package test files. Domain packages are tested and the acceptance runner covers a full workflow, but individual CLI flags and exit codes are not uniformly covered. | Introduce reusable command runners and table-driven CLI tests over time; avoid a large refactor in one release. |
| R-05 | Low / Medium | The web server has `ReadHeaderTimeout` and `IdleTimeout`, but no explicit `WriteTimeout` or graceful signal shutdown. | Add graceful shutdown and an explicit maximum job duration. Do not set a short global WriteTimeout until long-running simulation behavior is measured. |
| R-06 | Medium | Historical realism remains incomplete: fees, taxes, slippage, market impact, corporate actions and survivorship effects are not comprehensively modelled. | Treat these as research-validity limitations; model and document them before interpreting backtest results. |
| R-07 | Low | Top-level README release notes were stale and described the system as having no order functionality, which could be read as excluding internal paper orders. | Updated in v0.54 to distinguish simulated paper orders from real broker orders. |

## 7. Test and quality evidence

The following checks were run against the v0.53 baseline before the v0.54 fixes:

- `go test -race -count=1 -p 4 ./...` — passed.
- `go vet ./...` — passed.
- `go build ./...` — passed.
- `go mod tidy -diff` — no changes required.
- `tsc --noEmit -p frontend/tsconfig.json` — passed using the environment's global TypeScript 5.8.3 compiler.
- `go test -cover -p 2 ./internal/...` — passed for all internal packages.

Package coverage ranged from 56.2% (`papersimulation`) to 96.0% (`paperanalytics`). Coverage is a guide to untested statements, not proof of correctness.

The v0.54 changes add focused tests; the v0.54 release verification commands are recorded in `README_V0.54.md` and must be run against the final tree.

The exact lockfile-based frontend install/build was not performed in the audit environment because `frontend/node_modules` was absent and the npm cache did not contain the locked dependencies. The TypeScript source check passed with the globally installed compiler; users should run `npm ci` and `npm run build` when network/package access is available.

## 8. Current product boundary

The application remains an offline historical-data and paper-simulation prototype:

- The local dashboard exposes diagnostic stock decisions, a batch screener, a causal paper simulation demo, and a rule-based historical stock backtest.
- The decision evaluator and screener output candidates only; they do not create orders.
- The paper simulation and stock backtest can create internal simulated paper orders and fills.
- No broker authentication, credential storage, live market-data transport, derivative execution or real order endpoint exists.
- Synthetic fixtures and current short sample datasets do not establish strategy validity.
- Current strategy validation status remains `NOT_ESTABLISHED` until sufficient eligible historical data and realism checks are completed.

## 9. Recommended next milestone

Continue with v0.55 — Dashboard and UI audit. Verify each screen and interaction against the server API, test responsive and error states, add automated browser-level tests, and document any UI features that are diagnostic-only versus paper-simulation features. Keep the underlying backend and data safeguards unchanged unless a specific tested defect is found.
