# v0.64 overlay installation

Apply from the existing `v060` project root:

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.64_research_provenance_traceability_overlay.zip -d .
```

This overlay does not replace `go.mod`, `go.sum`, `.env`, SQL migrations, or existing database records. No migration is required; retain database version 4.

Run verification:

```bash
set -e
go test -race -count=1 ./internal/researchtrace
go vet ./internal/researchtrace
go build ./internal/researchtrace

go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

Start the dashboard after the full checks pass:

```bash
GIN_MODE=release go run ./cmd/tgweb --require-database
```

Database-only trace endpoint:

```bash
curl -sS 'http://127.0.0.1:8090/api/research/dataset-binding-trace?run_id=sha256:<64-hex>&dataset_id=<id>'
```

A full local report requires an already-existing v0.63 binding and the exact immutable artifact, dataset directory, and original source CSV:

```bash
go run ./cmd/tgresearchtrace verify \
  --artifact /path/to/immutable-run-artifact.json \
  --dataset-path /path/to/immutable-dataset \
  --source-csv /path/to/original-source.csv \
  --registered-dataset-id 123 \
  --output output/provenance/run-trace-001.json
```

The report path must not already exist. The CLI does not modify PostgreSQL or its input evidence. A mismatch report is written for audit and then returns a non-zero exit status. To reload and check the report seal later:

```bash
go run ./cmd/tgresearchtrace inspect --report output/provenance/run-trace-001.json
```
