# v0.45 — Causal Research Execution Integration

- Added a concrete `researchpipeline` adapter for the existing `papersimulation` engine.
- Added immediate dataset integrity and identity re-verification before candle loading.
- Added strict checks for approved status, canonical candle parsing, duplicates, and empty datasets.
- Added a caller-owned configuration factory for explicit strategy, instrument master, session audit, causal resolver, and paper portfolio configuration.
- Added a regression test proving post-approval dataset tampering prevents the configuration factory from running.
- Kept the CLI approval-only until all strategy and session inputs can be explicitly configured; no implicit defaults or fabricated performance reports.
- Offline / synthetic / paper-only. No broker, live feed, credentials, derivatives, or external orders.
