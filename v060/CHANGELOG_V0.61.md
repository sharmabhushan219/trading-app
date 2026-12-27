# v0.61 — Historical Dataset Registry

- Added additive PostgreSQL migration 000003 for historical dataset metadata and import-run auditing.
- Added source CSV SHA-256 provenance and actual coverage registration to successful `tghistorycapture` runs.
- Recorded STARTED, COMPLETED, REJECTED and FAILED historical import attempts.
- Added read-only dataset and import-run Gin APIs with bounded filters and pagination.
- Added a separate synthetic dataset-registration fixture and tests for validation, filters, migration contents and API fail-closed behavior.
- Existing candles are not auto-registered because prior source checksums are unavailable; all existing rows remain unchanged.
