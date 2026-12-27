# v0.47

- Added approval-gated multi-session stock strategy evaluator.
- Added chronological session validation and per-session causal audit construction.
- Reused persistent multi-session paper portfolio/strategy engine.
- Added `--session-dates` CLI option while preserving `--session-date`.
- Added multi-session integration tests for approved synthetic historical data.
- Preserved fail-closed dataset approval and integrity re-verification.
- All results remain offline paper simulation; strategy validation remains NOT_ESTABLISHED.
