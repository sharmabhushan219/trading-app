# Trading Gate v0.36 — Multi-Stock Historical Research

v0.36 adds batch evaluation on top of the v0.35 single-instrument research report.

## What's new

- `stockresearch.EvaluateMany` evaluates each supplied snapshot independently.
- A failure for one instrument is retained as an item-level `ERROR`; it does not discard successful reports for other instruments.
- The consolidated report records item, success and error counts.
- Results are ordered by explicit decision category (`EXIT_CANDIDATE`, `ENTRY_CANDIDATE`, `HOLD`, `NO_ACTION`, `ERROR`), then instrument symbol. This is categorical organization, not a performance score or recommendation.
- `tgstockresearch --batch-input` accepts a local JSON array of `stockdecision.Snapshot` values. Each snapshot includes its own daily, weekly and monthly completed history.
- Available-history ATH and unassessed coverage limitations remain explicit. `strict_strategy_eligible` remains false.

## Run multi-stock research

Prepare a JSON file containing an array of snapshots. Each snapshot must contain `ObservedAt`, `Instrument`, `CurrentPrice`, `PreviousDayHigh`, `PreviousDayLow`, `PositionOpen`, and `ATHHistory`. `ATHHistory` contains `Instrument`, `Daily`, `Weekly`, and `Monthly` arrays. Candle objects use the `marketdata.Candle` JSON fields: `instrument`, `interval`, `timestamp`, `open`, `high`, `low`, `close`, and `volume`.

Example command:

```bash
go run ./cmd/tgstockresearch \
  --batch-input testdata/stock_research_batch.json \
  --output output/research/multi-stock-report.json
```

The input timestamps must satisfy the existing 15:10 IST decision contract. Candle histories must match their snapshot instrument and timeframe. The CLI does not fetch data or connect to a broker.

## Single-stock mode

The existing v0.35 flags (`--instrument`, `--daily`, `--weekly`, `--monthly`, `--observed-at`, `--price`, `--previous-day-high`, `--previous-day-low`, and `--position-open`) remain available when `--batch-input` is omitted.

## Validation

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Offline historical research only. No credentials, broker authentication, or orders.
