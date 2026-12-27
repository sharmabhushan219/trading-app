# v0.43 — Research Dataset Approval Gate

- Added `internal/researchapproval` and `cmd/tgresearchapproval`.
- Verifies dataset provenance, registry status, original-source byte match, and per-instrument minimum daily history.
- Recomputes exact overlapping candle conflicts across the supplied candidate set.
- Requires the latest hash-chain-verified review to match conflict ID, both exact dataset IDs, instrument, interval, and full candle timestamp.
- Blocks candidates with missing, unresolved, insufficient, stale, or mismatched conflict reviews.
- A `LEFT_SOURCE_SUPPORTED` / `RIGHT_SOURCE_SUPPORTED` human review supports only the corresponding exact candidate for exploratory research; reviewer evidence is not independently authenticated.
- Approval is limited to exploratory research prerequisites; strict strategy validation remains `NOT_ESTABLISHED`.
- Reports are create-only and preserve dataset inputs; no source selection, candle mutation, merging, broker connectivity, credentials, live data, derivatives, or orders.
