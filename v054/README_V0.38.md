# Trading Gate v0.38 — Dataset Provenance & Integrity

## Scope

Offline historical-data provenance and integrity checks. This milestone does not connect to brokers, handle credentials, submit orders, or make trading recommendations.

## What changed

- Ingestion manifests now record source byte size, SHA-256 algorithm, and the ordered normalization/validation transformation steps.
- `internal/datasetprovenance` verifies a dataset through the existing dataset registry, hashes the manifest, and optionally compares a supplied local source file with the recorded source hash.
- `cmd/tgprovenance` writes a new JSON audit report and refuses to overwrite an existing report.
- Tests cover matching source bytes, changed source bytes, and modified normalized candles.

## Commands

Create a dataset (destination must not already exist):

```bash
go run ./cmd/tgingest \
  --input testdata/sample_candles.csv \
  --dataset output/datasets/provenance-sample \
  --timestamp-convention start
```

Verify dataset and compare original source bytes:

```bash
go run ./cmd/tgprovenance \
  --dataset output/datasets/provenance-sample \
  --source testdata/sample_candles.csv \
  --output output/research/provenance-audit.json
```

To verify only the normalized dataset, omit `--source`.

The output path must be new; the command does not overwrite prior audit evidence. Use a different output filename for a later run.

## Status interpretation

- `integrity: PASS`: manifest and normalized dataset pass local integrity validation, and no supplied-source mismatch was found.
- `source_check: MATCH`: the supplied local file has the same bytes as the source file recorded during ingestion.
- `source_check: NOT_PERFORMED`: no original source file was supplied.
- `source_check: MISMATCH`: supplied source bytes differ from the recorded source hash; integrity is rejected.
- `integrity: REJECTED`: the dataset failed validation or a source mismatch was found.

## Security and evidence limitations

SHA-256 hashes detect byte changes. They are not digital signatures. Because the manifest is not signed, someone able to replace both the normalized data and manifest can recompute hashes. A source match proves equality with the local file supplied for comparison; it does not prove the source is authoritative, complete, or independently authenticated. Exchange-calendar coverage, listing-to-date history, and lifetime highs remain separate evidence questions.

No API keys, `.env` files, broker credentials, or network connections are required.
