# v0.46

- Added explicit file-backed stock strategy configuration and a causal paper-evaluation runner to the research pipeline.
- Added deterministic SHA-256 fingerprints for the instrument master, daily/weekly/monthly history, and combined strategy configuration.
- Added portfolio-aware strategy construction so entry/exit decisions consult the actual offline paper position.
- Added strict cash-equity-only target validation and mandatory positive paper risk limits.
- Added CLI flags for provider, symbol set, session window, history inputs, synthetic starting cash, quantity, and risk limits.
- Corrected causal session auditing to isolate the configured session window from the multi-session dataset while retaining the original dataset for provenance and approval.
- Added end-to-end synthetic test covering the approval gate, dataset re-verification, 15:10 decision availability, and next-candle-open paper fill.
- Reports continue to state `validation_status: NOT_ESTABLISHED`; no live trading or external orders are supported.
