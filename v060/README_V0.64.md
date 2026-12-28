# Trading Gate v0.64 — Research Provenance Traceability

v0.64 adds read-only trace reports across an existing immutable research artifact, normalized dataset, original source CSV, PostgreSQL dataset registry, and v0.63 research-run binding.

## What it verifies

- The research artifact's internal run-manifest and result checksum.
- The artifact file SHA-256 and run/result identities against the immutable binding.
- Strategy name, strategy-configuration SHA-256, execution mode, and code version against the stored binding; approval-evidence SHA-256, session dates, and input fingerprints are retained in the report.
- The normalized `candles.csv` and its `manifest.json`.
- The original source CSV checksum against the dataset manifest and binding.
- Instrument, interval, dataset identity, and coverage relationships.
- The existing PostgreSQL binding against the current registered dataset and stored candle evidence.

A trace result is an integrity/provenance report only. It does not run a strategy, perform a backtest, change research eligibility, or establish strict strategy validation.

## CLI

From the v060 project root, configure the database URL in the current shell, then run:

```bash
 go run ./cmd/tgresearchtrace verify \
   --artifact /path/to/immutable-run-artifact.json \
   --dataset-path /path/to/immutable-dataset \
   --source-csv /path/to/original-source.csv \
   --registered-dataset-id 123 \
   --output output/provenance/run-trace-001.json
```

The command is read-only with respect to PostgreSQL and its input artifacts. It writes a new trace report with mode `0600`; it refuses to overwrite an existing report. A mismatch report is still written for audit and the command exits non-zero.

## API

`GET /api/research/dataset-binding-trace?run_id=sha256:<64-hex>&dataset_id=<id>` returns a database-only trace view. Because the server does not access arbitrary local artifact paths, file-level checks are explicitly `NOT_CHECKED` and the overall status is `DATABASE_ONLY_PARTIAL`. Use the local CLI for a full trace.

## Trace statuses

- `TRACE_VERIFIED`: all required artifact, normalized dataset, source, binding, registry, and stored-candle checks passed.
- `DATABASE_ONLY_PARTIAL`: database binding and registry evidence are available, but one or more local-file checks were not performed.
- `MISMATCH_DETECTED`: at least one checked identity or integrity condition failed.

Each individual check is `PASS`, `FAIL`, or `NOT_CHECKED`. The report has its own SHA-256 checksum. Re-open and verify a saved report with:

```bash
go run ./cmd/tgresearchtrace inspect --report output/provenance/run-trace-001.json
```

## Limits

SHA-256 proves byte equality, not source authenticity or market-data completeness. Calendar coverage, corporate actions, survivorship, and strategy-specific validity remain separate research questions. `strict_strategy_validation` remains `NOT_ESTABLISHED` unless separate evidence/approval gates establish otherwise.

This release is offline and paper-only. No broker connection, credentials, live market feed, or order API is added.
