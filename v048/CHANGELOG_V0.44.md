# v0.44 — End-to-End Research Pipeline Foundation

- Added `internal/researchpipeline` to coordinate the v0.43 research approval gate and an explicit evaluator callback.
- Added a fail-closed boundary: blocked datasets return before evaluator invocation.
- Added exact selected-candidate validation, context cancellation checks, JSON result validation, and create-only report writing.
- Added `cmd/tgresearchpipeline` for repeatable candidate/source selection and approval reporting.
- Added tests for blocked-dataset short-circuiting and approved-dataset evaluator invocation.
- Kept the CLI honest about the remaining integration: it does not claim to run a strategy without the required intraday dataset and causal evaluator wiring.
- No candle changes, automatic source selection, network access, broker integration, or external orders.
