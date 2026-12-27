# Changelog v0.54

## Technical audit and integrity hardening

### Added
- Technical audit report covering architecture, test coverage, local dashboard boundaries, dependencies, and deferred engineering work.
- Strict single-value JSON request decoding for dashboard API endpoints.
- Same-local-origin validation for browser POST requests to `/api/*`.
- Regression tests for request parsing and origin validation.
- Regression tests for report immutability and file permissions.

### Changed
- `SaveReportAt` and `SaveMultiSessionReportAt` now refuse to replace an existing report.
- Newly created paper-simulation report files use owner-only permissions (`0600`); newly created report directories use owner-only permissions (`0700`).
- Automatic report filenames use nanosecond-resolution timestamps to reduce collisions during rapid consecutive runs.
- The top-level README now describes the current application boundary accurately: simulated paper orders exist internally, but real broker orders do not.

### Explicitly not added
- No broker, live feed, credential, derivative, or real-money order support.
- No React framework upgrade; the existing legacy runtime is recorded as deferred work pending a compatibility and browser-test plan.
- No loosening of historical dataset approval or coverage requirements.
