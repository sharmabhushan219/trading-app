# Trading Gate v0.47 — Multi-session Causal Research Orchestration

## Scope

v0.47 adds an approval-gated, multi-session research evaluator for the historical cash-equity strategy. It reuses the existing `papersimulation.RunSessionsWithFactory` engine: one strategy instance and one paper portfolio persist across strictly chronological sessions, while each session receives its own causal data audit. The project remains **OFFLINE / SYNTHETIC / PAPER-ONLY**. No broker, live feed, credentials, derivatives, or external orders are supported.

## What changed

- Added `researchpipeline.NewStockMultiSessionEvaluator`.
- The selected dataset must pass the existing research approval gate before the evaluator is invoked. The evaluator then re-verifies dataset integrity and exact dataset identity before reading `candles.csv`.
- Multi-session dates must be non-zero, unique, and strictly chronological in Asia/Kolkata.
- Only configured 1-minute cash-equity candles inside the requested date/window set are passed to the session runner. Missing session data and non-equity instruments fail closed.
- Each session is independently audited through the existing causal simulation engine.
- A single portfolio-aware strategy instance and paper portfolio persist across sessions. Daily risk baselines reset at session boundaries using the latest available marks.
- The report includes session dates, per-session audit results, dataset identity, input hashes, a deterministic strategy-configuration fingerprint, causal availability and fill policies.
- Strategy validation remains `NOT_ESTABLISHED`; multi-session simulation is not evidence of profitability, authoritative prices, complete lifetime history, or lifetime ATH coverage.

## CLI

Use `--session-dates` for a comma-separated chronological list. The single-session `--session-date` remains supported. Do not provide both.

Example command shape:

```bash
go run ./cmd/tgresearchpipeline \
  --dataset research=output/datasets/approved-candidate \
  --source research=/path/to/original-source.csv \
  --select research \
  --minimum-daily-bars 200 \
  --provider fixture \
  --instrument-master testdata/instrument_master.csv \
  --daily-history testdata/stock_ath_daily.csv \
  --weekly-history testdata/stock_ath_weekly.csv \
  --monthly-history testdata/stock_ath_monthly.csv \
  --symbols RELIANCE \
  --session-dates 2026-12-18,2026-12-21 \
  --window-start 15:09 \
  --window-end 15:11 \
  --starting-paper-cash 1000000.00 \
  --entry-quantity 1 \
  --risk-max-order 100000.00 \
  --risk-max-position 100000.00 \
  --risk-max-gross 200000.00 \
  --risk-max-daily-loss 10000.00 \
  --output output/research/pipeline-v047.json
```

The dataset must independently pass the configured approval policy and contain the selected sessions' intraday candles. Bundled short fixtures do not meet the default 200-daily-bar minimum. The command refuses to overwrite an existing report.

## Verification

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Integration tests create a temporary synthetic dataset with 200 daily rows and two intraday sessions. They verify approval, dataset re-verification, per-session audits, chronological date enforcement, and multi-session report generation. Existing `papersimulation` tests separately verify that strategy state and the paper portfolio persist across sessions and that fills occur on later eligible candle opens.
