# Trading Gate v0.45 — Causal Research Execution Integration

## Scope

v0.45 adds a concrete adapter from the fail-closed research pipeline to the existing offline causal paper simulator. It does not enable live data, broker connectivity, credential handling, derivatives, external orders, or real-money execution.

## What changed

- `researchpipeline.NewPaperEvaluator` adapts an approved `DatasetDecision` into the existing `papersimulation.Run` flow.
- The adapter refuses non-approved decisions.
- Immediately before loading candles, it re-verifies the dataset and checks that both the dataset ID and SHA-256 still match the approval decision. This closes the approval-to-evaluation time-of-check/time-of-use gap for changed dataset bytes.
- It reads only the canonical `candles.csv` from the approved dataset and rejects parsing issues, duplicates, or empty data.
- A caller-supplied `PaperConfigFactory` wires the existing stock strategy, immutable instrument master, exchange-session audit window, causal availability resolver, and paper-portfolio limits.
- The adapter overwrites the simulation candles and source report with the verified dataset content, and attaches the verified dataset provenance to the output report.
- Evaluation output is serialized as JSON and returned through the existing pipeline report.

## Integration API

```go
evaluator, err := researchpipeline.NewPaperEvaluator(
    func(decision researchapproval.DatasetDecision,
        candles []marketdata.Candle,
        source marketdata.Report,
    ) (papersimulation.Config, error) {
        // Construct the existing stock strategy from completed-period history.
        // Return papersimulation.Config with Strategy, Simulation.Master,
        // Simulation.Provider, Simulation.Audit, Resolver, Portfolio,
        // and EntryQuantity configured.
    },
)
```

Pass the returned evaluator to `researchpipeline.Config.Evaluator`. The evaluator factory is reached only after `researchapproval.Build` approves the exact selected candidate. The factory must configure the existing session audit correctly; the simulation engine performs its own dataset audit before causal replay.

## Important distinction

The current `tgresearchpipeline` CLI remains approval-only because it has no safe way to infer a stock strategy's completed daily/weekly/monthly history, selected equity universe, exchange-session audit window, portfolio constraints, or strategy configuration. Those inputs must be explicit in application integration code. The CLI therefore does not claim that strategy evaluation ran.

The supplied short fixture remains blocked by the configured minimum-history gate. Do not lower the threshold merely to force a run. Tests use synthetic temporary files only to verify fail-closed behaviour and dataset identity checks.

## Validation

Run:

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```
