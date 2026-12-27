# Trading Gate v0.51 — Controlled Strategy Configuration Sensitivity

## Scope

v0.51 adds a descriptive robustness layer over the immutable v0.50 run artifacts. It does not launch simulations, tune parameters, select a best configuration, bypass research approval, modify datasets, or connect to a broker.

The first iteration isolates **strategy/evaluation configuration sensitivity** while holding the dataset, approval evidence, strategy identity, simulation mode, application code version, session dates, and declared source-input fingerprints constant. Each variant must have a different strategy/evaluation configuration fingerprint. In the current evaluator, this fingerprint includes evaluation settings such as entry quantity and paper risk limits as well as the strategy's source-input fingerprints.

The configuration fingerprint is intentionally opaque. The report does not claim to recover individual parameter names or values from a hash. Scenario labels supplied by the operator are annotations only; the immutable run artifact remains authoritative.

## New package and command

- `internal/robustness`: validates controlled variations, extracts the already-recorded performance-attribution summaries through the v0.50 comparison API, calculates descriptive metric ranges, seals the report with SHA-256, and writes it without overwriting existing evidence.
- `cmd/tgrobustness`: reads one baseline run artifact and one or more labelled variant artifacts, then creates a controlled sensitivity report.

## Create a report

All run artifacts must already exist and must pass `tgrunrecord` verification. Use the same approved dataset, approval decision/review evidence, strategy, code version, session dates, and four declared strategy input files. Vary only a declared strategy/evaluation configuration value, such as the synthetic entry quantity or paper risk limits.

```bash
go run ./cmd/tgrobustness \
  --baseline output/paper-runs/baseline.json \
  --scenario entry-quantity-1=output/paper-runs/entry-quantity-1.json \
  --scenario entry-quantity-2=output/paper-runs/entry-quantity-2.json \
  --output output/research/robustness-v051.json
```

Scenario labels must be unique and 1–80 characters. At least one variant is required. The command rejects artifacts that differ in dataset identity, approval evidence, strategy name, simulation mode, code version, session dates, or declared input fingerprints. It also rejects repeated run identities and variants whose configuration fingerprint is unchanged from the baseline.

The report includes the baseline, each labelled scenario, run and result fingerprints, per-scenario deltas from baseline, and min/median/max/spread ranges for candidate counts, orders, fills, completed trades, rejected orders, net equity change, realized/unrealized P&L, and maximum observed drawdown.

## Interpretation and limitations

- The output status is always `DESCRIPTIVE_SENSITIVITY_ONLY`.
- No scenario is ranked, selected, or labelled as best.
- A parameter/configuration fingerprint does not expose the parameter's exact value; retain the run-generation command/configuration alongside the artifact.
- v0.51 requires identical session dates. Evaluation-window sensitivity is intentionally deferred because the current v0.50 evaluator also incorporates dates into its combined configuration fingerprint. Separating those dimensions cleanly requires an explicit, versioned strategy-configuration schema.
- Results are descriptive paper-simulation evidence. They do not establish strategy validity, source authenticity, complete market history, or future performance.
- Report SHA-256 detects accidental/local tampering but is not a digital signature or proof of who created the report.

Current short fixtures remain blocked by the existing research-approval threshold. v0.51 does not lower that threshold and cannot produce genuine approved scenario artifacts until eligible historical data is available.

## Verification

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```

Offline / synthetic-compatible / paper-only. No broker connections, credentials, live feeds, derivatives, or external orders. Strategy validation remains `NOT_ESTABLISHED`.
