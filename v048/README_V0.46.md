# Trading Gate v0.46 — Explicit Stock Strategy Configuration and Causal Runner

## Scope

v0.46 connects the approved historical dataset pipeline to the existing 15:10 IST cash-equity stock strategy and offline paper simulator. It is strictly **OFFLINE / SYNTHETIC / PAPER-ONLY**. There is no broker connection, credential handling, live market feed, derivatives support, or external order submission.

## What changed

- `researchpipeline.NewStockPaperEvaluator` loads an explicit local instrument master and completed daily, weekly, and monthly history files.
- Only configured cash-equity symbols are accepted. Index and non-equity targets are rejected.
- All four strategy-input files are SHA-256 fingerprinted. Their hashes and the strategy configuration are combined into a deterministic configuration fingerprint in the evaluation report.
- The evaluator still runs only after the selected dataset passes the v0.43+ approval gate. `NewPaperEvaluator` re-verifies the approved dataset identity and integrity immediately before loading its canonical candles.
- `papersimulation.Config.StrategyFactory` creates the stock strategy after the paper portfolio exists. This lets the strategy consult the actual simulated portfolio position when deciding whether the 15:10 snapshot is an entry or exit candidate.
- Causal replay exposes each 1-minute candle only after its one-minute interval has completed. Simulated fills remain at the next eligible candle open, never the signal candle.
- The causal session audit now filters the approved multi-session dataset to the explicitly configured session window before auditing and replay. Historical daily rows remain available to the approval gate and immutable dataset; they are not incorrectly treated as out-of-session candles.
- Evaluation output explicitly reports `validation_status: NOT_ESTABLISHED`. A completed simulation is not evidence of lifetime ATH coverage, strategy validity, or profitability.

## CLI configuration

The existing `cmd/tgresearchpipeline` command accepts the original approval flags plus the following flags to enable the stock runner:

- `--provider`
- `--instrument-master`
- `--daily-history`
- `--weekly-history`
- `--monthly-history`
- `--symbols` (comma-separated cash-equity symbols)
- `--session-date` (`YYYY-MM-DD`)
- `--window-start` and `--window-end` (`HH:MM`, candle-start window; end is exclusive)
- `--starting-paper-cash`
- `--entry-quantity`
- `--risk-max-order`, `--risk-max-position`, `--risk-max-gross`, `--risk-max-daily-loss`

All strategy configuration flags (provider, master, all three history files, symbols, and session date) must be supplied together. The risk limits must all be positive. Money values are rupees and are converted to integer paise internally.

Example using the synthetic fixtures (the selected dataset itself must independently pass its configured daily-history approval threshold and contain the configured session's 1-minute candles):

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
  --session-date 2026-12-18 \
  --window-start 15:09 \
  --window-end 15:11 \
  --starting-paper-cash 1000000.00 \
  --entry-quantity 1 \
  --risk-max-order 100000.00 \
  --risk-max-position 100000.00 \
  --risk-max-gross 200000.00 \
  --risk-max-daily-loss 10000.00 \
  --output output/research/pipeline-v046.json
```

The example is a command shape, not a claim that the bundled short fixtures meet the 200-daily-bar approval threshold. The command refuses to overwrite an existing report path.

## Verification

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

The end-to-end test creates a temporary synthetic dataset with 200 daily rows and a two-minute session window. It verifies approval, dataset re-verification, causal strategy evaluation, and a simulated fill at the next candle open. This test validates the software path only; strategy validation remains unestablished.
