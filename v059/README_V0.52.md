# Trading Gate v0.52 — Consolidated Research Reports and Analytics

## Scope

v0.52 adds a read-only consolidation layer over evidence produced by earlier milestones. It does not re-run the strategy, modify datasets, approve a dataset, or choose a configuration.

The consolidated report can link:

- The v0.44+ research-pipeline report, including dataset approval decisions and any embedded multi-session evaluation evidence.
- The v0.49 explicit-calendar coverage-audit report.
- A v0.50 immutable run artifact, whose run identity and result SHA-256 are verified by `reproducibility.ReadArtifact`; each session is summarized with causal counts, decisions, orders, fills, ledger entries, risk events, and cash/equity changes.
- A v0.50 run-comparison report, structurally validated and linked to the supplied run artifact.
- A v0.51 robustness report, whose internal report SHA-256 is verified and whose baseline/scenario list must include the supplied run artifact.

## Package and command

- `internal/researchreport`: reads, validates, cross-links and summarizes the supplied evidence; seals the consolidated report with SHA-256; writes it atomically without overwriting existing evidence.
- `cmd/tgresearchreport`: command-line interface for consolidation.

## Build a pipeline-only consolidated report

A pipeline report is required. Coverage, run, comparison and robustness inputs are optional.

```bash
go run ./cmd/tgresearchreport \
  --pipeline output/research/pipeline-v050-blocked-check.json \
  --output output/research/consolidated-v052.json
```

This works even when approval blocks the selected dataset. The resulting consolidated status will say `BLOCKED_BY_RESEARCH_APPROVAL`; it does not invent evaluation or run evidence.

## Add coverage evidence

```bash
go run ./cmd/tgresearchreport \
  --pipeline output/research/pipeline-v050-blocked-check.json \
  --coverage output/research/coverage-audit-v049.json \
  --output output/research/consolidated-v052-coverage.json
```

Coverage results are summarized by completeness status, series, issues, expected candles and missing candles. The coverage audit file is byte-fingerprinted, but the v0.49 format does not bind that report to a dataset ID or sign its contents. The consolidated report states this limitation explicitly.

## Add immutable run and robustness/comparison evidence

Only a pipeline report with a completed, approval-gated evaluation can be paired with a run artifact. v0.52 verifies that the run artifact's dataset, strategy, configuration, mode, version and evaluation match the pipeline evidence.

```bash
go run ./cmd/tgresearchreport \
  --pipeline output/research/pipeline-v050-completed.json \
  --run output/paper-runs/baseline.json \
  --robustness output/research/robustness-v051.json \
  --comparison output/research/comparison-v050.json \
  --output output/research/consolidated-v052-full.json
```

When a robustness report is supplied, `--run` is required and its run ID must appear as the baseline or one of the scenarios. The same linkage rule applies to a run-comparison report.

## Report statuses

- `BLOCKED_BY_RESEARCH_APPROVAL`: the selected dataset was blocked; no strategy evaluation should have started.
- `APPROVED_EVALUATION_NOT_COMPLETED`: approval passed, but the pipeline did not produce a completed evaluation.
- `CONSOLIDATED_WITH_DATA_QUALITY_LIMITATIONS`: coverage evidence is incomplete, only partially assessed, or contains quality issues.
- `EVALUATION_NOT_RECORDED_AS_IMMUTABLE_RUN`: pipeline evaluation completed, but no immutable run artifact was supplied.
- `CONSOLIDATED_WITH_ROBUSTNESS_EVIDENCE`: verified run and linked robustness evidence were consolidated.
- `CONSOLIDATED_WITH_RUN_EVIDENCE`: verified run evidence was consolidated without a robustness report.

The report's strategy-validation field is always `NOT_ESTABLISHED`. A consolidated report is not a validation certificate or prediction.

## Integrity and limitations

- Pipeline and coverage reports are schema-validated and byte-fingerprinted, but their existing formats are not digitally signed.
- Run artifacts are checked using their deterministic run ID and result SHA-256.
- Robustness reports are checked using their own report SHA-256.
- Comparison reports are structurally validated and byte-fingerprinted; the older comparison format has no embedded report digest.
- The consolidated report has its own SHA-256 and is created without overwriting an existing file. The digest is deterministic for identical input files and derived evidence.
- File hashes demonstrate byte identity, not data-provider authenticity or exchange authority.
- Performance figures remain descriptive paper-simulation metrics and depend on the simulator's fill, marking, and cost assumptions.
- Current short fixtures remain blocked by the existing daily-history approval threshold. v0.52 does not weaken it.

## Verification

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Offline / synthetic-compatible / paper-only. No broker connections, credentials, live feeds, derivatives, or external orders.
