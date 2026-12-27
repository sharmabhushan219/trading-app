# Trading Gate v0.48 — Multi-session Research Evidence and Performance Attribution

## Purpose

v0.48 extends the v0.47 multi-session offline paper simulator with session-level evidence and descriptive performance attribution. It does not change dataset approval requirements, strategy rules, causal availability, or simulated fill policy.

## New evidence

Each `paper_simulation.session_evidence[]` entry records:

- session date, simulation status, and independent audit status;
- causal event and availability-batch counts;
- starting/ending cash and marked equity, including the change during the session;
- change in realized P&L and ending unrealized P&L;
- strategy candidates with their causal availability time, reason, target, and event references;
- orders created during the session, fills occurring during the session, and cash-ledger entries;
- observed order rejections and centralized risk-stop events.

Candidate evidence is explicitly labelled `CANDIDATE_EMITTED`. A candidate is not an accepted order or a fill. Orders and fills are separately recorded and linked by order ID.

## Aggregate attribution

`paper_simulation.performance_attribution` reports session, candidate, order, fill, completed-trade and rejected-order counts, plus starting cash, ending equity, net equity change, realized P&L, unrealized P&L and maximum observed drawdown.

The metric basis is included in the report. Current metrics are descriptive event-batch statistics, not annualized estimates or predictions. The simulator does not yet model every real-world execution cost such as market impact, taxes, brokerage charges or slippage.

## Important limitations

- Research approval remains mandatory and fail-closed.
- The approved dataset identity is re-verified before intraday evaluation.
- Each session is independently audited and causally replayed.
- One simulated strategy and portfolio persist across sessions.
- Orders remain local paper orders filled only at a later eligible candle open.
- `validation_status` remains `NOT_ESTABLISHED`.
- No broker, live feed, credentials, derivatives or external orders are used.

## Verification

From this directory:

```bash
go test -race -count=1 ./...
go vet ./...
go build ./...
```
