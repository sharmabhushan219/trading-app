# v0.31 — Verified dataset-to-paper-simulation integration

v0.31 adds a strict local dataset loading boundary for the existing causal cash-equity paper simulator.

## Data path

1. `tgingest` creates an immutable normalized dataset containing `candles.csv` and `manifest.json`.
2. `datasetloader.Load` calls the dataset registry integrity inspection before opening the candle file.
3. Only datasets with status `valid` are eligible. Warning and rejected datasets are refused.
4. The requested provider/symbol is resolved through the normalized instrument master. Only `EQUITY` instruments are accepted; indexes and options are refused.
5. The loader selects the requested symbol and interval. Empty selections are refused.
6. `tgpaper --dataset` passes those selected candles into the existing audit and causal replay pipeline. The JSON report records dataset ID, SHA-256, and path.

The existing `--input` CSV path remains available for compatibility. When `--dataset` is supplied, it takes precedence and `--input` is ignored.

## Example

Create a verified local dataset from the checked-in synthetic cash-equity fixture:

```bash
go run ./cmd/tgingest \
  --input testdata/paper_equity_fixture.csv \
  --dataset output/datasets/reliance-fixture \
  --timestamp-convention start
```

Run the paper-only simulation using the verified dataset:

```bash
go run ./cmd/tgpaper \
  --dataset output/datasets/reliance-fixture \
  --provider fixture \
  --symbol RELIANCE \
  --interval 1m \
  --date 2026-12-18 \
  --from 09:15 \
  --to 09:20 \
  --report output/reports/reliance-fixture.json
```

The report's top-level `dataset` object records the exact dataset identity used. The simulator still performs its session/window audit and causal replay before paper-account processing.

## Important limitations

- This is local-file-only. It adds no network, broker, account, credential, live-feed, or order functionality.
- Only cash equities can be selected. Indexes and derivatives are rejected.
- The loader requires `valid`, not `warnings`, status. A valid integrity hash does not prove exchange-calendar completeness or historical-data quality.
- The sample fixture is synthetic and is only an integration test. It is not evidence of strategy performance.
- The built-in `tgpaper` momentum strategy is a deterministic smoke-test example, not a strategy recommendation.
- The current audit supports fixed intraday intervals in this path. Daily/weekly/monthly historical context for the ATH strategy remains a separate strategy-history concern and is not automatically inferred from this single-interval dataset selection.
