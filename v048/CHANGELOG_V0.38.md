# v0.38 — Dataset Provenance & Integrity

- Extended ingestion manifests with source byte size, hash algorithm, and explicit transformation steps.
- Added `internal/datasetprovenance` for local dataset, manifest, and optional original-source hash verification.
- Added `cmd/tgprovenance` to emit non-overwriting JSON audit reports.
- Added tests for source match, source mismatch, and normalized dataset tampering.
- Preserved conservative claims: hashes are not signatures and do not establish source authenticity or historical completeness.
- Offline only; no broker connection, credentials, or orders.
