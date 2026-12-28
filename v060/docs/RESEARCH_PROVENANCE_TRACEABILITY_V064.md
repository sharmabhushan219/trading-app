# v0.64 — Research Provenance & Traceability

## Purpose

Produce an auditable read-only trace from a stored v0.63 research-run dataset binding to the exact research artifact, normalized dataset, original source CSV, PostgreSQL registry row, and current candle rows.

## New package and command

- `internal/researchtrace`: report model, individual check statuses, report SHA-256 sealing, strict report loading/seal verification, and exclusive report writing.
- `cmd/tgresearchtrace verify`: local full-chain verification command.
- `cmd/tgresearchtrace inspect`: reloads a saved report and verifies its embedded SHA-256 before printing it.
- `internal/platform/ginapp/research_trace.go`: database-only trace endpoint.

## Full local verification

The CLI first validates the immutable artifact using `reproducibility.ReadArtifact`, verifies local dataset and source bytes with `datasetprovenance.Verify`, inspects normalized contents using `datasetregistry.Inspect`, and then reads the exact binding and current PostgreSQL dataset research snapshot. It recomputes the dataset readiness integrity result and compares the current registry identity/coverage to the immutable binding. Strategy name, strategy-configuration SHA-256, mode, and code version are cross-checked against the binding; approval SHA-256, session dates, and input fingerprints are retained in the report.

Required command arguments:

- `--artifact`: immutable artifact JSON created by `tgrunrecord`.
- `--dataset-path`: immutable normalized dataset directory.
- `--source-csv`: original source CSV bytes referenced by the dataset manifest.
- `--registered-dataset-id`: dataset ID linked by the v0.63 binding.
- `--output`: new report path; existing files are never replaced.

## API semantics

`GET /api/research/dataset-binding-trace?run_id=sha256:<64-hex>&dataset_id=<id>` performs read-only database checks. It cannot verify local file bytes and therefore always leaves artifact/dataset/source file checks as `NOT_CHECKED`. The endpoint must not imply a full verification merely because the database binding is present.

## No schema migration

v0.64 adds no tables or columns. It uses v0.63 migration 000004 and the existing historical dataset registry. Database version remains 4.

## Evidence boundaries

A `TRACE_VERIFIED` result establishes agreement among the named hashes and identities at verification time. It does not authenticate the publisher, prove exchange completeness, establish lifetime all-time-high history, or validate a strategy. Readiness and strict validation are reported independently; strict validation remains `NOT_ESTABLISHED` unless separately approved.
