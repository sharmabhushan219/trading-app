# v0.41

- Added field-level historical candle conflict investigation.
- Added exact left/right OHLCV and optional bid/ask values and deltas.
- Added conflict classification and explicit unresolved conclusions.
- Verifies dataset provenance before reading candle content; tampered/rejected datasets are blocked.
- Added `tgconflictinvestigate` CLI and tests for value accuracy, integrity blocking, and report overwrite protection.
- No source selection, resolution, merging, correction, or mutation.
