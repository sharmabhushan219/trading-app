# v0.64

- Added read-only cross-layer research provenance trace reports.
- Added SHA-256 checks for artifact file, run result, normalized dataset manifest, and original source CSV.
- Cross-checks strategy name/configuration, execution mode, and code version against the stored binding; retains approval checksum, session dates, and input fingerprints.
- Added consistency checks between artifact, dataset manifest, PostgreSQL binding, registered dataset identity, coverage, and stored candle integrity.
- Added a sealed, exclusive-write trace report with `TRACE_VERIFIED`, `DATABASE_ONLY_PARTIAL`, and `MISMATCH_DETECTED` states.
- Added strict `inspect` command to validate a saved trace report checksum.
- Added `tgresearchtrace verify` CLI.
- Added database-only Gin trace endpoint; local-file checks remain explicitly `NOT_CHECKED` at the API.
- Added unit and HTTP route validation tests.
- No database migration; schema remains at migration 000004.
- Offline and paper-only; no broker connection, live feed, credentials, or order API.
