# Trading Gate v0.50 — Reproducible Backtest Runs and Result Comparison

## Scope

v0.50 adds immutable run artifacts for completed, approval-gated, offline multi-session cash-equity paper evaluations. It does not initiate a simulation, choose a dataset, bypass research approval, alter source candles, or create broker connectivity.

## New package and commands

- `internal/reproducibility`: canonical run identity, immutable result artifacts, integrity verification, structured comparisons, and descriptive metric deltas.
- `cmd/tgrunrecord`: verifies the exact approved dataset and the four strategy input files against the fingerprints already recorded by a completed multi-session evaluation, then writes a new immutable artifact.
- `cmd/tgruncompare`: verifies two artifacts and writes a comparison report showing which inputs/configuration dimensions differ, whether the result evidence matches, and deltas for available paper-simulation attribution metrics.

## Record a completed multi-session evaluation

First generate a completed report through the existing approval-gated `tgresearchpipeline` command, configuring the stock evaluator with `--session-dates`. The selected dataset must pass its existing research-approval gate. For example, the report may be written to `output/research/pipeline-v050.json`.

Then record that exact evaluation:

```bash
go run ./cmd/tgrunrecord \
  --report output/research/pipeline-v050.json \
  --dataset output/datasets/approved-cash-equity \
  --input instrument_master=testdata/instrument_master.csv \
  --input daily_history=testdata/stock_ath_daily.csv \
  --input weekly_history=testdata/stock_ath_weekly.csv \
  --input monthly_history=testdata/stock_ath_monthly.csv \
  --output output/paper-runs/run-v050-001.json
```

The command accepts only a completed v0.50 `OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION` report with `ValidationStatus=NOT_ESTABLISHED`, session evidence matching the declared dates, and a matching approved dataset decision. It re-verifies dataset integrity and exact dataset ID/SHA-256, checks the four local strategy input fingerprints against the report, then rechecks those inputs immediately before publishing the artifact.

## Compare two runs

```bash
go run ./cmd/tgruncompare \
  --left output/paper-runs/run-v050-001.json \
  --right output/paper-runs/run-v050-002.json \
  --output output/research/comparison-v050-001-002.json
```

Comparison outcomes:

- `REPRODUCIBLE_MATCH`: run identity and canonical result SHA-256 both match.
- `SAME_INPUTS_DIFFERENT_OUTPUT`: identity matches but result evidence differs; investigate determinism, hidden dependencies, or nondeterministic inputs.
- `DIFFERENT_INPUTS_OR_CONFIGURATION`: at least one dataset, strategy/configuration, version, session, mode, or declared input fingerprint differs.

When both evaluation results include the v0.48 multi-session performance-attribution structure, the report also includes left/right summaries and right-minus-left deltas for session count, candidates, orders, fills, completed trades, rejected orders, starting/ending equity, P&L and maximum observed drawdown. Monetary values and deltas are expressed in paise.

## Run identity and integrity model

The deterministic run ID is SHA-256 over canonical JSON containing:

- dataset ID and dataset SHA-256;
- a fingerprint of the portable approval policy, decision, conflict-review, and limitation evidence;
- strategy name and strategy/evaluation configuration fingerprint;
- simulation mode and application code version;
- chronological session dates;
- sorted role-to-SHA-256 fingerprints for the instrument master and daily, weekly and monthly history inputs.

Creation timestamp, local filesystem paths, and result bytes are excluded from run identity. The recorder also clears the machine-specific dataset path from the portable evaluation result; the dataset ID and SHA-256 retain exact dataset identity. Result bytes are canonicalized as JSON and protected by a separate SHA-256 digest. Evidence files are created atomically and existing output paths are never overwritten.

This creates a repeatability check: same declared inputs/configuration should produce the same run ID and result digest. It is not a digital signature. Anyone able to replace an artifact can recompute its hashes; source authenticity still requires independent evidence. Matching results do not prove strategy validity, complete market history, or future outcomes.

## Verification

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

The supplied tests cover stable identity across creation times and input ordering, validation of dates and SHA-256 fingerprints, JSON canonicalization, tamper detection, immutable no-overwrite behavior, and comparisons of reproducible versus changed results.

Offline / synthetic / paper-only. No broker connections, credentials, derivatives, live data, or external orders. Strategy validation remains `NOT_ESTABLISHED`.
