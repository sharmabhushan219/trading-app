# Trading Gate milestone ledger — baseline at v0.68

This ledger is the source of truth for avoiding repeated work. Implemented capability is not automatically equivalent to validated research evidence.

| Milestone | Capability | State | Do not rebuild |
|---|---|---|---|
| v0.1–v0.17 | Go foundation, market data, replay, candle aggregation, strategy engine, stock research, session calendar, simulation, instruments, scheduling and persistent strategy state | Implemented; tests reported passing | Core engine and state lifecycle |
| v0.18–v0.53 | Expanded strategy/research, paper trading, analytics, robustness, reporting, historical quality and offline acceptance | Implemented in prior milestones | Existing research and paper-simulation workflows |
| v0.54 | Technical audit and backend hardening | Completed | Re-run audit only for a specific defect |
| v0.55–v0.58 | Dashboard/UI audit, documentation/usability and historical-data improvements | Completed | General UI/documentation redesign |
| v0.59 | Gin/GORM/PostgreSQL backend and React/TypeScript dashboard foundation | Implemented | Stack migration |
| v0.60 | Unified normalized market-data pipeline | Implemented and exercised | A second ingestion pipeline |
| v0.60.1 | Historical candle capture and transactional duplicate protection | Implemented and exercised on fixture | Duplicate CSV capture workflow |
| v0.61 | Historical dataset registry and import audit | Implemented and exercised | Another registry/import-run table |
| v0.62 | Read-only registered-dataset readiness assessment | Implemented and exercised | Another readiness classifier |
| v0.63 | Research-run dataset binding | Implemented; no genuine approved run successfully bound | Fake or synthetic binding presented as genuine research evidence |
| v0.64 | Research provenance and traceability | Implemented; complete genuine evidence chain pending | A parallel provenance system |
| v0.65 | Synthetic Angel One-compatible stream fixture adapter | Implemented and exercised | Live brokerage integration |
| v0.66 | Stream reliability checks and local checkpoint recovery | Implemented and exercised | Duplicate/stale/gap detector rewrite |
| v0.67 | PostgreSQL cursor reconciliation and missing-local-checkpoint recovery | Implemented and exercised | Another checkpoint/cursor subsystem |
| v0.68 | Offline MVP release and final acceptance | Acceptance checks A01–A08 completed; packaging condition documented | New trading features or repeat of completed acceptance checks |

## v0.68 acceptance evidence

- A01 Project root/version: PASS. Project root and Go module confirmed; VERSION is 0.68.
- A02 Go correctness: PASS. Release verification script completed race tests, vet and build successfully. Evidence: output/release/v068-verification-20261228T060938Z.log.
- A03 Database: PASS. Migration version 4, dirty=false.
- A04 Dataset/research safeguards: PASS. Readiness and trace endpoints exercised; no genuine approved research binding exists. Dataset 1 remains INTERVAL_SPECIFIC_REVIEW_REQUIRED and strict strategy validation remains NOT_ESTABLISHED.
- A05 Stream recovery: PASS based on previously recorded v0.67 recovery evidence. Database cursor reconciliation recovered sequence 106; no new events were published during replay.
- A06 Dashboard smoke: PASS. Local server started; dashboard and relevant API endpoints returned successfully.
- A07 Offline boundary: PASS for the scoped source inspection performed. No provider HTTP/WebSocket client or broker order API was found in the inspected Go source. This is not a claim of exhaustive formal verification.
- A08 Release hygiene: PASS WITH PACKAGING CONDITION. The v060 source tree has no discovered local .env, key or database file at the inspected depth; runtime output is ignored by Git. No distributable archive has been created or inspected. Any future archive must exclude credentials, .env files, local output/checkpoints, private datasets, database backups and database volumes.

## Evidence-backed v0.67 recovery result

The recorded run reported: no local checkpoint file; zero local cursors; one database cursor; one reconciled cursor; resume true; zero accepted quotes; zero newly published events; six fixture quotes classified as replayed from checkpoint; database sequence 106 for RELIANCE. Race tests, vet and build passed.

## Outstanding limitations

1. The Angel One-compatible stream is synthetic fixture replay, not a live data integration.
2. No live brokerage account, credential, session or order workflow is part of this release.
3. A complete genuine approved dataset → evaluated research artifact → PostgreSQL binding → verified trace chain has not been demonstrated.
4. Historical coverage and realism are not sufficient to claim strategy validity.
5. Crash-boundary behavior between PostgreSQL writes and local checkpoint writes still requires explicit failure-injection testing. Cursor reconciliation is not a blanket exactly-once guarantee.
6. No distributable release archive has been generated or inspected; packaging exclusions remain mandatory.
7. Frontend smoke testing does not establish full browser, usability or production acceptance.

## Research status

Synthetic fixtures and the currently registered one-candle NIFTY50 15-minute dataset are test evidence only. They do not establish strategy validity or a completed genuine research run. Do not promote them to approved research evidence.

## v0.69 — Genuine Historical Evidence Completion

**Outcome: BLOCKED — genuine historical evidence unavailable.**

Completed:
- Inventoried registered historical datasets and local CSV/JSON fixtures.
- Inspected the existing research readiness implementation.
- Confirmed the registered NIFTY50 15-minute dataset contains only one candle.
- Confirmed available stock ATH and stock backtest files are short synthetic fixtures.
- Confirmed the 39-line intraday fixture contains synthetic option instruments and only a short sample.
- Reviewed existing documentation identifying unresolved source authenticity, historical completeness, corporate-action, exchange-calendar and survivorship limitations.
- Confirmed existing registry, provenance, readiness, certification and research-trace capabilities; no duplicate subsystem is justified.

Acceptance decision:
- No available dataset has established genuine source authenticity and sufficient historical coverage.
- No dataset is approved for strategy research.
- Strict strategy validation remains NOT_ESTABLISHED.
- Synthetic fixtures remain test evidence only and must not be promoted to approved historical research evidence.
- No research run or dataset binding is to be fabricated.

**v0.69 is closed with a documented external evidence blocker, not a software implementation failure.**

## Next milestones

- v0.70 — Reproducible end-to-end research evidence run, conditional on obtaining and approving a genuine historical dataset.
- v0.71 — Strategy-specific historical validation, independently for stock and NIFTY options rules, conditional on sufficient eligible historical data.
- v0.72 — Fix only measured defects found during acceptance; no speculative rewrite.

**Dependency:** v0.70 and v0.71 must not proceed using synthetic fixtures or the existing one-candle dataset as approved research evidence.

## Rule for adding future milestones

Before proposing a new version, map each task to an unmet acceptance item or demonstrated defect. If an equivalent capability exists and its evidence passes, mark it complete and do not implement it again. If evidence is missing, test the existing capability first; do not create a second subsystem to compensate for an unverified first one.
