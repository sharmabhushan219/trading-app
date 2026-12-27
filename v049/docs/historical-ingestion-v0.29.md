# Historical dataset ingestion — v0.29

This milestone ingests a user-supplied local candle CSV into a new immutable
folder. It is deliberately transport-free: it does not authenticate, download,
request quotes, open a stream, or submit orders.

## Dataset layout

A successful run publishes two files together:

- `candles.csv`: canonical normalized candles, with timestamps represented as
  candle-start times in the configured exchange location (Asia/Kolkata by
  default).
- `manifest.json`: schema version, content-derived dataset ID, SHA-256 hashes
  of the original source and normalized dataset, row counts, instruments,
  intervals, timestamp range, duplicate count, parser issue count and gap count.

The destination must not already exist. The command writes to a temporary
sibling directory and renames it into place only after both files are complete.
It never overwrites an existing dataset. The content-derived dataset ID is
`sha256:<normalized-csv-hash>`.

## Run

```bash
go run ./cmd/tgingest \
  --input testdata/sample_candles.csv \
  --dataset output/datasets/sample \
  --timestamp-convention start
```

For a source that labels fixed-duration intraday candles by their end time,
use `--timestamp-convention end`. Calendar intervals still require a
session-aware adapter and are rejected by the generic end-time normalizer.

Exit codes: `0` means published with no parser issues or detected gaps; `2`
means the dataset was published but quality warnings exist; `1` means ingestion
failed and no completed dataset was published. Inspect `source_report` in the
JSON output before considering a warning-bearing dataset for any research.

## Important limitations

- Gap detection is based on adjacent timestamps within the same local date; it
  is not an exchange-calendar completeness proof.
- A parser-invalid row is recorded in the source report and excluded. A
  duplicate candle is counted and the later duplicate is excluded.
- This release does not split provider API date ranges or call provider APIs.
  Provider request limits must be implemented and tested in a future adapter
  only after official constraints are verified.
- Hashes establish byte identity, not source authenticity or market-data truth.
- Synthetic fixture results are software tests, not evidence of market quality
  or strategy performance.
