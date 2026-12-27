# v0.37

- Added `internal/stockquality` for per-instrument daily-history depth, calendar-session, provenance, lifetime-ATH, and eligibility assessments.
- Added `cmd/tgstockquality` for local CSV/calendar/provenance inputs and consolidated JSON output.
- Caller-declared provenance is explicitly unverified; lifetime ATH is never promoted to verified by declarations alone.
- Calendar completeness is scoped to the supplied calendar's declared coverage and explicitly retains the calendar-authenticity limitation.
- Added tests for missing sessions, unassessed calendars, insufficient history, and conservative eligibility.
- Preserved the offline-only boundary; no broker connectivity, credential handling, or order functionality added.
