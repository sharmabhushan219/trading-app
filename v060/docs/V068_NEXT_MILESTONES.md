# Planned milestones after v0.68

This is a short, gated roadmap. A later milestone starts only after its entry evidence exists. Do not reopen completed milestones merely to create more version numbers.

## v0.69 — Historical evidence completion

**Goal:** turn the existing dataset registry/readiness/provenance features into one genuinely evidenced historical research dataset path.

- Inventory currently available historical datasets and their exact instrument/interval/date coverage.
- Identify gaps using existing readiness and coverage tools; do not build another registry or readiness engine.
- Validate source authenticity, duplicate/conflict status, timestamp/session correctness, corporate-action adjustments where applicable, and volume semantics.
- Record one approved dataset only if it satisfies the existing gates; otherwise preserve BLOCKED/EXPLORATORY status and document the missing evidence.
- No invented candles, fabricated provenance or lowered thresholds.

**Exit condition:** a real, sufficiently covered dataset is approved, or a precise data-acquisition/coverage blocker is documented. A blocker is an honest outcome, not permission to weaken controls.

## v0.70 — End-to-end research evidence run

**Goal:** exercise the existing research pipeline using an approved dataset.

- Run the already implemented causal research/backtest workflow.
- Capture deterministic configuration, dataset and artifact hashes.
- Use the existing run-binding and traceability functions.
- Compare expected vs actual decisions and verify no look-ahead leakage.
- Avoid building a second backtest engine or another provenance subsystem.

**Exit condition:** one completed, reproducible, approval-gated run has a verified source-to-result trace, or a clearly identified blocker remains.

## v0.71 — Strategy-specific historical validation

**Goal:** validate the already specified stock and NIFTY options rules against eligible data, without changing the rules to improve results after seeing them.

- Start with the stock ATH/breakout rules if eligible daily/weekly/monthly data is available.
- Assess NIFTY options only if genuine historical index and option candles/premium data are available with the required expiry mapping and timestamps.
- Evaluate fees, taxes, slippage, corporate actions, survivorship and execution assumptions as relevant.
- Use out-of-sample and robustness evidence; keep results exploratory if data is inadequate.

**Exit condition:** publish evidence-backed validation status for each strategy independently. No profitability claim from synthetic fixtures or inadequate samples.

## v0.72 — Operational polish only where acceptance finds defects

**Goal:** fix measured usability, frontend, diagnostics or performance gaps discovered in v0.68–v0.71. No speculative rewrite.

**Exit condition:** each change maps to a documented defect and has a regression test.
