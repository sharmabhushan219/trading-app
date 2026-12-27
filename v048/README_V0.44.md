# Trading Gate v0.44 — End-to-End Research Pipeline Foundation

## Purpose

v0.44 introduces a single orchestration boundary for historical research. It runs the v0.43 dataset approval policy first and guarantees that a blocked dataset cannot reach an evaluation callback.

## What is included

- `internal/researchpipeline`: coordinates approval and a caller-supplied evaluator.
- `cmd/tgresearchpipeline`: command-line entry point for the approval/orchestration stage.
- A structured JSON report containing approval evidence, pipeline status, evaluator status, and limitations.
- Tests proving that blocked datasets never invoke the evaluator and approved datasets invoke it exactly once.

## Important scope boundary

This is the first integration slice, not yet a complete historical backtest command. The library exposes an evaluator interface so the existing causal strategy and paper-simulation components can be wired without duplicating their logic. The CLI intentionally does not invent missing intraday inputs or pretend that a daily-only dataset can satisfy the 15:10 strategy's 1-minute observation requirement. When no evaluator is wired, an approved dataset is reported as `APPROVED_EVALUATION_NOT_RUN`.

The next integration increment should implement a concrete evaluator that:

1. Loads verified daily and intraday data for the selected cash-equity universe.
2. Builds completed daily/weekly/monthly history without look-ahead.
3. Creates chronological session configurations and causal availability batches.
4. Wires `stockstrategy` into `papersimulation`.
5. Returns the full paper-simulation report as JSON.

## CLI

```bash
go run ./cmd/tgresearchpipeline \
  --dataset base=output/datasets/v044-base \
  --source base=testdata/stock_backtest_daily_fixture.csv \
  --select base \
  --minimum-daily-bars 200 \
  --output output/research/pipeline-v044.json
```

Optional conflict review log:

```bash
--reviews output/research/conflict-reviews.jsonl
```

The CLI reports approval and stops before evaluation. This is deliberate until the concrete causal evaluator is wired.

## Status meanings

- `BLOCKED_BEFORE_EVALUATION`: approval failed; evaluator was not called.
- `APPROVED_EVALUATION_NOT_RUN`: approval passed, but no evaluator was supplied.
- `EVALUATED_OFFLINE`: an evaluator was supplied and returned valid JSON successfully.

## Safety and evidence

Offline local files only. Cash-equity paper simulation only. No broker connection, credentials, live feed, derivatives, external orders, or real-money execution. Dataset approval is not proof of authoritative prices, complete listing history, lifetime ATH, strategy validity, or profitability. Synthetic diagnostic results must remain labelled synthetic.
