# v0.35 — Explainable Historical Stock Research

- Added `internal/stockresearch`, which composes the existing ATH and 15:10 decision evaluators into one structured research report.
- Reports daily, weekly and monthly historical highs, bar counts, history start/end, and per-timeframe explanations.
- Explicitly labels ATH scope as `AVAILABLE_HISTORY_ONLY`; lifetime ATH is never inferred from a limited fixture.
- Keeps strict strategy eligibility false because this report alone does not establish listing-to-date provenance or exchange-calendar completeness.
- Separates the 15:10 previous-day-low intraday exit candidate from end-of-day close confirmation.
- Added `cmd/tgstockresearch` for offline JSON report generation from local candle CSVs.
- No broker connection, credential handling, network access, or order placement was added.
