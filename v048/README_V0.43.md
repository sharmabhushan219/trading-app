# Trading Gate v0.43 — Research Dataset Approval Gate

## Purpose

v0.43 adds a fail-closed gate for deciding whether local, immutable datasets meet explicit prerequisites for **exploratory historical research**. It builds on v0.40 dataset comparison, v0.41 conflict investigation, and v0.42 append-only conflict reviews.

This is not strategy validation, a profitability assessment, or an execution authorization system.

## Approval requirements

A candidate is `APPROVED_FOR_EXPLORATORY_RESEARCH` only when all of the following hold:

1. Dataset provenance and normalized candle integrity pass.
2. Dataset registry status is `valid` (warnings and rejected datasets are blocked).
3. The supplied original source file matches the source SHA-256 in the manifest.
4. Every instrument has at least the configured minimum number of daily candles (default 200).
5. Every overlapping candle conflict against the other supplied candidates has a latest append-only review event that exactly matches the generated conflict ID, both dataset IDs, instrument, interval, and timestamp, and explicitly supports this candidate's side.

A missing, unresolved, insufficient, external-evidence-needed, stale, or mismatched review blocks the affected candidate(s). Review-log hash-chain verification must pass before events are used.

## Conflict identity

For daily candles, the stable readable conflict ID is:

`INSTRUMENT-interval-YYYY-MM-DD-leftName-rightName`

The review match also binds both exact dataset IDs and the full UTC candle timestamp. Replacing either dataset therefore invalidates an earlier review even if the readable conflict ID remains the same.

For intraday candles, the conflict ID also includes the full candle time.

## Command

Each dataset needs a matching source file. Run from the project root:

```bash
go run ./cmd/tgresearchapproval \
  --dataset base=output/datasets/v041-base \
  --dataset alternate=output/datasets/v041-alternate \
  --source base=testdata/stock_backtest_daily_fixture.csv \
  --source alternate=testdata/dataset_compare_alternate_fixture.csv \
  --reviews output/research/conflict-reviews.jsonl \
  --minimum-daily-bars 200 \
  --output output/research/approval-v043.json
```

The output file is create-only; the command refuses to overwrite existing evidence. Choose a new output filename for each run.

For a small synthetic unit fixture only, the threshold can be lowered to 1 to exercise conflict logic. That does not make the fixture suitable for meaningful historical strategy research.

## Report interpretation

- `APPROVED_FOR_EXPLORATORY_RESEARCH`: passed this gate's limited prerequisites only.
- `BLOCKED`: one or more prerequisites failed or a conflict was not explicitly reviewed in favour of this exact dataset.
- `strict_strategy_validation` always remains `NOT_ESTABLISHED` in this milestone.

The report states that source hashes do not authenticate publishers, that a daily-bar threshold does not prove lifetime history, and that exchange-calendar completeness is not assessed here. Use the separate calendar-aware research-readiness workflow for calendar evidence.

## Safety and scope

Offline local files only. No network calls, broker connections, credentials, live data, derivatives, automatic source selection, candle correction, merging, or orders.
