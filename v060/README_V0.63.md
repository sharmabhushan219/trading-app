# Trading Gate v0.63 — Research Run Dataset Binding

v0.63 adds an immutable provenance link between a verified local research-run
artifact and its matching PostgreSQL historical-dataset registration.

## Added

- `internal/researchbinding`: cross-checks run, artifact, normalized dataset,
  source CSV, registered instrument/interval, and coverage identity.
- `internal/persistence/research_run_bindings.go`: transactional immutable
  binding persistence with an in-transaction registered-dataset recheck.
- Migration `000004_research_run_dataset_bindings`: adds the binding table,
  foreign key, run/dataset-pair uniqueness, manifest/source hash checks, current candle-integrity rechecks, and an UPDATE/DELETE rejection
  trigger.
- `cmd/tgresearchbinding bind`: verifies the artifact, normalized dataset, and original source CSV, then
  creates one binding for a registered instrument/interval dataset partition. A run may have several bindings for different registered dataset IDs.
- `cmd/tgresearchbinding show`: retrieves an existing binding.
- `GET /api/research/dataset-bindings`: read-only binding listing and filters.

## Apply

Extract this overlay over the completed v0.62 project. It does not replace
`go.mod`, `go.sum`, `.env`, or prior migrations. Run the full Go checks before
applying migration 4. Then run `go run ./cmd/tgdb migrate-up`.

See `docs/RESEARCH_RUN_DATASET_BINDING_V063.md` for hash semantics, exact CLI
commands, API behavior, and refusal cases.

## Safety and limitations

Binding is provenance metadata only. It does not execute simulations or
orders. SHA-256 establishes byte equality for the inputs checked, not source
authenticity or strategy validity. Strict validation remains
`NOT_ESTABLISHED`.
