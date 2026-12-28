# Install v0.63 overlay

Run from the existing v0.62 project root (the directory containing `go.mod`):

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.63_research_run_dataset_binding_overlay.zip -d .
```

This overlay does not replace `go.mod`, `go.sum`, `.env`, or previous migration
files. Verify first:

```bash
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

Then load the existing PostgreSQL environment and apply migration 4:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
go run ./cmd/tgdb migrate-up
go run ./cmd/tgdb version
```

Expected migration version: `4 | dirty=false`.

To bind a verified run artifact:

```bash
go run ./cmd/tgresearchbinding bind --artifact /path/to/run-artifact.json --dataset-path /path/to/dataset --source-csv /path/to/original-source.csv --registered-dataset-id ID
```

To inspect a binding:

```bash
go run ./cmd/tgresearchbinding show --run-id 'sha256:<64-hex-digest>' --registered-dataset-id ID
```

The original source CSV must be the same file bytes used by both ingestion and historical capture. The run artifact's normalized-dataset SHA-256 and the database registry's
source-CSV SHA-256 are different hash domains. The verified dataset manifest
must connect them. A mismatch is a deliberate refusal, not an error to bypass.
