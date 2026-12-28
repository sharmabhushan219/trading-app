# v0.63 — Research Run Dataset Binding

## Goal

Bind an immutable local research-run artifact to the exact historical dataset
registered in PostgreSQL. The binding is an additional provenance record; it
does not run a strategy, backtest, replay, or order workflow.

## Hash semantics

There are two distinct hashes and they must not be compared as though they
identify the same bytes:

- `artifact_dataset_sha256` is the hash of the normalized `candles.csv` inside
the local immutable dataset directory. It is also the value used by the
research artifact's dataset identity.
- `source_sha256` is the hash of the original source CSV bytes. The local
`manifest.json` records it as `source_sha256`, and the PostgreSQL historical
dataset registry stores the same source-byte hash.

The verified manifest bridges those identities. Its own SHA-256 is also stored
in the binding so the exact bridge document is fingerprinted. Binding creation
requires:

1. The research artifact passes `reproducibility.ReadArtifact` verification.
2. The local dataset and supplied original source CSV pass
   `datasetprovenance.Verify` with `source_check=MATCH`, plus registry inspection.
3. The artifact dataset ID and normalized-data hash match the dataset manifest.
4. The manifest source hash matches the registered PostgreSQL source hash.
5. The registered instrument and interval are listed by the verified manifest.
6. Registered coverage lies within the manifest's first/last candle timestamps.
7. The registered dataset's current candle rows, provenance counts, coverage,
   and completed import audit pass the existing v0.62 registry-integrity check.
8. The PostgreSQL dataset is still `REGISTERED` and its identity is rechecked
   inside the insert transaction.

## Database behavior

Migration `000004_research_run_dataset_bindings` creates one immutable binding
per `(research_run_id, registered_dataset_id)` pair. A research run can bind
multiple registered instrument/interval partitions, while a duplicate link to
the same registered dataset is rejected. A foreign key references
`historical_datasets` with `ON DELETE RESTRICT`. A database trigger rejects
updates and deletes. No existing candles, datasets, or previous import runs
are rewritten.

## Commands

First apply the migration:

```bash
go run ./cmd/tgdb migrate-up
go run ./cmd/tgdb version
```

Create a binding after a run artifact and its dataset directory exist:

```bash
go run ./cmd/tgresearchbinding bind \
  --artifact /path/to/research-run-artifact.json \
  --dataset-path /path/to/immutable-dataset-directory \
  --source-csv /path/to/original-source.csv \
  --registered-dataset-id 123
```

Read an existing binding:

```bash
go run ./cmd/tgresearchbinding show --run-id 'sha256:<64-hex-digest>' --registered-dataset-id 123
```

The read-only API lists bindings:

```text
GET /api/research/dataset-bindings
GET /api/research/dataset-bindings?dataset_id=123
GET /api/research/dataset-bindings?run_id=sha256%3A<64-hex-digest>
```

## Expected refusal cases

A binding is refused when the file artifact or local dataset fails integrity
verification; hashes disagree; the registered dataset is quarantined; its
instrument, interval, source checksum, or coverage differs; or the same research-run/dataset pair is
already bound. Refusal does not alter the existing binding or market data.

The binding proves declared byte-identity relationships and database
referential integrity. The current registered-candle snapshot must also pass
registry-integrity reconciliation, but exploratory eligibility and strict
strategy validation are not granted by binding. It does not authenticate the original data publisher,
prove exchange-calendar completeness, establish lifetime high/low coverage,
or establish strategy validity. Strict strategy validation remains
`NOT_ESTABLISHED`. The platform remains offline / synthetic / paper-only.
