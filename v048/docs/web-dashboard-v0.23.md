# Trading Gate v0.23 — local dashboard and stock screener

## Run

From the project root:

```bash
go run ./cmd/tgweb
```

Open `http://127.0.0.1:8090`. The Go server embeds the compiled React + TypeScript bundle and serves the API on loopback. No Node.js process is required at runtime.

## Historical screener

`POST /api/stock-screener` accepts:

```json
{
  "snapshot_dataset": "stock_scan_snapshots.csv",
  "daily_dataset": "stock_ath_daily.csv",
  "weekly_dataset": "stock_ath_weekly.csv",
  "monthly_dataset": "stock_ath_monthly.csv"
}
```

The snapshot CSV must contain these columns:

```csv
provider,exchange,segment,instrument,observed_at,current_price,previous_day_high,previous_day_low,position_open
```

Each row is evaluated independently. A shared daily/weekly/monthly history file may contain multiple instruments; the server filters the requested symbol from each file before evaluation. The instrument must resolve in the local master as a cash equity. Flat portfolios require completed daily, weekly and monthly histories; existing positions use the configured previous-day-low exit check. The evaluator enforces the 15:10:00–15:10:59 Asia/Kolkata decision window. Row-level validation failures are reported without suppressing other rows.

The endpoint returns row actions/reasons and totals for scanned rows, entry candidates, exit candidates and rejected rows. Candidates are informational diagnostics only. The screener does not create orders, feed the paper portfolio, or connect to any broker.

## Causality and data requirements

The caller must supply a price snapshot that was genuinely observable during the configured decision minute and previous-day levels from the correct prior trading session. This endpoint does not infer a 15:10 price from a candle close, because that could introduce look-ahead bias. The sample snapshot and ATH files contain three synthetic fixtures (RELIANCE, INFY and TCS) to exercise both passing and failing decisions; they are not market data.

## TypeScript build

The source is in `frontend/src/main.tsx`; the Go server embeds `internal/webapp/web/app.js`.

```bash
cd frontend
tsc -p tsconfig.json
```

The dashboard runtime is embedded, so running the Go server does not require npm or a separate frontend development server.
