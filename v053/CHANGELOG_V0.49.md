# v0.49

- Added explicit exchange-calendar coverage audit package and CLI.
- Added per-instrument/per-interval coverage reporting for daily, weekly, monthly, and supported intraday intervals.
- Added missing session/bar, duplicate candle, invalid OHLCV, missing identity, and out-of-calendar evidence.
- Audits the full declared calendar window to expose missing leading and trailing history.
- Weekly/monthly reporting is explicitly limited to period presence, not aggregation-equivalence validation.
- Preserved dataset approval as an independent fail-closed gate; no automatic repair or approval promotion.
