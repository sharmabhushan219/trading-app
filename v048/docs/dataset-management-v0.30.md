# Dataset management and reproducibility (v0.30)

Trading Gate v0.30 adds a read-only registry for locally ingested datasets. The registry never contacts a market-data provider and never changes a dataset while listing, inspecting, verifying, comparing, or resolving a reference.

## Commands

```bash
# List direct child datasets under a local root
go run ./cmd/tgdatasets list --root output/datasets

# Inspect metadata and verify normalized candle bytes
go run ./cmd/tgdatasets inspect --dataset output/datasets/sample

# Explicit integrity verification (same checks as inspect)
go run ./cmd/tgdatasets verify --dataset output/datasets/sample

# Compare two independently verified datasets
go run ./cmd/tgdatasets compare \
  --left output/datasets/sample \
  --right output/datasets/sample-copy

# Pin a verified dataset for a reproducible simulation configuration
go run ./cmd/tgdatasets pin \
  --dataset output/datasets/sample \
  --output output/refs/research-run.dataset.json

# Resolve and verify the pinned dataset later
go run ./cmd/tgdatasets verify-ref --ref output/refs/research-run.dataset.json
```

## Verification rules

- Dataset directory, `manifest.json`, and `candles.csv` must be real directories/files rather than symlinks at those paths.
- Manifest JSON must use the supported schema and known fields.
- `dataset_id` must equal `sha256:` plus `dataset_sha256`.
- The SHA-256 of `candles.csv` must match the manifest.
- The normalized CSV is parsed again; row count, instrument set, and interval set must agree with the manifest.
- A valid hash proves byte identity, not market-data authenticity, exchange completeness, or strategy quality.
- A dataset is `warnings` when ingestion recorded issues, duplicates, or possible gaps. A dataset is `rejected` when its manifest, file structure, hash, or normalized rows fail verification. CLI exit codes are `0` for valid/success, `2` for warning status, and `1` for rejected/failed verification.
- Gap warnings remain advisory: v0.30 does not claim an exchange-calendar completeness proof.

## Dataset references

A reference stores schema version, dataset ID, SHA-256, and a path relative to the reference file. It is created only for a dataset that passes integrity verification (including warning-status datasets). Existing reference files are never overwritten. Moving the reference or dataset may require updating the reference path; the hash prevents silently resolving to different candle content.

## Comparison semantics

`same_dataset` means both datasets verify and have the same content-derived dataset ID. `changed_fields` reports selected metadata differences; it is not a row-by-row market-data diff. `created_at` and original source-file hashes are intentionally excluded from content identity.

## Scope

Local files only. No HTTP client, broker authentication, credentials, account access, live feed, provider download, or order functionality is added. The project remains an offline educational paper-simulation prototype.
