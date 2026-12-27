# v0.57 — Historical Data Import Improvements

- Added `ingestion.PreviewCSV`, which runs the same candle parser and validators as ingestion without publishing a dataset.
- Added `/api/import/catalog` for discovering supported local candle files, instrument-master source files, and existing immutable datasets with integrity status.
- Added candle preview and publish endpoints. Candle imports are restricted to regular local files directly inside `testdata`; timestamp convention is explicit; destination names are validated; existing datasets are never overwritten.
- Added Angel One JSON and Zerodha CSV instrument mapping preview and normalized-master publishing. Unsupported instrument rows are counted and skipped, while malformed supported records fail with actionable errors.
- Normalized instrument-master CSV output now uses exclusive creation and owner-only file permissions; an existing output is not overwritten.
- Added a Data import dashboard screen for candle previews, row issue review, instrument field mapping, immutable publishing, and dataset discovery.
- Added API tests for previews, publish workflows, path traversal rejection, instrument mapping, integrity discovery, and no-overwrite behavior.
- Research approval thresholds and offline/paper-only boundaries are unchanged. Imported candle datasets are discovered in `output/datasets`; existing dashboard simulation selectors still use CSV fixtures in `testdata`, while immutable datasets are used by CLI research workflows.

All import operations are local-file only. No network requests, broker credentials, live data or external orders are used.
