# In-app help and feature availability — v0.56

The dashboard Help & guide screen is the first place to look for quick-start steps, field explanations, metric definitions and troubleshooting.

## Dashboard functionality

- **Overview:** connection state, recognised dataset count and local cash-equity instrument inventory. These counts do not certify historical coverage or approval.
- **Paper simulation:** causal historical replay using the close-momentum demonstration strategy; outputs simulated orders, fills, positions and descriptive analytics.
- **Stock decision:** one 15:10 IST snapshot evaluated against existing stock rules. Diagnostic only; no order is created.
- **Stock screener:** supplied historical snapshots evaluated as a batch. Diagnostic only; no order is created.
- **Stock backtest:** actual configured multi-session cash-equity stock rules; creates internal simulated paper orders and later eligible-candle fills.
- **Help & guide:** user documentation, field glossary, feature availability and troubleshooting.

## CLI-only workflows

Data ingestion, dataset audit, provenance and registry, conflict investigation/review, coverage audit, research readiness and approval, research pipeline, multi-session reporting, run recording/comparison, robustness analysis, consolidated research reporting and offline acceptance remain command-line operations. Refer to each command's `--help` output and the matching versioned README/documentation file.

## Not available

There is no manual Buy/Sell ticket, broker connection, broker credentials management, live market data, live order execution or derivatives order workflow. Paper orders remain internal simulation records.

## Interpreting results

- A candidate is not an order.
- An order is not necessarily a fill.
- A fill is a simulated execution record, not a broker execution.
- Ending equity includes cash and marked open positions.
- Realised P&L concerns closed positions; unrealised P&L concerns open positions.
- Drawdown is an observed decline from an earlier equity peak over the reported window.
- Data coverage and research approval are independent. A file may be readable while incomplete or blocked.
- Fees, taxes, market impact and slippage are not fully modelled in the current dashboard workflows.
