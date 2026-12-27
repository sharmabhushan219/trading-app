type AnyMap = Record<string, any>;

type SimulationForm = {
  dataset: string; provider: string; symbol: string; interval: string; date: string;
  from: string; to: string; cash: string; quantity: string;
  max_order_value: string; max_position_value: string; max_gross_exposure: string; max_daily_loss: string;
};

type DecisionForm = {
  provider: string; exchange: string; segment: string; instrument: string; observed_at: string; current_price: string;
  previous_day_high: string; previous_day_low: string; position_open: boolean;
  daily_dataset: string; weekly_dataset: string; monthly_dataset: string;
};

type AppState = {
  config: AnyMap | null;
  activeTab: string;
  connected: boolean;
  configLoading: boolean;
  busy: boolean;
  error: string;
  success: string;
  simulationForm: SimulationForm;
  decisionForm: DecisionForm;
  simulationReport: AnyMap | null;
  decisionResult: AnyMap | null;
  screenerResult: AnyMap | null;
  screenerDataset: string;
  backtestDataset: string;
  backtestProvider: string;
  backtestDailyDataset: string;
  backtestWeeklyDataset: string;
  backtestMonthlyDataset: string;
  backtestDates: string;
  backtestCash: string;
  backtestQuantity: string;
  backtestMaxOrder: string;
  backtestMaxPosition: string;
  backtestMaxGross: string;
  backtestMaxDailyLoss: string;
  backtestReport: AnyMap | null;
}

const initialSimulation: SimulationForm = {
  dataset: "paper_equity_fixture.csv", provider: "fixture", symbol: "RELIANCE", interval: "1m",
  date: "2026-12-18", from: "09:15", to: "09:20", cash: "100000", quantity: "1",
  max_order_value: "0", max_position_value: "0", max_gross_exposure: "0", max_daily_loss: "0"
};
const initialDecision: DecisionForm = {
  provider: "fixture", exchange: "NSE", segment: "NSE-EQ", instrument: "RELIANCE", observed_at: "2026-12-18T15:10:05+05:30", current_price: "106",
  previous_day_high: "105", previous_day_low: "99", position_open: false,
  daily_dataset: "stock_ath_daily.csv", weekly_dataset: "stock_ath_weekly.csv", monthly_dataset: "stock_ath_monthly.csv"
};

function money(paise: any): string {
  return new Intl.NumberFormat("en-IN", { style: "currency", currency: "INR", maximumFractionDigits: 2 }).format(Number(paise || 0) / 100);
}
function time(value: string): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat("en-IN", { dateStyle: "medium", timeStyle: "medium", timeZone: "Asia/Kolkata" }).format(date);
}
function safe(value: any): string { return value == null || value === "" ? "—" : String(value); }

// Parse API bodies once and convert invalid/non-JSON responses into a useful
// message. This is especially helpful when a server or reverse proxy returns
// an HTML error page rather than the dashboard's normal JSON error shape.
async function readAPIResponse(response: Response, operation: string): Promise<AnyMap> {
  const body = await response.text();
  let data: AnyMap = {};
  if (body.trim() !== "") {
    try { data = JSON.parse(body); }
    catch (_error) { throw new Error(`${operation}: server returned an unreadable response (HTTP ${response.status}).`); }
  }
  if (!response.ok) {
    const serverMessage = data && typeof data.error === "string" ? data.error.trim() : "";
    throw new Error(serverMessage || `${operation} (HTTP ${response.status}).`);
  }
  if (body.trim() === "") throw new Error(`${operation}: server returned an empty response.`);
  return data;
}

class App extends React.Component<{}, AppState> {
  constructor(props: {}) {
    super(props);
    this.state = {
      config: null, activeTab: "overview", connected: false, configLoading: true, busy: false, error: "", success: "",
      simulationForm: initialSimulation, decisionForm: initialDecision,
      simulationReport: null, decisionResult: null, screenerResult: null, screenerDataset: "stock_scan_snapshots.csv", backtestDataset: "stock_strategy_multi_session_fixture.csv", backtestProvider: "fixture",
      backtestDailyDataset: "stock_backtest_daily_fixture.csv", backtestWeeklyDataset: "stock_backtest_weekly_fixture.csv", backtestMonthlyDataset: "stock_backtest_monthly_fixture.csv",
      backtestDates: "2026-12-18, 2026-12-21", backtestCash: "100000", backtestQuantity: "1", backtestMaxOrder: "0", backtestMaxPosition: "0", backtestMaxGross: "0", backtestMaxDailyLoss: "0", backtestReport: null
    };
  }

  componentDidMount(): void {
    fetch("/api/config").then(response => readAPIResponse(response, "Loading dashboard configuration failed")).then(config => {
      const d = config.defaults || {};
      const sd = config.stock_decision_defaults || {};
      this.setState({
        config, connected: true, configLoading: false, error: "",
        simulationForm: {
          dataset: d.dataset || initialSimulation.dataset, provider: d.provider || "fixture", symbol: d.symbol || "RELIANCE",
          interval: d.interval || "1m", date: d.date || "2026-12-18", from: d.from || "09:15", to: d.to || "09:20",
          cash: d.cash || "100000", quantity: String(d.quantity || 1),
          max_order_value: d.max_order_value || "0", max_position_value: d.max_position_value || "0",
          max_gross_exposure: d.max_gross_exposure || "0", max_daily_loss: d.max_daily_loss || "0"
        },
        decisionForm: {
          provider: sd.provider || "fixture", exchange: sd.exchange || "NSE", segment: sd.segment || "NSE-EQ", instrument: sd.instrument || "RELIANCE", observed_at: sd.observed_at || initialDecision.observed_at,
          current_price: String(sd.current_price || 106), previous_day_high: String(sd.previous_day_high || 105),
          previous_day_low: String(sd.previous_day_low || 99), position_open: false,
          daily_dataset: sd.daily_dataset || initialDecision.daily_dataset,
          weekly_dataset: sd.weekly_dataset || initialDecision.weekly_dataset,
          monthly_dataset: sd.monthly_dataset || initialDecision.monthly_dataset
        }
      });
    }).catch(error => this.setState({ connected: false, configLoading: false, error: error.message || "Local Go engine unavailable." }));
  }

  updateSimulation = (event: any): void => {
    const { name, value } = event.target;
    this.setState(previous => ({ simulationForm: { ...previous.simulationForm, [name]: value } }));
  };
  updateDecision = (event: any): void => {
    const { name, value, type, checked } = event.target;
    this.setState(previous => ({ decisionForm: { ...previous.decisionForm, [name]: type === "checkbox" ? checked : value } }));
  };
  updateDecisionInstrument = (event: any): void => {
    const [provider, exchange, segment, instrument] = String(event.target.value).split("|");
    this.setState(previous => ({ decisionForm: { ...previous.decisionForm, provider, exchange, segment, instrument } }));
  };

  runSimulation = async (event: React.FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    this.setState({ busy: true, error: "", success: "", simulationReport: null });
    try {
      const form = this.state.simulationForm;
      const response = await fetch("/api/simulate", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...form, quantity: Number(form.quantity) })
      });
      const data = await readAPIResponse(response, "Paper simulation failed");
      if (!data.report || !data.report.pipeline) throw new Error("Paper simulation returned an incomplete report.");
      this.setState({ simulationReport: data.report, success: "Paper simulation completed. Review the audit, simulated orders and fills below." });
    } catch (error: any) { this.setState({ error: error.message || "Paper simulation failed" }); }
    finally { this.setState({ busy: false }); }
  };

  runDecision = async (event: React.FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    this.setState({ busy: true, error: "", success: "", decisionResult: null });
    try {
      const form = this.state.decisionForm;
      const payload = {
        ...form, current_price: Number(form.current_price), previous_day_high: Number(form.previous_day_high),
        previous_day_low: Number(form.previous_day_low)
      };
      const response = await fetch("/api/stock-decision", {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload)
      });
      const data = await readAPIResponse(response, "Stock decision evaluation failed");
      if (!data.decision) throw new Error("Stock decision response did not contain a decision.");
      this.setState({ decisionResult: data, success: "Stock decision evaluation completed. This is a diagnostic result, not an order." });
    } catch (error: any) { this.setState({ error: error.message || "Stock decision evaluation failed" }); }
    finally { this.setState({ busy: false }); }
  };

  runScreener = async (): Promise<void> => {
    this.setState({ busy: true, error: "", success: "", screenerResult: null });
    try {
      const response = await fetch("/api/stock-screener", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ snapshot_dataset: this.state.screenerDataset, daily_dataset: "stock_ath_daily.csv", weekly_dataset: "stock_ath_weekly.csv", monthly_dataset: "stock_ath_monthly.csv" }) });
      const data = await readAPIResponse(response, "Stock screener failed");
      this.setState({ screenerResult: data, success: `Historical screener completed: ${data.scanned || 0} snapshots evaluated. No orders were generated.` });
    } catch (error: any) { this.setState({ error: error.message || "Stock screener failed" }); }
    finally { this.setState({ busy: false }); }
  };

  runStockBacktest = async (event: React.FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    this.setState({ busy: true, error: "", success: "", backtestReport: null });
    try {
      const dates = this.state.backtestDates.split(/[\s,;]+/).map(v => v.trim()).filter(Boolean);
      const response = await fetch("/api/stock-backtest", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({
        dataset: this.state.backtestDataset, provider: this.state.backtestProvider, dates,
        daily_dataset: this.state.backtestDailyDataset, weekly_dataset: this.state.backtestWeeklyDataset, monthly_dataset: this.state.backtestMonthlyDataset,
        from: "09:15", to: "15:30", cash: this.state.backtestCash, quantity: Number(this.state.backtestQuantity),
        max_order_value: this.state.backtestMaxOrder, max_position_value: this.state.backtestMaxPosition, max_gross_exposure: this.state.backtestMaxGross, max_daily_loss: this.state.backtestMaxDailyLoss
      }) });
      const data = await readAPIResponse(response, "Stock strategy backtest failed");
      if (!data.report) throw new Error("Stock strategy backtest returned no report.");
      this.setState({ backtestReport: data.report, success: "Stock strategy backtest completed. Review the session, portfolio, order and fill evidence below." });
    } catch (error: any) { this.setState({ error: error.message || "Stock strategy backtest failed" }); }
    finally { this.setState({ busy: false }); }
  };

  renderStockBacktest(): any {
    const report = this.state.backtestReport;
    const cfg = this.state.config;
    const portfolio = report?.portfolio || {};
    const analytics = report?.analytics || {};
    return <div className="section-content">
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">CAUSAL HISTORICAL STRATEGY</div><h2>Stock rules backtest</h2></div><span className="step-pill">PAPER ONLY</span></div>
          <form onSubmit={this.runStockBacktest}>
            <div className="field"><label htmlFor="backtestDataset">Multi-day 1-minute cash-equity CSV</label><select id="backtestDataset" value={this.state.backtestDataset} onChange={e => this.setState({ backtestDataset: e.target.value })}><option value="">Select a historical dataset</option>{(cfg?.intraday_datasets || cfg?.datasets || []).map((f: string) => <option key={f} value={f}>{f}</option>)}</select></div>
            <div className="field-row"><div className="field"><label htmlFor="backtestProvider">Instrument-master provider</label><input id="backtestProvider" value={this.state.backtestProvider} onChange={e => this.setState({ backtestProvider: e.target.value })} /></div><div className="field"><label htmlFor="backtestCash">Starting cash (₹)</label><input id="backtestCash" type="number" min="0.01" step="0.01" value={this.state.backtestCash} onChange={e => this.setState({ backtestCash: e.target.value })} /></div></div>
            <div className="field"><label htmlFor="backtestDates">Session dates (YYYY-MM-DD, comma or newline separated)</label><textarea id="backtestDates" rows={3} value={this.state.backtestDates} onChange={e => this.setState({ backtestDates: e.target.value })} placeholder="2026-12-18, 2026-12-21" /></div>
            <div className="field-row"><div className="field"><label htmlFor="backtestDaily">Daily history CSV</label><select id="backtestDaily" value={this.state.backtestDailyDataset} onChange={e => this.setState({ backtestDailyDataset: e.target.value })}>{(cfg?.datasets || []).map((f: string) => <option key={f} value={f}>{f}</option>)}</select></div><div className="field"><label htmlFor="backtestWeekly">Weekly history CSV</label><select id="backtestWeekly" value={this.state.backtestWeeklyDataset} onChange={e => this.setState({ backtestWeeklyDataset: e.target.value })}>{(cfg?.datasets || []).map((f: string) => <option key={f} value={f}>{f}</option>)}</select></div></div>
            <div className="field"><label htmlFor="backtestMonthly">Monthly history CSV</label><select id="backtestMonthly" value={this.state.backtestMonthlyDataset} onChange={e => this.setState({ backtestMonthlyDataset: e.target.value })}>{(cfg?.datasets || []).map((f: string) => <option key={f} value={f}>{f}</option>)}</select></div>
            <div className="field"><label htmlFor="backtestQuantity">Entry quantity (shares per stock)</label><input id="backtestQuantity" type="number" min="1" step="1" value={this.state.backtestQuantity} onChange={e => this.setState({ backtestQuantity: e.target.value })} /></div>
            <details className="advanced"><summary>Simulated risk limits <span>Optional</span></summary>
              <div className="field-row"><div className="field"><label htmlFor="backtestMaxOrder">Maximum order value (₹)</label><input id="backtestMaxOrder" type="number" min="0" step="0.01" value={this.state.backtestMaxOrder} onChange={e => this.setState({ backtestMaxOrder: e.target.value })} /></div><div className="field"><label htmlFor="backtestMaxPosition">Maximum position value (₹)</label><input id="backtestMaxPosition" type="number" min="0" step="0.01" value={this.state.backtestMaxPosition} onChange={e => this.setState({ backtestMaxPosition: e.target.value })} /></div></div>
              <div className="field-row"><div className="field"><label htmlFor="backtestMaxGross">Maximum gross exposure (₹)</label><input id="backtestMaxGross" type="number" min="0" step="0.01" value={this.state.backtestMaxGross} onChange={e => this.setState({ backtestMaxGross: e.target.value })} /></div><div className="field"><label htmlFor="backtestMaxDailyLoss">Maximum daily loss (₹)</label><input id="backtestMaxDailyLoss" type="number" min="0" step="0.01" value={this.state.backtestMaxDailyLoss} onChange={e => this.setState({ backtestMaxDailyLoss: e.target.value })} /></div></div>
              <small>Zero disables a limit. Daily loss is measured from the marked equity at the start of each selected session.</small>
            </details>
            <div className="strategy-note"><span className="strategy-glyph">⌖</span><div><b>Actual stock rules, not the momentum demo</b><p>At 15:10 IST, evaluate the completed 15:09–15:10 candle against completed prior daily, weekly and monthly highs. Exit an existing position below the prior trading day's low.</p></div></div>
            <button className="run-button" type="submit" disabled={this.state.busy || !this.state.backtestDataset || !this.state.backtestDates.trim()}>{this.state.busy ? "Auditing and replaying sessions…" : "Run stock strategy backtest"}</button>
            <p className="form-footnote">Requires complete 1-minute session data for each selected date, plus completed daily/weekly/monthly history. Audit window: 09:15–15:30 IST. Fees and slippage are not modelled.</p>
          </form>
        </section>
        <section className="panel process-panel"><div className="panel-heading"><div><div className="eyebrow">CAUSAL RULE CONTRACT</div><h2>How decisions are timed</h2></div></div>
          {["Replay the 15:09 candle until it completes at 15:10", "Evaluate ATH only from completed prior daily, weekly and monthly periods", "Use the previous completed daily bar for breakout and exit thresholds", "Queue a long-only cash-equity paper order", "Fill only at a later eligible candle open", "Carry cash, positions and risk state into the next session"].map((label, i) => <div className="pipeline-step" key={label}><div className="step-number">{i + 1}</div><div><b>{label}</b><p>{i === 0 ? "No unfinished 15:10 candle or future price is visible to the strategy." : "Validated by the Go causal replay and paper portfolio packages."}</p></div></div>)}
          <div className="guardrail"><span>✓</span><div><b>Daily risk baseline</b><p>Configured daily-loss limit resets to marked portfolio equity at each new session.</p></div></div>
        </section>
      </div>
      {report && <section className="results-section"><div className="section-head"><div><div className="eyebrow">MULTI-SESSION RESULT</div><h2>Stock strategy report</h2></div><span className={`result-badge ${report.status === "COMPLETED" ? "pass" : "fail"}`}>{safe(report.status)}</span></div>
        <div className="result-metrics">
          <article className="result-card"><span>Ending equity</span><strong>{money(report.ending_equity_paise)}</strong><small>Cash plus marked positions</small></article>
          <article className="result-card"><span>Cash</span><strong>{money(portfolio.cash_paise)}</strong><small>Shared portfolio balance</small></article>
          <article className="result-card"><span>Realised P&amp;L</span><strong>{money(portfolio.realised_pnl_paise)}</strong><small>Closed positions</small></article>
          <article className="result-card"><span>Completed trades</span><strong>{safe(analytics.trade_count)}</strong><small>Sell fills</small></article>
        </div>
        <div className="result-metrics"><article className="result-card"><span>Total return</span><strong>{safe(analytics.total_return_percent)}%</strong></article><article className="result-card"><span>Maximum drawdown</span><strong>{safe(analytics.max_drawdown_percent)}%</strong></article><article className="result-card"><span>Open positions</span><strong>{safe(report.open_positions)}</strong></article><article className="result-card"><span>Sessions audited</span><strong>{(report.sessions || []).length}</strong></article></div>
        <div className="panel table-panel"><div className="panel-heading"><div><div className="eyebrow">SESSION AUDITS</div><h3>Per-session status</h3></div></div><div className="table-wrap"><table><thead><tr><th>Session</th><th>Audit</th><th>Replay status</th><th>Events</th></tr></thead><tbody>{(report.sessions || []).map((session: AnyMap, i: number) => <tr key={i}><td>{session.audit?.session_date || `Session ${i + 1}`}</td><td>{session.audit?.status}</td><td>{session.status}</td><td>{session.causal_replay?.event_count ?? "—"}</td></tr>)}</tbody></table></div></div>
        <div className="panel table-panel"><div className="panel-heading"><div><div className="eyebrow">SIMULATED EXECUTION</div><h3>Fills · {(portfolio.fills || []).length}</h3></div></div><div className="table-wrap"><table><thead><tr><th>Symbol</th><th>Side</th><th>Quantity</th><th>Fill price</th><th>Time (IST)</th></tr></thead><tbody>{(portfolio.fills || []).length ? (portfolio.fills || []).map((fill: AnyMap) => <tr key={fill.order_id}><td>{fill.instrument?.trading_symbol}</td><td>{fill.side}</td><td>{fill.quantity}</td><td>{money(fill.price_paise)}</td><td>{time(fill.timestamp)}</td></tr>) : <tr><td colSpan={5} className="empty-row">No simulated fills.</td></tr>}</tbody></table></div></div>
        <div className="panel raw-panel"><details><summary>View complete multi-session JSON report</summary><pre>{JSON.stringify(report, null, 2)}</pre></details></div>
        <p className="form-footnote">{report.status === "COMPLETED" ? "Simulation completed. This is historical paper research, not a prediction or guarantee." : "The run did not complete; inspect per-session audit findings and error details before interpreting results."}</p>
      </section>}
    </div>;
  }

  renderScreener(): any {
    const result = this.state.screenerResult;
    const datasets = this.state.config?.stock_snapshot_datasets || [];
    return <div className="section-content">
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">BATCH STOCK EVALUATION</div><h2>Historical stock screener</h2></div><span className="step-pill">OFFLINE</span></div>
          <div className="field"><label htmlFor="scanDataset">Decision snapshot CSV</label><select id="scanDataset" value={this.state.screenerDataset} onChange={e => this.setState({ screenerDataset: e.target.value })}>{datasets.map((f: string) => <option key={f}>{f}</option>)}</select></div>
          <div className="strategy-note"><span className="strategy-glyph">⌕</span><div><b>One row per stock snapshot</b><p>Each row must include instrument identity, 15:10 IST timestamp, observed price, previous-day high/low and whether a paper position is open.</p></div></div>
          <button className="run-button" disabled={this.state.busy} onClick={this.runScreener}>{this.state.busy ? "Scanning supplied snapshots…" : "Run historical screener"}</button>
          <p className="form-footnote">Uses the existing Go stockdecision and ATH evaluators. Missing or invalid history is reported per row. No orders are generated.</p>
        </section>
        <section className="panel process-panel"><div className="panel-heading"><div><div className="eyebrow">SCREENING RULES</div><h2>Existing decision logic</h2></div></div>
          <div className="pipeline-step"><div className="step-number">1</div><div><b>Cash-equity identity</b><p>Every snapshot is resolved against the local instrument master; derivatives are rejected.</p></div></div>
          <div className="pipeline-step"><div className="step-number">2</div><div><b>Completed-period ATH</b><p>Daily, weekly and monthly histories must be completed before the snapshot.</p></div></div>
          <div className="pipeline-step"><div className="step-number">3</div><div><b>15:10 decision</b><p>Entry candidate requires all ATH checks and price strictly above previous-day high. Open positions use the previous-day-low exit rule.</p></div></div>
        </section>
      </div>
      {result && <section className="panel decision-result"><div className="panel-heading"><div><div className="eyebrow">SCREENER RESULTS</div><h2>{result.scanned} snapshots evaluated</h2></div><span className="result-badge pass">COMPLETED</span></div>
        <div className="decision-summary"><div><span>Entry candidates</span><b>{result.entry_candidates}</b></div><div><span>Exit candidates</span><b>{result.exit_candidates}</b></div><div><span>Rejected rows</span><b>{result.rejected}</b></div><div><span>Dataset</span><b>{safe(result.snapshot_dataset)}</b></div></div>
        <div className="table-wrap"><table><thead><tr><th>Instrument</th><th>Action</th><th>Observed price</th><th>Decision key</th><th>Details</th></tr></thead><tbody>{(result.rows || []).map((row: AnyMap, i: number) => <tr key={`${row.instrument}-${i}`}><td>{row.instrument}</td><td><span className={`result-badge ${row.action === "ENTRY_CANDIDATE" || row.action === "EXIT_CANDIDATE" ? "pass" : "idle"}`}>{row.action || "REJECTED"}</span></td><td>{row.current_price ? `₹${row.current_price.toFixed(2)}` : "—"}</td><td>{row.decision_key || "—"}</td><td>{row.error || (row.reasons || []).join("; ")}</td></tr>)}</tbody></table></div>
        <p className="form-footnote">{result.note}</p><div className="raw-panel"><details><summary>View screener JSON</summary><pre>{JSON.stringify(result, null, 2)}</pre></details></div>
      </section>}
    </div>;
  }

  field(label: string, name: string, value: string, onChange: (event: any) => void, type = "text", extra: AnyMap = {}): any {
    return <div className="field"><label htmlFor={name}>{label}</label><input id={name} name={name} type={type} value={value} onChange={onChange} {...extra} /></div>;
  }

  renderOverview(): any {
    const cfg = this.state.config;
    return <div className="section-content">
      <section className="metrics">
        <article className="metric-card"><div className="metric-top"><span>Go engine</span><span className="metric-icon">⌁</span></div><strong className={this.state.connected ? "positive" : "negative"}>{this.state.connected ? "CONNECTED" : "OFFLINE"}</strong><small>Local API · loopback</small></article>
        <article className="metric-card"><div className="metric-top"><span>Historical datasets</span><span className="metric-icon">▧</span></div><strong>{cfg?.datasets?.length ?? "—"}</strong><small>Recognised local CSV files</small></article>
        <article className="metric-card"><div className="metric-top"><span>Cash-equity instruments</span><span className="metric-icon">◈</span></div><strong>{cfg?.instruments?.length ?? "—"}</strong><small>Resolved from instrument master</small></article>
        <article className="metric-card"><div className="metric-top"><span>Operating mode</span><span className="metric-icon">◉</span></div><strong className="positive">OFFLINE</strong><small>Historical CSV · simulated fills only</small></article>
      </section>
      <div className="workspace-grid">
        <section className="panel"><div className="panel-heading"><div><div className="eyebrow">AVAILABLE MODULES</div><h2>Research workspace</h2></div></div>
          <div className="module-list">
            <button className="module-card" onClick={() => this.setState({ activeTab: "simulation" })}><span className="module-icon">◷</span><span><b>Causal paper simulation</b><small>Audit historical candles, replay events and inspect simulated fills.</small></span><span className="module-arrow">→</span></button>
            <button className="module-card" onClick={() => this.setState({ activeTab: "decision" })}><span className="module-icon">⌖</span><span><b>Stock decision evaluator</b><small>Run the existing 15:10 IST ATH and previous-day breakout/exit rules.</small></span><span className="module-arrow">→</span></button>
            <button className="module-card" onClick={() => this.setState({ activeTab: "screener" })}><span className="module-icon">⌕</span><span><b>Historical stock screener</b><small>Evaluate multiple supplied stock snapshots in one batch.</small></span><span className="module-arrow">→</span></button>
            <button className="module-card" onClick={() => this.setState({ activeTab: "backtest" })}><span className="module-icon">↗</span><span><b>Causal stock strategy backtest</b><small>Run actual 15:10 ATH breakout and previous-day-low exit rules across sessions.</small></span><span className="module-arrow">→</span></button>
          </div>
        </section>
        <section className="panel process-panel"><div className="panel-heading"><div><div className="eyebrow">SYSTEM GUARDRAILS</div><h2>Current boundaries</h2></div></div>
          <div className="pipeline-step"><div className="step-number">1</div><div><b>Local historical data</b><p>Only supplied CSV datasets and synthetic fixtures are used.</p></div></div>
          <div className="pipeline-step"><div className="step-number">2</div><div><b>Fail-closed validation</b><p>Dataset and history integrity checks run before evaluation.</p></div></div>
          <div className="pipeline-step"><div className="step-number">3</div><div><b>Separated diagnostics and paper strategy</b><p>The evaluator and screener are diagnostic; the separate causal stock backtest creates simulated paper orders only.</p></div></div>
          <div className="guardrail"><span>✓</span><div><b>Paper-only guardrail</b><p>No broker order API, credentials to dashboard, or real-money execution endpoint.</p></div></div>
        </section>
      </div>
    </div>;
  }

  renderSimulation(): any {
    const form = this.state.simulationForm;
    const cfg = this.state.config;
    const report = this.state.simulationReport;
    const audit = report?.pipeline?.audit || {};
    const portfolio = report?.portfolio || {};
    const orders = portfolio.orders || [];
    const fills = portfolio.fills || [];
    const positions = Object.values(portfolio.positions || {}) as AnyMap[];
    const analytics = report?.analytics || {};
    const input = (name: keyof SimulationForm, label: string, type = "text", extra: AnyMap = {}) => this.field(label, name, form[name], this.updateSimulation, type, extra);
    return <div className="section-content">
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">HISTORICAL TEST</div><h2>Configure paper simulation</h2></div><span className="step-pill">OFFLINE</span></div>
          <form onSubmit={this.runSimulation}>
            <div className="field"><label htmlFor="dataset">Historical candle dataset</label><select id="dataset" name="dataset" value={form.dataset} onChange={this.updateSimulation}>{(cfg?.datasets || []).map((file: string) => <option key={file} value={file}>{file}</option>)}</select></div>
            <div className="field-row">{input("provider", "Provider namespace")}{<div className="field"><label htmlFor="symbol">Cash-equity symbol</label><select id="symbol" name="symbol" value={form.symbol} onChange={this.updateSimulation}>{(cfg?.instruments || []).map((item: AnyMap) => <option key={item.trading_symbol} value={item.trading_symbol}>{item.trading_symbol} · {item.exchange}</option>)}</select></div>}</div>
            <div className="field-row">{<div className="field"><label htmlFor="interval">Candle interval</label><select id="interval" name="interval" value={form.interval} onChange={this.updateSimulation}>{["1m", "5m", "15m", "30m", "1h"].map(v => <option key={v}>{v}</option>)}</select></div>}{input("date", "Session date", "date")}</div>
            <div className="field-row">{input("from", "Window start (IST)", "time")}{input("to", "Window end (IST)", "time")}</div>
            <div className="field-row">{input("cash", "Starting cash (₹)", "number", { min: "0.01", step: "0.01" })}{input("quantity", "Entry quantity (shares)", "number", { min: "1", step: "1" })}</div>
            <details className="advanced"><summary>Simulated risk limits <span>Optional</span></summary>
              <div className="field-row">{input("max_order_value", "Maximum order value (₹)", "number", { min: "0", step: "0.01" })}{input("max_position_value", "Maximum position value (₹)", "number", { min: "0", step: "0.01" })}</div>
              <div className="field-row">{input("max_gross_exposure", "Maximum gross exposure (₹)", "number", { min: "0", step: "0.01" })}{input("max_daily_loss", "Maximum loss from starting equity (₹)", "number", { min: "0", step: "0.01" })}</div>
              <small>Zero disables a limit. A breach stops the replay, cancels pending orders and preserves the report.</small>
            </details>
            <div className="strategy-note"><span className="strategy-glyph">⌘</span><div><b>Strategy: Close momentum demo</b><p>Pipeline smoke test only. It is not a validated or recommended strategy.</p></div></div>
            <button className="run-button" type="submit" disabled={this.state.busy}>{this.state.busy ? "Running audit and replay…" : "Run offline paper simulation"}</button>
          </form>
        </section>
        <section className="panel process-panel"><div className="panel-heading"><div><div className="eyebrow">EXECUTION PIPELINE</div><h2>Simulation stages</h2></div></div>
          {["Load and resolve instruments", "Audit dataset completeness", "Replay completed candles causally", "Queue paper orders after signal batches", "Fill at a later eligible candle open", "Mark the portfolio at final close"].map((label, i) => <div className="pipeline-step" key={label}><div className="step-number">{i + 1}</div><div><b>{label}</b><p>{i === 3 ? "No order can fill on the candle that generated its signal." : i === 4 ? "Idealised bar-open fills; fees and slippage are not modelled." : "Processed by the existing Go domain packages."}</p></div></div>)}
          <div className="guardrail"><span>✓</span><div><b>Audit gate</b><p>Replay is not started unless the historical dataset audit passes.</p></div></div>
        </section>
      </div>
      {report && <section className="results-section"><div className="section-head"><div><div className="eyebrow">LATEST RUN</div><h2>Simulation report</h2></div><span className={`result-badge ${report.status === "COMPLETED" && audit.status === "PASS" ? "pass" : "fail"}`}>{report.status || "ERROR"} · AUDIT {audit.status || "—"}</span></div>
        <div className="result-metrics">
          <article className="result-card"><span>Ending equity</span><strong>{money(report.ending_equity_paise)}</strong><small>Cash plus marked positions</small></article>
          <article className="result-card"><span>Cash balance</span><strong>{money(portfolio.cash_paise)}</strong><small>Available simulated cash</small></article>
          <article className="result-card"><span>Realised P&amp;L</span><strong>{money(portfolio.realised_pnl_paise)}</strong><small>Closed simulated positions</small></article>
          <article className="result-card"><span>Unrealised P&amp;L</span><strong>{money(report.unrealised_pnl_paise)}</strong><small>Open positions at final mark</small></article>
        </div>
        <div className="result-metrics">
          <article className="result-card"><span>Total return</span><strong>{safe(analytics.total_return_percent)}%</strong><small>Starting-to-ending equity</small></article>
          <article className="result-card"><span>Maximum drawdown</span><strong>{safe(analytics.max_drawdown_percent)}%</strong><small>Peak-to-trough equity</small></article>
          <article className="result-card"><span>Per-event volatility</span><strong>{safe(analytics.per_observation_volatility_percent)}%</strong><small>Equity-return standard deviation</small></article>
          <article className="result-card"><span>Sharpe / Sortino</span><strong>{safe(analytics.sharpe_ratio)} / {safe(analytics.sortino_ratio)}</strong><small>Per-event descriptive ratios; not annualised</small></article>
        </div>
        <div className="panel audit-panel"><div className="panel-heading"><div><div className="eyebrow">DATA QUALITY GATE</div><h3>Audit details</h3></div><span className={`result-badge ${audit.status === "PASS" ? "pass" : "fail"}`}>{safe(audit.status)}</span></div>
          <div className="audit-stats">{[["Input rows", audit.input_rows], ["Valid candles", audit.valid_candles], ["Missing bars", audit.missing_bars_total], ["Errors / warnings", `${audit.error_count || 0} / ${audit.warning_count || 0}`]].map(([label, value]: any[]) => <div className="audit-stat" key={label}><span>{label}</span><b>{safe(value)}</b></div>)}</div>
          {(audit.findings || []).slice(0, 20).map((item: AnyMap, i: number) => <div className={`finding ${item.severity === "ERROR" ? "error" : ""}`} key={i}><b>{item.code}</b> · {item.message}</div>)}
        </div>
        <div className="tables-grid">
          <div className="panel table-panel"><div className="panel-heading"><div><div className="eyebrow">SIMULATED ACTIVITY</div><h3>Orders · {orders.length}</h3></div></div><div className="table-wrap"><table><thead><tr><th>Symbol</th><th>Side</th><th>Qty</th><th>Status</th><th>Created</th></tr></thead><tbody>{orders.length ? orders.map((o: AnyMap) => <tr key={o.id}><td>{o.instrument?.trading_symbol}</td><td>{o.side}</td><td>{o.quantity}</td><td>{o.status}</td><td>{time(o.created_at)}</td></tr>) : <tr><td colSpan={5} className="empty-row">No simulated orders.</td></tr>}</tbody></table></div></div>
          <div className="panel table-panel"><div className="panel-heading"><div><div className="eyebrow">NEXT-OPEN EXECUTION</div><h3>Fills · {fills.length}</h3></div></div><div className="table-wrap"><table><thead><tr><th>Symbol</th><th>Side</th><th>Qty</th><th>Price</th><th>Time</th></tr></thead><tbody>{fills.length ? fills.map((f: AnyMap) => <tr key={f.order_id}><td>{f.instrument?.trading_symbol}</td><td>{f.side}</td><td>{f.quantity}</td><td>{money(f.price_paise)}</td><td>{time(f.timestamp)}</td></tr>) : <tr><td colSpan={5} className="empty-row">No fills.</td></tr>}</tbody></table></div></div>
        </div>
        <div className="panel raw-panel"><details><summary>View complete JSON report</summary><pre>{JSON.stringify(report, null, 2)}</pre></details></div>
      </section>}
    </div>;
  }

  renderDecision(): any {
    const form = this.state.decisionForm;
    const result = this.state.decisionResult;
    const cfg = this.state.config;
    const input = (name: keyof DecisionForm, label: string, type = "text") => this.field(label, name, String(form[name]), this.updateDecision, type);
    const historySelect = (name: keyof DecisionForm, label: string) => <div className="field"><label htmlFor={name}>{label}</label><select id={name} name={name} value={String(form[name])} onChange={this.updateDecision}>{(cfg?.datasets || []).filter((f: string) => f.indexOf("stock_ath_") === 0).map((file: string) => <option key={file}>{file}</option>)}</select></div>;
    const decision = result?.decision;
    const ath = result?.ath;
    return <div className="section-content">
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">EXISTING STOCK RULES</div><h2>Evaluate 15:10 IST decision</h2></div><span className="step-pill">DIAGNOSTIC</span></div>
          <form onSubmit={this.runDecision}>
            {<div className="field"><label htmlFor="instrument">Cash-equity instrument</label><select id="instrument" name="instrument" value={`${form.provider}|${form.exchange}|${form.segment}|${form.instrument}`} onChange={this.updateDecisionInstrument}>{(cfg?.instruments || []).map((item: AnyMap) => <option key={`${item.provider}|${item.exchange}|${item.segment}|${item.trading_symbol}`} value={`${item.provider}|${item.exchange}|${item.segment}|${item.trading_symbol}`}>{item.trading_symbol} · {item.exchange}</option>)}</select></div>}
            {input("observed_at", "Decision snapshot timestamp (RFC3339)")}
            <div className="field-row">{input("current_price", "Observed price (₹)", "number")}{input("previous_day_high", "Previous day high (₹)", "number")}</div>
            <div className="field-row">{input("previous_day_low", "Previous day low (₹)", "number")}</div>
            <label className="check-field"><input type="checkbox" name="position_open" checked={form.position_open} onChange={this.updateDecision} /> Existing paper position is open</label>
            {!form.position_open && <div className="section-content"><div className="strategy-note"><span className="strategy-glyph">⌖</span><div><b>ATH history inputs</b><p>Only completed daily, weekly and monthly periods before the decision snapshot are eligible.</p></div></div>
              <div className="field-row">{historySelect("daily_dataset", "Daily history CSV")}{historySelect("weekly_dataset", "Weekly history CSV")}</div>
              {historySelect("monthly_dataset", "Monthly history CSV")}
            </div>}
            <button className="run-button" type="submit" disabled={this.state.busy}>{this.state.busy ? "Evaluating existing rules…" : "Evaluate stock decision"}</button>
            <p className="form-footnote">Must be within 15:10:00–15:10:59 Asia/Kolkata. No order is created.</p>
          </form>
        </section>
        <section className="panel process-panel"><div className="panel-heading"><div><div className="eyebrow">RULE SUMMARY</div><h2>What the evaluator checks</h2></div></div>
          <div className="pipeline-step"><div className="step-number">1</div><div><b>Flat portfolio · entry candidate</b><p>Current price must be at/above the historical high on daily, weekly and monthly histories, and strictly above the previous trading day's high.</p></div></div>
          <div className="pipeline-line"></div>
          <div className="pipeline-step"><div className="step-number">2</div><div><b>Existing position · exit candidate</b><p>Exit candidate when the 15:10 snapshot price is strictly below the previous trading day's low. ATH history is not needed.</p></div></div>
          <div className="pipeline-line"></div>
          <div className="pipeline-step"><div className="step-number">3</div><div><b>Otherwise no action / hold</b><p>Equality does not satisfy the strict previous-day breakout or exit comparison.</p></div></div>
          <div className="guardrail"><span>✓</span><div><b>Historical look-ahead guard</b><p>The Go evaluator rejects history containing the current daily, weekly or monthly period.</p></div></div>
        </section>
      </div>
      {result && decision && <section className="panel decision-result"><div className="panel-heading"><div><div className="eyebrow">STOCK DECISION OUTPUT</div><h2>{decision.instrument} · {decision.decision_key}</h2></div><span className={`result-badge ${decision.action === "ENTRY_CANDIDATE" || decision.action === "EXIT_CANDIDATE" ? "pass" : "idle"}`}>{decision.action}</span></div>
        <div className="decision-summary"><div><span>Observed at</span><b>{time(decision.observed_at)}</b></div><div><span>Current price</span><b>{money(Math.round(decision.current_price * 100))}</b></div><div><span>Position open</span><b>{decision.position_open ? "YES" : "NO"}</b></div><div><span>ATH eligible</span><b>{decision.ath_eligible == null ? "NOT CHECKED" : decision.ath_eligible ? "YES" : "NO"}</b></div></div>
        <h3>Decision reasons</h3><ul className="reason-list">{(decision.reasons || []).map((reason: string, i: number) => <li key={i}>{reason}</li>)}</ul>
        {ath && <div className="section-content"><h3>Completed-history ATH checks</h3><div className="table-wrap"><table><thead><tr><th>Timeframe</th><th>Bars checked</th><th>Historical high</th><th>Observed price</th><th>At / above high</th></tr></thead><tbody>{[ath.daily, ath.weekly, ath.monthly].map((row: AnyMap) => <tr key={row.timeframe}><td>{row.timeframe}</td><td>{row.bars_checked}</td><td>{row.historical_high.toFixed(2)}</td><td>{row.current_price.toFixed(2)}</td><td>{row.at_or_above_historical_high ? "PASS" : "FAIL"}</td></tr>)}</tbody></table></div></div>}
        <p className="form-footnote">{result.note}</p><div className="raw-panel"><details><summary>View decision JSON</summary><pre>{JSON.stringify(result, null, 2)}</pre></details></div>
      </section>}
    </div>;
  }

  render(): any {
    const tab = this.state.activeTab;
    return <div className="shell">
      <a href="#main-content" className="skip-link">Skip to main content</a>
      <aside className="sidebar"><div className="brand"><div className="brand-mark">TG</div><div><strong>TRADING GATE</strong><span>RESEARCH CONSOLE</span></div></div>
        <div className="nav-label">WORKSPACE</div>
        <nav className="nav-menu" aria-label="Main navigation">
          {[['overview', '◫', 'Overview'], ['simulation', '◷', 'Paper simulation'], ['decision', '⌖', 'Stock decision'], ['screener', '⌕', 'Stock screener'], ['backtest', '↗', 'Stock backtest']].map(([id, icon, label]) => <button key={id} type="button" className={`nav-item ${tab === id ? 'active' : ''}`} aria-current={tab === id ? 'page' : undefined} aria-controls="main-content" onClick={() => this.setState({ activeTab: id, error: '', success: '' })}><span aria-hidden="true">{icon}</span>{label}</button>)}
        </nav>
        <div className="sidebar-bottom"><div className="mode-dot"></div><div><b>Offline environment</b><small>No broker connection</small></div></div>
      </aside>
      <main className="main" id="main-content" tabIndex={-1}>
        <header className="topbar"><div><div className="eyebrow">LOCAL DEVELOPMENT / V0.55</div><h1>{tab === 'overview' ? 'Research dashboard' : tab === 'simulation' ? 'Paper simulation' : tab === 'screener' ? 'Historical stock screener' : tab === 'backtest' ? 'Stock strategy backtest' : 'Stock decision evaluator'}</h1></div><div className="top-status" role="status" aria-live="polite"><span className={`pulse ${this.state.connected ? 'connected' : 'disconnected'}`} aria-hidden="true"></span><span>{this.state.connected ? 'Local Go engine connected' : this.state.configLoading ? 'Connecting to local engine…' : 'Local Go engine unavailable'}</span>{!this.state.connected && !this.state.configLoading && <button type="button" className="retry-button" onClick={() => window.location.reload()}>Retry</button>}</div></header>
        <section className="notice"><div className="notice-icon">i</div><div><b>Local research environment</b><p>Historical CSV files · causal replay · long-only cash-equity paper simulation · 15:10 stock strategy backtest. No live data or broker connectivity.</p></div><span className="notice-tag">PAPER ONLY</span></section>
        {this.state.error && <div className="error-banner" role="alert" aria-live="assertive">{this.state.error}</div>}
        {this.state.success && <div className="success-banner" role="status" aria-live="polite">{this.state.success}</div>}
        {tab === 'overview' ? this.renderOverview() : tab === 'simulation' ? this.renderSimulation() : tab === 'screener' ? this.renderScreener() : tab === 'backtest' ? this.renderStockBacktest() : this.renderDecision()}
        <footer>TRADING GATE <span>·</span> React + TypeScript <span>·</span> Local Go engine <span>·</span> v0.55 <span>·</span> Synthetic fixtures are not market data</footer>
      </main>
    </div>;
  }
}

ReactDOM.render(<App />, document.getElementById("root"));
