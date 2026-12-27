# v0.58 — Historical Data Quality Certification

- Added `internal/datacertification` to combine immutable-dataset integrity, source-byte comparison, instrument-level history depth, interval coverage and explicit limitations.
- Added `cmd/tgdatacertify` with a 200-daily-bar default diagnostic threshold and immutable no-overwrite JSON output.
- Added dashboard APIs `GET /api/quality/catalog` and `POST /api/quality/certify`.
- Added the dashboard **Data quality** screen with dataset/calendar selection and instrument/interval report tables.
- Added explicit zero-volume review flags and corporate-action/adjusted-price status `NOT_ASSESSED` / `UNKNOWN`.
- Kept the research approval gate independent; quality reports never grant research eligibility or alter the 200-bar approval default.
- Added package, API, UI contract and tamper/no-overwrite tests.
