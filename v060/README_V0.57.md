# Trading Gate v0.57 — Historical Data Import Improvements

## Dashboard import screen

Start the application from the directory containing `go.mod`:

```bash
go run ./cmd/tgweb
```

Open `http://127.0.0.1:8090` and choose **Data import**.

### Candle CSV workflow

1. Copy a local candle CSV directly into `testdata/`.
2. Open **Data import** and refresh the catalogue.
3. Select the source CSV and choose whether the source timestamp marks candle start or candle end.
4. Select **Preview CSV**. Review row count, valid rows, instruments, intervals, duplicates, gaps, source hash and row-level issues.
5. Enter a new dataset name and select **Publish immutable dataset**.

The preview does not write files. Publishing creates a new directory at `output/datasets/<name>` containing `candles.csv` and `manifest.json`. Existing destinations are rejected. Invalid rows are excluded by the parser; if other valid rows exist, the dataset may be published with warnings. A preview with zero valid rows is blocked.

### Instrument master mapping

1. Copy an Angel One scrip-master JSON export or Zerodha instruments CSV into `testdata/`.
2. Select the matching provider and source file.
3. Set a default underlying only when option rows lack an underlying name in the source.
4. Select **Preview instrument mapping** and inspect the normalized Trading Gate fields.
5. Enter a new output name and select **Publish normalized master**.

The normalized CSV is created at `output/instruments/<name>.csv`. Unsupported instrument types are counted and skipped rather than guessed. Malformed supported records fail the preview. Existing normalized master files are not overwritten. Publishing a master does not automatically replace `testdata/instrument_master.csv`.

### Dataset discovery

The bottom section lists directories under `output/datasets` that contain a readable manifest. It shows row count, instruments, intervals, dataset ID and current provenance integrity result. A SHA-256 integrity result detects changed bytes; it does not prove that a data provider is authoritative or that history is complete.

### Important limitations

- The dashboard does not upload arbitrary files. Place files inside `testdata` using your local file manager or terminal. The API rejects path traversal and symbolic links.
- Imported candle datasets are immutable research directories. Existing dashboard simulation selectors continue to use source CSV files inside `testdata`; the CLI research tools consume immutable dataset directories.
- Imported instrument masters are saved separately. They do not silently replace the active dashboard instrument master.
- Publishing a dataset does not grant research approval. Run provenance, coverage and research approval tools separately. Short or incomplete history remains blocked by existing thresholds.
- The application remains offline, synthetic-compatible and paper-only. It does not connect to a broker, request credentials, access live data or place orders.

## Validation

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
cd frontend
npm run check
npm run build
```
