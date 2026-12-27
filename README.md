# Trading Gate

Trading Gate is an offline, synthetic-data-compatible research and paper-simulation project. It provides tools for validating local historical data, recording research evidence, auditing coverage, and running causal paper evaluations.

The repository has no live market-data connection, broker authentication, credentials workflow, or order submission. A passing software acceptance run does not validate a strategy or establish that a dataset is suitable for research.

## Current release: v0.53

The latest project snapshot is in [`v053/`](v053/). v0.53 adds an end-to-end acceptance profile that checks the offline data and evidence workflow, including approval blocking, provenance integrity, coverage, causal event timing, deterministic run identity, consolidated reports, and write-once behavior.

Run the acceptance profile from the v0.53 directory with Go 1.23 or newer:

```bash
cd v053
go run ./cmd/tgacceptance \
  --source testdata/stock_backtest_daily_fixture.csv \
  --coverage-input testdata/complete_intraday_candles.csv \
  --calendar testdata/session_calendar_fixture.json \
  --minimum-daily-bars 200 \
  --output-dir output/acceptance/v053-run-001
```

Use a new output directory for each run; evidence writers refuse to overwrite existing files. The bundled short-history fixture is expected to remain blocked by research approval. A successful acceptance report means the software checks passed, not that the fixture passed approval.

See the [v0.53 acceptance guide](v053/README_V0.53.md) for checks, output files, and limitations. The [v0.52 guide](v053/README_V0.52.md) describes consolidated research reports and analytics.

## Repository layout

- [`v053/`](v053/) — latest cumulative Go project snapshot and command-line tools.
- [`v052/`](v052/) through [`v047/`](v047/) — earlier versioned snapshots.
- Each version directory contains its own `go.mod`, source, fixtures, output area, and version-specific documentation. Run Go commands from inside the version directory you want to use.

The versioned release notes and guides are in each snapshot. Start with [`v053/README.md`](v053/README.md) for the broader command and feature index, or [`v053/README_V0.53.md`](v053/README_V0.53.md) for the latest release details.

## Scope

All workflows are local and offline. Sample and acceptance data are synthetic. Paper-simulation results are descriptive outputs of the simulator and its assumptions; strategy validation remains `NOT_ESTABLISHED`.
