# v0.36

- Added multi-instrument research aggregation with independent per-instrument results and errors.
- Added deterministic categorical ordering based on explicit stock decision actions; no numeric ranking score is calculated.
- Added `--batch-input` JSON mode to `tgstockresearch` while preserving single-instrument mode.
- Added batch tests for mixed success/failure, action ordering and deterministic symbol ordering.
- Kept available-history-only ATH semantics and strict eligibility disabled pending independent provenance and calendar validation.
- Kept the entire workflow local, offline and paper-only.
