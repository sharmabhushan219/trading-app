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
  importCatalog: AnyMap | null;
  importCatalogLoading: boolean;
  candleImportSource: string;
  candleTimestampConvention: string;
  candleDatasetName: string;
  candlePreview: AnyMap | null;
  instrumentImportProvider: string;
  instrumentImportSource: string;
  instrumentDefaultUnderlying: string;
  instrumentOutputName: string;
  instrumentPreview: AnyMap | null;
  qualityCatalog: AnyMap | null;
  qualityCatalogLoading: boolean;
  qualityDatasetName: string;
  qualitySourceFile: string;
  qualityCalendarFile: string;
  qualityReport: AnyMap | null;
  marketDataPage: AnyMap | null;
  marketDataLoading: boolean;
  marketProviderFilter: string;
  marketInstrumentFilter: string;
  marketOffset: number;
  marketCandleProvider: string;
  marketCandleInstrument: string;
  marketCandleInterval: string;
  marketCandleFrom: string;
  marketCandleTo: string;
  marketCandleBuilding: boolean;
  marketCandleLoading: boolean;
  marketCandleReport: AnyMap | null;
  marketCandlePage: AnyMap | null;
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
function toDateTimeLocalInput(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const pad = (part: number) => String(part).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

const FIELD_HELP: Record<string, string> = {
  dataset: "Select a candle CSV from the local testdata directory. The file must cover the chosen instrument, interval and session; selection alone does not mean it is approved.",
  provider: "A local source label used to resolve the instrument. Keep this consistent with the selected instrument master; use fixture for bundled examples.",
  symbol: "Choose a cash-equity symbol that exists in the local instrument master and selected candle file.",
  interval: "The duration represented by each candle. The selected dataset must use this same interval.",
  date: "The historical exchange session to replay. Times are interpreted in India Standard Time (IST).",
  from: "Start of the replay window in IST. The dataset must contain candles for this window.",
  to: "End of the replay window in IST. Choose a window covered by the selected historical candles.",
  cash: "Starting simulated cash in rupees. This is a paper portfolio value, not a deposit or bank balance.",
  quantity: "Number of shares used for each simulated entry order. It does not send an order anywhere.",
  max_order_value: "Maximum rupee value allowed for one simulated order. Zero means this limit is disabled.",
  max_position_value: "Maximum rupee value allowed for one simulated position. Zero means this limit is disabled.",
  max_gross_exposure: "Maximum combined marked value of simulated positions. Zero means this limit is disabled.",
  max_daily_loss: "Maximum permitted simulated loss from the session's starting marked equity. Zero disables this guardrail.",
  observed_at: "Timestamp of the stock snapshot in RFC3339 format, including its time-zone offset. The evaluator expects the 15:10 IST decision window.",
  current_price: "Observed price from the supplied historical snapshot. It is an input value, not a live quote.",
  previous_day_high: "High of the previous completed trading session. The entry comparison uses a strict greater-than check.",
  previous_day_low: "Low of the previous completed trading session. An open paper position can produce an exit candidate below this level."
};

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
      backtestDates: "2026-12-18, 2026-12-21", backtestCash: "100000", backtestQuantity: "1", backtestMaxOrder: "0", backtestMaxPosition: "0", backtestMaxGross: "0", backtestMaxDailyLoss: "0", backtestReport: null,
      importCatalog: null, importCatalogLoading: false, candleImportSource: "stock_backtest_daily_fixture.csv", candleTimestampConvention: "start", candleDatasetName: "historical-stock-daily-v057",
      candlePreview: null, instrumentImportProvider: "zerodha", instrumentImportSource: "zerodha_instruments_fixture.csv", instrumentDefaultUnderlying: "NIFTY", instrumentOutputName: "zerodha-master-v057", instrumentPreview: null,
      qualityCatalog: null, qualityCatalogLoading: false, qualityDatasetName: "", qualitySourceFile: "", qualityCalendarFile: "", qualityReport: null,
      marketDataPage: null, marketDataLoading: false, marketProviderFilter: "", marketInstrumentFilter: "", marketOffset: 0,
      marketCandleProvider: "", marketCandleInstrument: "", marketCandleInterval: "1m", marketCandleFrom: "", marketCandleTo: "",
      marketCandleBuilding: false, marketCandleLoading: false, marketCandleReport: null, marketCandlePage: null
    };
  }

  fieldHelp(name: string): any {
    const description = FIELD_HELP[name];
    return description ? <small className="field-help">{description}</small> : null;
  }

  renderContextHelp(screen: string): any {
    const guidance: Record<string, { title: string; intro: string; steps: string[] }> = {
      overview: { title: "Using the overview", intro: "This page shows whether the local Go server is connected and which local fixture datasets and cash-equity instruments it recognises.", steps: ["A connected Go engine means the browser can reach the local API; it does not mean a broker is connected.", "The dataset count is a file inventory, not a data-quality or research-approval result.", "Choose a workspace module below or open Help & guide for the full feature map."] },
      simulation: { title: "Before running a paper simulation", intro: "This screen audits a historical candle file and runs the bundled close-momentum demonstration strategy in a simulated portfolio.", steps: ["Select a candle CSV, instrument, interval, session date and replay window that match the file.", "Enter starting cash and share quantity. Optional risk limits are in rupees; zero disables an individual limit.", "After the run, inspect the audit first, then orders, fills, positions and descriptive metrics. No external order is sent."] },
      decision: { title: "Understanding stock decision", intro: "This is a one-snapshot diagnostic. It checks the existing 15:10 IST cash-equity rules and reports a candidate or no-action result; it does not create an order.", steps: ["Use an RFC3339 timestamp inside the 15:10:00–15:10:59 IST window.", "Enter the observed price and previous completed day's high and low.", "When no position is open, provide completed daily, weekly and monthly history. The evaluator rejects current-period or future history."] },
      screener: { title: "Using the historical screener", intro: "The screener applies the diagnostic stock decision rules to every row in a supplied snapshot CSV.", steps: ["Choose a stock_scan_*.csv snapshot dataset.", "Review scanned, entry-candidate, exit-candidate and rejected-row counts.", "Open each row's details/reasons. Candidates are diagnostics only; the screener generates no orders."] },
      backtest: { title: "Preparing a stock backtest", intro: "This is the dashboard's rule-based multi-session stock paper simulation. It can create internal simulated orders and fills, but cannot place real orders.", steps: ["Select a multi-day 1-minute cash-equity dataset and the instrument-master provider.", "Enter chronological session dates and the completed daily, weekly and monthly history files.", "Set starting simulated cash, share quantity and any optional risk limits, then run the audit and replay.", "Read each session audit before interpreting fills, equity, realised P&L or drawdown. Fees and slippage are not currently modelled."] },
      data: { title: "Importing local historical files", intro: "The Data import screen previews local files and then publishes new immutable datasets or normalized instrument masters. It never uploads files to a network service.", steps: ["Place a supported candle CSV or provider instrument-master export directly inside testdata, then refresh the catalogue.", "Preview the source file and review every issue, duplicate and gap warning before publishing.", "Choose the correct source timestamp convention for candles. A wrong start/end choice shifts all normalized timestamps.", "Use a new dataset or output name. Existing outputs cannot be replaced. Then inspect the discovered dataset integrity and run coverage and research approval separately."] },
      quality: { title: "Certifying historical data quality", intro: "This screen checks the integrity of an immutable dataset, per-instrument history depth, OHLCV consistency, exchange-session coverage and known limitations. It creates evidence but does not approve research.", steps: ["Select an existing immutable dataset. It must already be published under output/datasets.", "Select the matching original source CSV to compare its byte hash when it is available.", "Select an explicit exchange calendar. A missing or incomplete calendar prevents a complete coverage assessment.", "Run the assessment and review every instrument, interval, warning and issue. Corporate-action adjustment status remains unknown unless independently evidenced elsewhere.", "Use the separate research approval workflow. A quality report never grants approval and the 200-daily-bar minimum remains unchanged."] },
      market: { title: "Inspecting PostgreSQL market events and candles", intro: "This screen reads persisted quote snapshots and quote-snapshot candles from PostgreSQL. It does not fetch live quotes or connect to a provider.", steps: ["Start PostgreSQL and apply all database migrations. Configure TRADING_GATE_DATABASE_URL before starting tgweb with --require-database.", "Run the synthetic stream command in another terminal to create demonstration quote events.", "Use the event filters to select one provider and instrument. Enter a fully closed, interval-aligned time range and build 1m, 5m or 15m quote-snapshot candles.", "Review the source event count and digest. A repeat build with unchanged evidence should report existing candles rather than overwrite them.", "Volume is marked UNAVAILABLE because quote snapshots do not contain traded quantity. These are not exchange trade candles and are not suitable for volume-based rules.", "The latest received timestamp describes stored history only. It is not a live-feed health guarantee."] }
    };
    const item = guidance[screen];
    if (!item) return null;
    return <details className="context-help"><summary><span className="context-help-icon" aria-hidden="true">?</span> Need help with this screen?</summary><div className="context-help-body"><b>{item.title}</b><p>{item.intro}</p><ol>{item.steps.map((step, index) => <li key={index}>{step}</li>)}</ol><a href="#help" onClick={(event: any) => { event.preventDefault(); this.setState({ activeTab: "help", error: "", success: "" }); }}>Open the full Help & guide</a></div></details>;
  }

  renderErrorGuidance(): any {
    if (!this.state.error) return null;
    const message = this.state.error.toLowerCase();
    let title = "What to check next";
    let advice = "Read the complete error above, confirm the selected local dataset and inputs, then open Help & guide → Troubleshooting for the relevant workflow.";
    if (message.includes("failed to fetch") || message.includes("local go engine") || message.includes("loading dashboard configuration")) {
      title = "The dashboard cannot reach the local Go server";
      advice = "Start the application with `go run ./cmd/tgweb` from the directory containing go.mod. Keep that terminal running and open http://127.0.0.1:8090 in the browser. Then use Retry.";
    } else if (message.includes("cross-origin") || message.includes("http 403")) {
      title = "Open the dashboard from its local address";
      advice = "Use http://127.0.0.1:8090 in the same browser tab. Do not open index.html as a file or access the dashboard through a different host name.";
    } else if (message.includes("dataset") || message.includes("no such file") || message.includes("not found")) {
      title = "Check the selected historical file";
      advice = "Confirm the CSV exists directly inside the project's testdata directory, is listed in the selector, and contains the instrument, interval and dates requested by this screen.";
    } else if (message.includes("http 422") || message.includes("audit") || message.includes("incomplete") || message.includes("missing")) {
      title = "The input data did not pass validation";
      advice = "Read the audit findings and compare the file with the expected exchange sessions and candle timestamps. A technically readable file can still have incomplete coverage; do not bypass the approval gate.";
    } else if (message.includes("http 400") || message.includes("invalid request") || message.includes("required")) {
      title = "Check the form values";
      advice = "Check required fields, numeric values, date format, time-zone offset and the exact dataset filename. Correct the input and submit again.";
    }
    return <div className="error-guidance"><b>{title}</b><p>{advice}</p><button type="button" onClick={() => this.setState({ activeTab: "help", error: "", success: "" })}>Open Help & guide</button></div>;
  }

  renderHelp(): any {
    return <div className="section-content help-page">
      <section className="help-hero panel"><div className="eyebrow">USER GUIDE · V0.59.1</div><h2>Learn how to use Trading Gate</h2><p>Plain-language guidance for the dashboard, historical data, paper simulations, reports and common problems.</p><div className="help-links"><a className="run-button help-link-button" href="/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf" target="_blank" rel="noreferrer">Open complete PDF manual</a><a className="secondary-link" href="/manual/Trading_Gate_v0.53_Complete_User_Manual.docx" download>Download editable Word manual</a></div><p className="help-note">The full manual was written for v0.53. This page adds later PostgreSQL, market-event and quote-snapshot candle guidance. Some screenshots or labels in the manual may differ slightly from this release.</p></section>

      <section className="panel help-section"><div className="panel-heading"><div><div className="eyebrow">QUICK START</div><h2>Start the application</h2></div></div><ol className="help-steps"><li>Open a terminal in the v0.59.1 project directory that contains <code>go.mod</code>.</li><li>Run <code>go run ./cmd/tgweb</code> and keep the terminal open.</li><li>Open <a href="http://127.0.0.1:8090">http://127.0.0.1:8090</a> in your browser.</li><li>Check that the top-right status says <b>Local Go engine connected</b>.</li></ol><div className="help-callout">Use local historical CSV files only. The dashboard is offline and paper-only. It has no manual Buy/Sell ticket and no broker order connection.</div></section>

      <section className="panel help-section"><div className="panel-heading"><div><div className="eyebrow">WHICH SCREEN?</div><h2>Dashboard screen guide</h2></div></div><div className="help-card-grid">
        <article className="help-card"><h3>Overview</h3><p>Check local server status, recognised dataset count and available cash-equity instruments. The count does not certify data completeness.</p></article>
        <article className="help-card"><h3>Paper simulation</h3><p>Run the causal close-momentum demonstration on a historical candle file. Inspect the audit, simulated orders, fills, positions and descriptive metrics.</p></article>
        <article className="help-card"><h3>Stock decision</h3><p>Evaluate one 15:10 IST snapshot against existing ATH and previous-day rules. This is diagnostic only; no order is created.</p></article>
        <article className="help-card"><h3>Stock screener</h3><p>Evaluate a batch of stock snapshots. Review each candidate or rejection reason. No orders are generated.</p></article>
        <article className="help-card"><h3>Stock backtest</h3><p>Run the rule-based multi-session cash-equity strategy. This workflow can create simulated paper orders and next-eligible-candle fills.</p></article>
        <article className="help-card"><h3>Historical data import</h3><p>Preview local candle CSVs, inspect row issues, map provider instrument masters and discover immutable datasets.</p></article><article className="help-card"><h3>Data quality</h3><p>Assess a published immutable dataset for integrity, OHLCV consistency, historical depth, exchange-session coverage and corporate-action limitations. This does not grant research approval.</p></article><article className="help-card"><h3>Market data</h3><p>Read persisted quote events, build closed 1m/5m/15m quote-snapshot candles and browse both records and derived bars. Snapshot-derived volume is explicitly unavailable. This does not fetch live data.</p></article><article className="help-card"><h3>Help & guide</h3><p>Find field definitions, feature availability, performance explanations, common errors and the full manuals.</p></article>
      </div></section>

      <section className="panel help-section"><div className="panel-heading"><div><div className="eyebrow">FEATURE AVAILABILITY</div><h2>What this version can and cannot do</h2></div></div><div className="availability-group"><h3>Available in the dashboard</h3><ul><li>Overview and local engine connection status.</li><li>Historical candle paper simulation with simulated orders and fills.</li><li>Single-snapshot stock decision diagnostics.</li><li>Batch historical stock screener diagnostics.</li><li>Multi-session stock strategy paper backtest with simulated orders and fills.</li><li>Historical candle import preview and immutable dataset publishing from local testdata files.</li><li>Provider instrument-master mapping preview and normalized master publishing.</li><li>Imported dataset discovery and integrity display.</li><li>Historical data-quality assessment for immutable dataset integrity, instrument depth, candle consistency, calendar coverage and corporate-action limitations.</li><li>PostgreSQL market-event inspection and quote-snapshot candle aggregation with filters and provenance (requires configured database and migration 000002).</li><li>Contextual help and complete PDF/Word manuals.</li></ul></div><div className="availability-group"><h3>Available from the command line (CLI-only workflows)</h3><ul><li>Advanced dataset audit, provenance and registry operations.</li><li>Historical coverage audit, research approval and end-to-end research pipeline.</li><li>Conflict investigation/review, reproducible run recording and run comparison.</li><li>Robustness analysis, consolidated research reporting and offline acceptance checks.</li></ul><p>Use each command's <code>--help</code> output and the matching README/docs file for its exact inputs.</p></div><div className="availability-group unavailable"><h3>Not available in this application</h3><ul><li>Manual Buy/Sell order entry or real order placement.</li><li>Broker account connection, broker credentials or live market data.</li><li>Live automated trading or derivatives order execution.</li></ul></div></section>

      <section className="panel help-section"><div className="panel-heading"><div><div className="eyebrow">IMPORTANT TERMS</div><h2>Field and report glossary</h2></div></div><dl className="term-list">
        <div><dt>Dataset</dt><dd>A local CSV file containing historical candles or decision snapshots. Selecting a file does not mean it passed quality checks.</dd></div>
        <div><dt>Instrument</dt><dd>The cash-equity security identified by the local instrument master, such as its trading symbol and exchange.</dd></div>
        <div><dt>Candle interval</dt><dd>The time represented by one OHLCV bar, for example 1m or 5m. OHLCV means open, high, low, close and volume.</dd></div>
        <div><dt>ATH</dt><dd>All-time high within the history actually supplied and accepted by the evaluator. Short history cannot establish a true lifetime high.</dd></div>
        <div><dt>Candidate</dt><dd>A diagnostic strategy condition. A candidate is not automatically an order or a fill.</dd></div>
        <div><dt>Paper order</dt><dd>An internal simulated instruction held by the paper portfolio. It is not sent to a broker.</dd></div>
        <div><dt>Fill</dt><dd>A simulated execution record. In the causal engines, an order is filled only at a later eligible candle open.</dd></div>
        <div><dt>Equity</dt><dd>Cash plus the marked value of open simulated positions.</dd></div>
        <div><dt>Realised P&amp;L</dt><dd>Simulated profit or loss recognised on positions that have been closed.</dd></div>
        <div><dt>Unrealised P&amp;L</dt><dd>Estimated change in value on positions that remain open, based on the report's latest mark.</dd></div>
        <div><dt>Drawdown</dt><dd>The decline from a prior peak in the simulated equity curve. It describes historical movement; it is not a forecast.</dd></div>
        <div><dt>Coverage</dt><dd>How many expected timestamps or sessions are present in the supplied data. Incomplete coverage must remain visible.</dd></div>
        <div><dt>Research approval</dt><dd>A fail-closed eligibility decision. A blocked dataset must not be evaluated as an approved research dataset.</dd></div>
      </dl></section>

      <section className="panel help-section"><div className="panel-heading"><div><div className="eyebrow">READING PERFORMANCE</div><h2>How to understand a simulation report</h2></div></div><div className="help-card-grid">
        <article className="help-card"><h3>Starting and ending equity</h3><p>Compare the starting simulated portfolio value with the ending value. Ending equity includes cash and the report's mark of open positions.</p></article>
        <article className="help-card"><h3>Orders vs fills</h3><p>An order can remain pending, be rejected or be filled. Count actual fill records separately from order records.</p></article>
        <article className="help-card"><h3>Realised vs unrealised P&amp;L</h3><p>Realised P&amp;L relates to closed positions. Unrealised P&amp;L relates to positions still open at the final mark.</p></article>
        <article className="help-card"><h3>Maximum drawdown</h3><p>This is the largest observed peak-to-trough decline in the measured equity series. Check the measurement window before comparing reports.</p></article>
        <article className="help-card"><h3>Audit status</h3><p>Read data audit findings before interpreting performance. A completed simulation does not mean the historical data is complete or independently verified.</p></article>
        <article className="help-card"><h3>Costs and limitations</h3><p>Fees, taxes, market impact and slippage are not fully modelled in the current dashboard simulation. Results are descriptive synthetic/offline research only.</p></article>
      </div><div className="help-callout">Do not compare reports unless dataset identity, strategy rules, session dates, configuration and cost assumptions are compatible. Historical simulation does not establish future performance.</div></section>

      <section className="panel help-section"><div className="panel-heading"><div><div className="eyebrow">TROUBLESHOOTING</div><h2>Common problems and what to do</h2></div></div><div className="troubleshoot-list">
        <details><summary>“Local Go engine unavailable” or “Failed to fetch”</summary><p>Start <code>go run ./cmd/tgweb</code> from the directory containing go.mod. Keep it running, open <code>http://127.0.0.1:8090</code> and press Retry.</p></details>
        <details><summary>Dataset is missing or not shown</summary><p>Open Data import, refresh the catalogue and check the source format message. Place candle CSVs or local instrument-master exports directly in the project's <code>testdata</code> directory. The import API rejects path traversal and symbolic links.</p></details>
        <details><summary>Audit says INCOMPLETE or reports missing bars</summary><p>Check the exchange calendar, session date, interval, timestamp convention and whether all expected candles were supplied. Do not interpret missing bars as a clean pass.</p></details>
        <details><summary>Research pipeline says BLOCKED_BEFORE_EVALUATION</summary><p>The selected dataset did not pass research approval. Read the approval report and fix the underlying history, provenance or conflict issue. Do not lower the threshold just to force an evaluation.</p></details>
        <details><summary>No simulated fills appear</summary><p>A candidate may not have been generated, an order may have been rejected by a risk limit, or no later eligible candle open may exist in the replay window. Inspect orders, reasons, audit findings and the replay window.</p></details>
        <details><summary>Cross-origin request rejected (HTTP 403)</summary><p>Open the dashboard from its local origin, <code>http://127.0.0.1:8090</code>. Do not launch the embedded HTML with a <code>file://</code> URL.</p></details>
      </div></section>

      <section className="help-footnote"><b>Trading Gate v0.59.1 · Offline historical research and paper simulation.</b><p>No broker connection, credentials, live market data, derivatives workflow, manual real order entry or external order execution is available.</p></section>
    </div>;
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
    this.loadImportCatalog();
  }

  loadImportCatalog = async (): Promise<void> => {
    this.setState({ importCatalogLoading: true });
    try {
      const response = await fetch("/api/import/catalog");
      const catalog = await readAPIResponse(response, "Loading local import catalogue failed");
      const supported = (catalog.candle_sources || []).filter((item: AnyMap) => item.supported);
      const instrumentSources = catalog.instrument_sources || [];
      this.setState(previous => ({
        importCatalog: catalog,
        importCatalogLoading: false,
        candleImportSource: supported.some((item: AnyMap) => item.file_name === previous.candleImportSource) ? previous.candleImportSource : (supported[0]?.file_name || ""),
        instrumentImportSource: instrumentSources.includes(previous.instrumentImportSource) ? previous.instrumentImportSource : (instrumentSources[0] || "")
      }));
    } catch (error: any) {
      this.setState({ importCatalogLoading: false, error: error.message || "Could not load local import catalogue." });
    }
  };

  loadMarketEvents = async (offset = this.state.marketOffset, providerFilter = this.state.marketProviderFilter, instrumentFilter = this.state.marketInstrumentFilter): Promise<void> => {
    this.setState({ marketDataLoading: true, error: "", success: "" });
    try {
      const params = new URLSearchParams();
      params.set("limit", "25");
      params.set("offset", String(offset));
      if (providerFilter) params.set("provider", providerFilter);
      if (instrumentFilter) params.set("instrument", instrumentFilter);
      const response = await fetch(`/api/market-data/events?${params.toString()}`);
      const page = await readAPIResponse(response, "Loading persisted market events failed");
      const current = this.state;
      let fromValue = current.marketCandleFrom;
      let toValue = current.marketCandleTo;
      if ((!fromValue || !toValue) && (page.items || []).length > 0) {
        const timestamps = page.items.map((item: AnyMap) => new Date(item.exchange_time)).filter((item: Date) => !Number.isNaN(item.getTime()));
        if (timestamps.length > 0) {
          const earliest = new Date(Math.min(...timestamps.map((item: Date) => item.getTime())));
          earliest.setSeconds(0, 0);
          const latest = new Date(Math.max(...timestamps.map((item: Date) => item.getTime())));
          latest.setSeconds(0, 0);
          latest.setMinutes(latest.getMinutes() + 1);
          if (!fromValue) fromValue = toDateTimeLocalInput(earliest.toISOString());
          if (!toValue) toValue = toDateTimeLocalInput(latest.toISOString());
        }
      }
      this.setState({
        marketDataPage: page, marketOffset: offset, marketDataLoading: false,
        marketCandleProvider: current.marketCandleProvider || providerFilter || page.providers?.[0] || "",
        marketCandleInstrument: current.marketCandleInstrument || instrumentFilter || page.instruments?.[0] || "",
        marketCandleFrom: fromValue, marketCandleTo: toValue
      });
    } catch (error: any) {
      this.setState({ marketDataPage: null, marketDataLoading: false, error: error.message || "Could not load persisted market events." });
    }
  };

  loadQuoteCandles = async (provider = this.state.marketCandleProvider, instrument = this.state.marketCandleInstrument, interval = this.state.marketCandleInterval): Promise<void> => {
    if (!provider || !instrument || !interval) return;
    this.setState({ marketCandleLoading: true });
    try {
      const params = new URLSearchParams({ provider, instrument, interval, limit: "50", offset: "0" });
      const response = await fetch(`/api/market-data/candles?${params.toString()}`);
      const page = await readAPIResponse(response, "Loading persisted candles failed");
      this.setState({ marketCandlePage: page, marketCandleLoading: false });
    } catch (error: any) {
      this.setState({ marketCandlePage: null, marketCandleLoading: false, error: error.message || "Could not load persisted quote candles." });
    }
  };

  buildQuoteCandles = async (): Promise<void> => {
    const { marketCandleProvider: provider, marketCandleInstrument: instrument, marketCandleInterval: interval, marketCandleFrom, marketCandleTo } = this.state;
    if (!provider || !instrument || !marketCandleFrom || !marketCandleTo) {
      this.setState({ error: "Choose a provider, instrument and complete From/To range before building candles." });
      return;
    }
    const from = new Date(marketCandleFrom);
    const to = new Date(marketCandleTo);
    if (Number.isNaN(from.getTime()) || Number.isNaN(to.getTime()) || from >= to) {
      this.setState({ error: "The candle range is invalid. From must be earlier than To." });
      return;
    }
    this.setState({ marketCandleBuilding: true, marketCandleReport: null, marketCandlePage: null, error: "", success: "" });
    try {
      const response = await fetch("/api/market-data/candles/build", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ provider, instrument, interval, from: from.toISOString(), to: to.toISOString() })
      });
      const result = await readAPIResponse(response, "Building quote-snapshot candles failed");
      const report = result.report || result;
      this.setState({ marketCandleReport: report, marketCandleBuilding: false });
      await this.loadQuoteCandles(provider, instrument, interval);
      this.setState({ success: `Candle build complete: ${report.candles_created || 0} created, ${report.candles_already_present || 0} already present, ${report.pending_buckets || 0} open buckets deferred.` });
    } catch (error: any) {
      this.setState({ marketCandleBuilding: false, marketCandleReport: error.report || null, error: error.message || "Could not build quote-snapshot candles." });
    }
  };

  loadQualityCatalog = async (): Promise<void> => {
    this.setState({ qualityCatalogLoading: true });
    try {
      const response = await fetch("/api/quality/catalog");
      const catalog = await readAPIResponse(response, "Loading data-quality catalogue failed");
      this.setState(previous => ({
        qualityCatalog: catalog,
        qualityCatalogLoading: false,
        qualityDatasetName: (catalog.datasets || []).some((item: AnyMap) => item.name === previous.qualityDatasetName) ? previous.qualityDatasetName : (catalog.datasets?.[0]?.name || ""),
        qualitySourceFile: (catalog.sources || []).includes(previous.qualitySourceFile) ? previous.qualitySourceFile : "",
        qualityCalendarFile: (catalog.calendars || []).includes(previous.qualityCalendarFile) ? previous.qualityCalendarFile : (catalog.calendars?.[0] || "")
      }));
    } catch (error: any) {
      this.setState({ qualityCatalogLoading: false, error: error.message || "Could not load data-quality catalogue." });
    }
  };

  runQualityCertification = async (): Promise<void> => {
    this.setState({ busy: true, error: "", success: "", qualityReport: null });
    try {
      const response = await fetch("/api/quality/certify", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ dataset_name: this.state.qualityDatasetName, source_file: this.state.qualitySourceFile, calendar_file: this.state.qualityCalendarFile })
      });
      const data = await readAPIResponse(response, "Historical data quality assessment failed");
      this.setState({ qualityReport: data, success: `Quality assessment saved: ${data.report?.certification_status || "report generated"}. This report does not grant research approval.` });
    } catch (error: any) { this.setState({ error: error.message || "Historical data quality assessment failed." }); }
    finally { this.setState({ busy: false }); }
  };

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

  previewCandleImport = async (): Promise<void> => {
    this.setState({ busy: true, error: "", success: "", candlePreview: null });
    try {
      const response = await fetch("/api/import/candles/preview", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ source_file: this.state.candleImportSource, timestamp_convention: this.state.candleTimestampConvention })
      });
      const preview = await readAPIResponse(response, "Candle CSV preview failed");
      this.setState({ candlePreview: preview, success: preview.ready_to_publish ? "Preview complete. Review every warning before publishing the immutable dataset." : "Preview complete, but this file cannot be published." });
    } catch (error: any) { this.setState({ error: error.message || "Candle CSV preview failed." }); }
    finally { this.setState({ busy: false }); }
  };

  publishCandleImport = async (): Promise<void> => {
    this.setState({ busy: true, error: "", success: "", candlePreview: null });
    try {
      const response = await fetch("/api/import/candles/publish", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ source_file: this.state.candleImportSource, timestamp_convention: this.state.candleTimestampConvention, dataset_name: this.state.candleDatasetName })
      });
      const data = await readAPIResponse(response, "Publishing candle dataset failed");
      this.setState({ success: `Dataset published: ${data.result?.dataset_path || this.state.candleDatasetName}. Inspect the source report and provenance before research use.` });
      await this.loadImportCatalog();
    } catch (error: any) { this.setState({ error: error.message || "Candle dataset publishing failed." }); }
    finally { this.setState({ busy: false }); }
  };

  previewInstrumentImport = async (): Promise<void> => {
    this.setState({ busy: true, error: "", success: "", instrumentPreview: null });
    try {
      const response = await fetch("/api/import/instruments/preview", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ provider: this.state.instrumentImportProvider, source_file: this.state.instrumentImportSource, default_underlying: this.state.instrumentDefaultUnderlying })
      });
      const preview = await readAPIResponse(response, "Instrument mapping preview failed");
      this.setState({ instrumentPreview: preview, success: `Mapped ${preview.total_mapped} supported instruments. Review the normalized fields before publishing.` });
    } catch (error: any) { this.setState({ error: error.message || "Instrument mapping preview failed." }); }
    finally { this.setState({ busy: false }); }
  };

  publishInstrumentImport = async (): Promise<void> => {
    this.setState({ busy: true, error: "", success: "", instrumentPreview: null });
    try {
      const response = await fetch("/api/import/instruments/publish", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ provider: this.state.instrumentImportProvider, source_file: this.state.instrumentImportSource, default_underlying: this.state.instrumentDefaultUnderlying, output_name: this.state.instrumentOutputName })
      });
      const data = await readAPIResponse(response, "Publishing normalized instrument master failed");
      this.setState({ success: `Normalized instrument master created: ${data.output_file}. This does not replace the active dashboard instrument master automatically.` });
      await this.loadImportCatalog();
    } catch (error: any) { this.setState({ error: error.message || "Instrument master publishing failed." }); }
    finally { this.setState({ busy: false }); }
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
      {this.renderContextHelp("backtest")}
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">CAUSAL HISTORICAL STRATEGY</div><h2>Stock rules backtest</h2></div><span className="step-pill">PAPER ONLY</span></div>
          <form onSubmit={this.runStockBacktest}>
            <div className="field"><label htmlFor="backtestDataset">Multi-day 1-minute cash-equity CSV</label><select id="backtestDataset" value={this.state.backtestDataset} onChange={e => this.setState({ backtestDataset: e.target.value })}><option value="">Select a historical dataset</option>{(cfg?.intraday_datasets || cfg?.datasets || []).map((f: string) => <option key={f} value={f}>{f}</option>)}</select><small className="field-help">Choose a CSV containing 1-minute candles for every selected session. The same dates must be present in the exchange calendar and audit window.</small></div>
            <div className="field-row"><div className="field"><label htmlFor="backtestProvider">Instrument-master provider</label><input id="backtestProvider" value={this.state.backtestProvider} onChange={e => this.setState({ backtestProvider: e.target.value })} /></div><div className="field"><label htmlFor="backtestCash">Starting cash (₹)</label><input id="backtestCash" type="number" min="0.01" step="0.01" value={this.state.backtestCash} onChange={e => this.setState({ backtestCash: e.target.value })} /></div></div>
            <div className="field"><label htmlFor="backtestDates">Session dates (YYYY-MM-DD, comma or newline separated)</label><textarea id="backtestDates" rows={3} value={this.state.backtestDates} onChange={e => this.setState({ backtestDates: e.target.value })} placeholder="2026-12-18, 2026-12-21" /><small className="field-help">Enter real exchange session dates in chronological order. Every selected day needs sufficient intraday candles and completed higher-timeframe history.</small></div>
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
      {this.renderContextHelp("screener")}
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">BATCH STOCK EVALUATION</div><h2>Historical stock screener</h2></div><span className="step-pill">OFFLINE</span></div>
          <div className="field"><label htmlFor="scanDataset">Decision snapshot CSV</label><select id="scanDataset" value={this.state.screenerDataset} onChange={e => this.setState({ screenerDataset: e.target.value })}>{datasets.map((f: string) => <option key={f}>{f}</option>)}</select><small className="field-help">Choose a stock_scan_*.csv file with one timestamped decision snapshot per row. The screener produces candidates only, not orders.</small></div>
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
    return <div className="field"><label htmlFor={name}>{label}</label><input id={name} name={name} type={type} value={value} onChange={onChange} {...extra} />{this.fieldHelp(name)}</div>;
  }

  renderDataImport(): any {
    const catalog = this.state.importCatalog || {};
    const candleSources = (catalog.candle_sources || []).filter((item: AnyMap) => item.supported);
    const instrumentSources = catalog.instrument_sources || [];
    const datasets = catalog.datasets || [];
    const candlePreview = this.state.candlePreview;
    const instrumentPreview = this.state.instrumentPreview;
    const candleSource = candleSources.find((item: AnyMap) => item.file_name === this.state.candleImportSource);
    return <div className="section-content import-page">
      {this.renderContextHelp("data")}
      <div className="import-intro panel"><div className="eyebrow">LOCAL HISTORICAL DATA</div><h2>Import and inspect data</h2><p>Place your own CSV or JSON export directly inside the project's <code>testdata</code> folder, refresh the catalogue, preview it, and then publish a new immutable dataset or normalized instrument master.</p><div className="help-callout">This screen reads local files only. It does not connect to a broker, fetch market data, or upload files to a network service. Previewing never publishes anything.</div></div>

      <section className="panel import-panel"><div className="panel-heading"><div><div className="eyebrow">CANDLE CSV WORKFLOW</div><h2>1. Preview and publish historical candles</h2></div><span className="step-pill">IMMUTABLE DATASET</span></div>
        <div className="field-row">
          <div className="field"><label htmlFor="candleImportSource">Source candle CSV</label><select id="candleImportSource" value={this.state.candleImportSource} onChange={(event: any) => this.setState({ candleImportSource: event.target.value, candlePreview: null })}>{candleSources.map((item: AnyMap) => <option key={item.file_name} value={item.file_name}>{item.file_name} · {item.valid_rows} valid rows · {item.status}</option>)}</select><small className="field-help">Only candle CSV files recognised in testdata are selectable. Copy new files there using your file manager or terminal, then refresh the catalogue.</small></div>
          <div className="field"><label htmlFor="candleTimestampConvention">Source timestamp meaning</label><select id="candleTimestampConvention" value={this.state.candleTimestampConvention} onChange={(event: any) => this.setState({ candleTimestampConvention: event.target.value, candlePreview: null })}><option value="start">Timestamp marks candle start</option><option value="end">Timestamp marks candle end</option></select><small className="field-help">Choose the source vendor's convention. Trading Gate stores normalized candle-start timestamps.</small></div>
        </div>
        <div className="field"><label htmlFor="candleDatasetName">New dataset name</label><input id="candleDatasetName" value={this.state.candleDatasetName} onChange={(event: any) => this.setState({ candleDatasetName: event.target.value })} placeholder="example-stock-daily-v1"/><small className="field-help">Use letters, numbers, dots, underscores or hyphens. Existing dataset names cannot be replaced.</small></div>
        <div className="import-actions"><button className="run-button" type="button" disabled={this.state.busy || !this.state.candleImportSource} onClick={this.previewCandleImport}>{this.state.busy ? "Working…" : "Preview CSV"}</button><button className="secondary-action" type="button" disabled={this.state.busy || !this.state.candlePreview?.ready_to_publish} onClick={this.publishCandleImport}>Publish immutable dataset</button><button className="text-action" type="button" disabled={this.state.importCatalogLoading || this.state.busy} onClick={this.loadImportCatalog}>Refresh catalogue</button></div>
        {candleSource && <p className="form-footnote">Catalogue status: <b>{candleSource.status}</b> · {candleSource.rows_read} source rows · {candleSource.issue_count} row issues · {candleSource.gap_count} gap ranges.</p>}
        {candlePreview && <div className="import-result"><div className="import-result-heading"><b>Preview result · {candlePreview.source_file}</b><span className={`result-badge ${candlePreview.ready_to_publish ? "pass" : "idle"}`}>{candlePreview.ready_to_publish ? "READY TO PUBLISH" : "BLOCKED"}</span></div><div className="import-stats"><div><span>Rows read</span><b>{candlePreview.source_report?.rows_read ?? 0}</b></div><div><span>Valid rows</span><b>{candlePreview.source_report?.valid_rows ?? 0}</b></div><div><span>Duplicates</span><b>{candlePreview.source_report?.duplicate_candles ?? 0}</b></div><div><span>Gap ranges</span><b>{(candlePreview.source_report?.missing_intervals || []).length}</b></div></div><p><b>Instruments:</b> {(candlePreview.source_report?.instruments || []).join(", ") || "—"} · <b>Intervals:</b> {(candlePreview.source_report?.intervals || []).join(", ") || "—"}</p><p><b>Source SHA-256:</b> <code>{candlePreview.source_sha256}</code></p>{(candlePreview.publish_warnings || []).map((warning: string, i: number) => <div className="import-warning" key={i}>Review: {warning}</div>)}{(candlePreview.blocking_reasons || []).map((reason: string, i: number) => <div className="error-guidance" key={i}>{reason}</div>)}{(candlePreview.source_report?.issues || []).length > 0 && <details><summary>View row validation issues ({candlePreview.source_report.issues.length})</summary><ul className="import-issue-list">{candlePreview.source_report.issues.slice(0, 20).map((issue: AnyMap, i: number) => <li key={i}>Row {issue.row} · {issue.code}: {issue.message}</li>)}</ul></details>}<div className="table-wrap"><table><thead><tr><th>Instrument</th><th>Interval</th><th>Timestamp</th><th>Open</th><th>High</th><th>Low</th><th>Close</th><th>Volume</th></tr></thead><tbody>{(candlePreview.sample || []).map((candle: AnyMap, i: number) => <tr key={i}><td>{candle.instrument}</td><td>{candle.interval}</td><td>{time(candle.timestamp)}</td><td>{candle.open}</td><td>{candle.high}</td><td>{candle.low}</td><td>{candle.close}</td><td>{candle.volume}</td></tr>)}</tbody></table></div></div>}
      </section>

      <section className="panel import-panel"><div className="panel-heading"><div><div className="eyebrow">INSTRUMENT MASTER MAPPING</div><h2>2. Preview and publish normalized instruments</h2></div><span className="step-pill">READ-ONLY SOURCE</span></div>
        <div className="field-row"><div className="field"><label htmlFor="instrumentImportProvider">Source format</label><select id="instrumentImportProvider" value={this.state.instrumentImportProvider} onChange={(event: any) => this.setState({ instrumentImportProvider: event.target.value, instrumentPreview: null, instrumentImportSource: event.target.value === "angelone" ? "angel_scrip_master_fixture.json" : "zerodha_instruments_fixture.csv" })}><option value="zerodha">Zerodha instruments CSV</option><option value="angelone">Angel One scrip master JSON</option></select></div><div className="field"><label htmlFor="instrumentImportSource">Local master file</label><select id="instrumentImportSource" value={this.state.instrumentImportSource} onChange={(event: any) => this.setState({ instrumentImportSource: event.target.value, instrumentPreview: null })}>{instrumentSources.filter((name: string) => this.state.instrumentImportProvider === "angelone" ? name.toLowerCase().endsWith(".json") : name.toLowerCase().endsWith(".csv")).map((name: string) => <option key={name}>{name}</option>)}</select></div></div>
        <div className="field-row"><div className="field"><label htmlFor="instrumentDefaultUnderlying">Default underlying (when source is blank)</label><input id="instrumentDefaultUnderlying" value={this.state.instrumentDefaultUnderlying} onChange={(event: any) => this.setState({ instrumentDefaultUnderlying: event.target.value.toUpperCase() })}/><small className="field-help">Used only for option rows whose source file does not provide an underlying name. It does not add or enable any trading capability.</small></div><div className="field"><label htmlFor="instrumentOutputName">Normalized master output name</label><input id="instrumentOutputName" value={this.state.instrumentOutputName} onChange={(event: any) => this.setState({ instrumentOutputName: event.target.value })}/><small className="field-help">Published under output/instruments as a new CSV. Existing files are never overwritten.</small></div></div>
        <div className="import-actions"><button className="run-button" type="button" disabled={this.state.busy || !this.state.instrumentImportSource} onClick={this.previewInstrumentImport}>Preview instrument mapping</button><button className="secondary-action" type="button" disabled={this.state.busy || !instrumentPreview?.total_mapped} onClick={this.publishInstrumentImport}>Publish normalized master</button></div>
        {instrumentPreview && <div className="import-result"><div className="import-result-heading"><b>Mapping preview · {instrumentPreview.source_file}</b><span className="result-badge pass">{instrumentPreview.total_mapped} MAPPED</span></div><div className="import-stats"><div><span>Source rows</span><b>{instrumentPreview.report?.rows_read}</b></div><div><span>Mapped rows</span><b>{instrumentPreview.report?.imported}</b></div><div><span>Skipped unsupported</span><b>{instrumentPreview.report?.skipped_unsupported}</b></div><div><span>Provider</span><b>{instrumentPreview.provider}</b></div></div><p>Provider-specific fields are normalized into Trading Gate's shared instrument schema. Unsupported rows are skipped, not guessed.</p><div className="table-wrap"><table><thead><tr><th>Symbol</th><th>Type</th><th>Exchange</th><th>Segment</th><th>Token</th><th>Underlying</th><th>Expiry</th><th>Strike</th><th>Lot size</th><th>Tick size</th></tr></thead><tbody>{(instrumentPreview.sample || []).map((item: AnyMap, i: number) => <tr key={i}><td>{item.trading_symbol}</td><td>{item.type}</td><td>{item.exchange}</td><td>{item.segment}</td><td>{item.token}</td><td>{item.underlying || "—"}</td><td>{item.expiry || "—"}</td><td>{item.strike || "—"}</td><td>{item.lot_size}</td><td>{item.tick_size}</td></tr>)}</tbody></table></div></div>}
        <p className="form-footnote">The normalized master is stored separately. Publishing it does not automatically replace the active dashboard master in testdata.</p>
      </section>

      <section className="panel import-panel"><div className="panel-heading"><div><div className="eyebrow">IMPORTED DATASET DISCOVERY</div><h2>3. Existing immutable datasets</h2></div><button className="text-action" type="button" onClick={this.loadImportCatalog}>Refresh</button></div>
        {this.state.importCatalogLoading && <p className="form-footnote">Reading local import catalogue…</p>}
        <div className="table-wrap"><table><thead><tr><th>Dataset</th><th>Rows</th><th>Instruments</th><th>Intervals</th><th>Integrity</th><th>Dataset ID</th></tr></thead><tbody>{datasets.length ? datasets.map((item: AnyMap) => <tr key={item.name}><td>{item.name}</td><td>{item.rows}</td><td>{(item.instruments || []).join(", ")}</td><td>{(item.intervals || []).join(", ")}</td><td><span className={`result-badge ${item.integrity === "PASS" ? "pass" : "idle"}`}>{item.integrity}</span></td><td><code>{item.dataset_id}</code></td></tr>) : <tr><td colSpan={6} className="empty-row">No imported candle datasets found. Preview and publish one above.</td></tr>}</tbody></table></div>
        <p className="form-footnote">Imported candle datasets are stored under <code>output/datasets</code> and discovered here. Existing dashboard simulation selectors still use CSV files directly inside <code>testdata</code>; use the CLI research pipeline for immutable dataset directories.</p>
      </section>
    </div>;
  }

  renderDataQuality(): any {
    const catalog = this.state.qualityCatalog || {};
    const datasets = catalog.datasets || [];
    const calendars = catalog.calendars || [];
    const sources = catalog.sources || [];
    const result = this.state.qualityReport;
    const report = result?.report;
    const status = report?.certification_status || "";
    return <div className="section-content import-page">
      {this.renderContextHelp("quality")}
      <div className="import-intro panel"><div className="eyebrow">HISTORICAL DATA QUALITY</div><h2>Assess an immutable dataset</h2><p>Check dataset integrity, historical depth, exchange-calendar coverage, OHLCV validity and important data limitations before research.</p><div className="help-callout">A quality report is evidence only. It does not approve a dataset or establish strategy validity. Corporate-action and adjusted-price treatment remains unknown unless supported by separate evidence.</div></div>
      <section className="panel import-panel">
        <div className="panel-heading"><div><div className="eyebrow">DATA QUALITY ASSESSMENT</div><h2>1. Select dataset and evidence</h2></div><span className="step-pill">READ-ONLY CHECK</span></div>
        <div className="field-row">
          <div className="field"><label htmlFor="qualityDatasetName">Immutable dataset</label><select id="qualityDatasetName" value={this.state.qualityDatasetName} onChange={(event: any) => this.setState({ qualityDatasetName: event.target.value, qualityReport: null })}><option value="">Select a dataset</option>{datasets.map((item: AnyMap) => <option key={item.name} value={item.name}>{item.name} · {item.rows} rows · {item.integrity}</option>)}</select><small className="field-help">Only datasets already published under output/datasets are assessed. Source CSV files in testdata are not assessed directly.</small></div>
          <div className="field"><label htmlFor="qualityCalendarFile">Exchange calendar</label><select id="qualityCalendarFile" value={this.state.qualityCalendarFile} onChange={(event: any) => this.setState({ qualityCalendarFile: event.target.value, qualityReport: null })}><option value="">No calendar (coverage not assessed)</option>{calendars.map((name: string) => <option key={name} value={name}>{name}</option>)}</select><small className="field-help">The calendar defines expected trading sessions and intraday candle times. Synthetic calendars are demonstrations, not official exchange records.</small></div>
        </div>
        <div className="field"><label htmlFor="qualitySourceFile">Original source CSV (optional)</label><select id="qualitySourceFile" value={this.state.qualitySourceFile} onChange={(event: any) => this.setState({ qualitySourceFile: event.target.value, qualityReport: null })}><option value="">Do not compare source bytes</option>{sources.map((name: string) => <option key={name} value={name}>{name}</option>)}</select><small className="field-help">When selected, its SHA-256 is compared with the source hash recorded in the dataset manifest. Matching bytes do not prove the publisher is authoritative.</small></div>
        <div className="import-actions"><button className="run-button" type="button" disabled={this.state.busy || this.state.qualityCatalogLoading || !this.state.qualityDatasetName} onClick={this.runQualityCertification}>Run quality assessment</button><button className="text-action" type="button" disabled={this.state.qualityCatalogLoading || this.state.busy} onClick={this.loadQualityCatalog}>Refresh catalogue</button></div>
        {!this.state.qualityCatalog && <p className="form-footnote">Load the catalogue to discover immutable datasets and locally supplied exchange calendars.</p>}
        {this.state.qualityCatalogLoading && <p className="form-footnote">Loading local quality catalogue…</p>}
      </section>
      {report && <section className="panel import-panel">
        <div className="panel-heading"><div><div className="eyebrow">CERTIFICATION RESULT</div><h2>{report.dataset_id || this.state.qualityDatasetName}</h2></div><span className={`result-badge ${status === "QUALITY_CHECKS_PASS_WITH_LIMITATIONS" ? "pass" : "idle"}`}>{status}</span></div>
        <div className="import-stats"><div><span>Integrity</span><b>{report.integrity_status}</b></div><div><span>Registry</span><b>{report.registry_status}</b></div><div><span>Instruments</span><b>{report.instrument_count}</b></div><div><span>Series</span><b>{report.series_count}</b></div><div><span>Calendar</span><b>{report.calendar_status}</b></div><div><span>Minimum daily bars</span><b>{report.minimum_daily_bars}</b></div></div>
        <div className="help-callout"><b>Research eligibility: {report.research_eligibility}</b><br/>This report does not replace the research approval gate. The existing 200 daily bars per instrument requirement is unchanged.</div>
        <h3>Instrument-level assessment</h3><div className="table-wrap"><table><thead><tr><th>Instrument</th><th>Daily bars</th><th>Depth</th><th>Daily coverage</th><th>Missing sessions</th><th>Assessment</th></tr></thead><tbody>{(report.instruments || []).map((item: AnyMap) => <tr key={item.instrument}><td>{item.instrument}</td><td>{item.daily_bars}</td><td>{item.historical_depth_status}</td><td>{item.daily_coverage_status}</td><td>{item.missing_sessions}</td><td>{item.assessment}</td></tr>)}</tbody></table></div>
        <h3>Interval-level coverage and OHLCV summary</h3><div className="table-wrap"><table><thead><tr><th>Instrument</th><th>Interval</th><th>Bars</th><th>Zero volume</th><th>Expected</th><th>Missing</th><th>Coverage</th><th>Status</th></tr></thead><tbody>{(report.series || []).map((item: AnyMap, i: number) => <tr key={`${item.instrument}-${item.interval}-${i}`}><td>{item.instrument}</td><td>{item.interval}</td><td>{item.bars}</td><td>{item.zero_volume_bars}</td><td>{item.expected_bars || "—"}</td><td>{item.missing_bars || 0}</td><td>{item.coverage_percent ? `${item.coverage_percent.toFixed(2)}%` : "—"}</td><td>{item.coverage_status}</td></tr>)}</tbody></table></div>
        <h3>Corporate actions and adjusted prices</h3><div className="error-guidance"><b>{report.corporate_actions?.status} · Adjusted prices: {report.corporate_actions?.adjusted_price_status}</b><p>Splits, bonuses, rights issues and dividends are not verified by the candle file alone. Treat long-history price comparisons as limited until adjustment evidence is independently reviewed.</p></div>
        {(report.issues || []).length > 0 && <div className="compat-group"><h3>Issues</h3><ul className="import-issue-list">{report.issues.map((item: AnyMap, i: number) => <li key={i}>{item.severity} · {item.code}: {item.detail}</li>)}</ul></div>}
        {(report.warnings || []).length > 0 && <div className="compat-group"><h3>Warnings</h3><ul className="import-issue-list">{report.warnings.map((item: string, i: number) => <li key={i}>{item}</li>)}</ul></div>}
        {(report.limitations || []).length > 0 && <details><summary>Read all limitations</summary><ul className="import-issue-list">{report.limitations.map((item: string, i: number) => <li key={i}>{item}</li>)}</ul></details>}
        <p className="form-footnote">Saved report: <code>{result.report_path}</code> · SHA-256: <code>{report.report_sha256}</code></p>
      </section>}
    </div>;
  }

  renderMarketData(): any {
    const page = this.state.marketDataPage;
    const items: AnyMap[] = page?.items || [];
    const latest = page?.latest_received_at ? new Date(page.latest_received_at) : null;
    const ageSeconds = latest && !Number.isNaN(latest.getTime()) ? Math.max(0, Math.floor((Date.now() - latest.getTime()) / 1000)) : null;
    const latestAge = ageSeconds == null ? "No persisted events" : ageSeconds < 60 ? `${ageSeconds}s ago` : ageSeconds < 3600 ? `${Math.floor(ageSeconds / 60)}m ago` : `${Math.floor(ageSeconds / 3600)}h ago`;
    const price = (value: any) => value == null ? "—" : `₹${Number(value).toLocaleString("en-IN", { minimumFractionDigits: 2, maximumFractionDigits: 4 })}`;
    const start = page && page.total > 0 ? page.offset + 1 : 0;
    const end = page ? Math.min(page.offset + items.length, page.total) : 0;
    return <div className="section-content">
      {this.renderContextHelp("market")}
      <section className="panel market-data-intro">
        <div className="panel-heading"><div><div className="eyebrow">POSTGRESQL · READ ONLY</div><h2>Persisted market events</h2></div><span className="step-pill">DATABASE RECORDS</span></div>
        <p>Browse normalized quote events stored in the Trading Gate PostgreSQL database. This screen reads existing records only; it does not request live prices or contact a market-data provider.</p>
        <div className="help-callout">To create demonstration records, start PostgreSQL and run <code>go run ./cmd/tgsynthstream --symbols INFY,RELIANCE,TCS --ticks 5 --interval 250ms</code> from another terminal. The provider label will be <code>synthetic-stream</code>.</div>
      </section>
      <section className="metrics">
        <article className="metric-card"><div className="metric-top"><span>Matching events</span><span className="metric-icon">▤</span></div><strong>{page ? page.total : "—"}</strong><small>Current filters</small></article>
        <article className="metric-card"><div className="metric-top"><span>Known providers</span><span className="metric-icon">⌁</span></div><strong>{page?.providers?.length ?? "—"}</strong><small>In persisted event history</small></article>
        <article className="metric-card"><div className="metric-top"><span>Known instruments</span><span className="metric-icon">◈</span></div><strong>{page?.instruments?.length ?? "—"}</strong><small>In persisted event history</small></article>
        <article className="metric-card"><div className="metric-top"><span>Latest received</span><span className="metric-icon">◷</span></div><strong className="market-age">{latestAge}</strong><small>{page?.latest_received_at ? time(page.latest_received_at) : "No timestamp available"}</small></article>
      </section>
      <section className="panel market-filter-panel">
        <div className="panel-heading"><div><div className="eyebrow">FILTERS</div><h2>Find stored events</h2></div><button type="button" className="text-action" disabled={this.state.marketDataLoading} onClick={() => this.loadMarketEvents(0)}>Refresh</button></div>
        <div className="field-row">
          <div className="field"><label htmlFor="marketProvider">Provider</label><select id="marketProvider" value={this.state.marketProviderFilter} onChange={event => this.setState({ marketProviderFilter: event.target.value })}><option value="">All providers</option>{(page?.providers || []).map((provider: string) => <option key={provider} value={provider}>{provider}</option>)}</select></div>
          <div className="field"><label htmlFor="marketInstrument">Instrument</label><select id="marketInstrument" value={this.state.marketInstrumentFilter} onChange={event => this.setState({ marketInstrumentFilter: event.target.value })}><option value="">All instruments</option>{(page?.instruments || []).map((instrument: string) => <option key={instrument} value={instrument}>{instrument}</option>)}</select></div>
        </div>
        <div className="import-actions"><button className="run-button" type="button" disabled={this.state.marketDataLoading} onClick={() => this.loadMarketEvents(0)}>{this.state.marketDataLoading ? "Loading database records…" : "Apply filters"}</button><button className="text-action" type="button" disabled={this.state.marketDataLoading} onClick={() => { this.setState({ marketProviderFilter: "", marketInstrumentFilter: "" }); this.loadMarketEvents(0, "", ""); }}>Clear filters</button></div>
      </section>
      <section className="panel market-events-panel">
        <div className="panel-heading"><div><div className="eyebrow">NORMALIZED QUOTE EVENTS</div><h2>Event history</h2></div><span className="step-pill">READ ONLY</span></div>
        {this.state.marketDataLoading && <p className="form-footnote">Loading records from PostgreSQL…</p>}
        {!this.state.marketDataLoading && !page && <div className="empty-state"><b>Market event history is not available yet.</b><p>Confirm PostgreSQL is running, <code>TRADING_GATE_DATABASE_URL</code> points to the Trading Gate database, and the schema migration has been applied. Start the dashboard with <code>go run ./cmd/tgweb --require-database</code>, then refresh.</p></div>}
        {!this.state.marketDataLoading && page && items.length === 0 && <div className="empty-state"><b>No matching market events.</b><p>Run the synthetic stream command or clear the filters to inspect other persisted records.</p></div>}
        {page && items.length > 0 && <div className="compat-group">
          <div className="table-wrap"><table><thead><tr><th>ID</th><th>Provider</th><th>Instrument</th><th>Type</th><th>Last price</th><th>Bid</th><th>Ask</th><th>Exchange time</th><th>Received time</th></tr></thead><tbody>{items.map((item: AnyMap) => <tr key={item.id}><td>{item.id}</td><td>{item.provider}</td><td><b>{item.instrument}</b></td><td>{item.event_type}</td><td>{price(item.last_price)}</td><td>{price(item.bid)}</td><td>{price(item.ask)}</td><td>{time(item.exchange_time)}</td><td>{time(item.received_at)}</td></tr>)}</tbody></table></div>
          <div className="market-pagination"><span>Showing {start}–{end} of {page.total}</span><div><button type="button" className="secondary-button" disabled={this.state.marketDataLoading || page.offset === 0} onClick={() => this.loadMarketEvents(Math.max(0, page.offset - page.limit))}>Previous</button><button type="button" className="secondary-button" disabled={this.state.marketDataLoading || !page.has_more} onClick={() => this.loadMarketEvents(page.offset + page.limit)}>Next</button></div></div>
        </div>}
        <p className="form-footnote">Exchange time is the event timestamp supplied by the provider. Received time is when Trading Gate persisted the event. The latest timestamp is not a live-feed health guarantee.</p>
      </section>
      <section className="panel candle-builder-panel">
        <div className="panel-heading"><div><div className="eyebrow">PERSISTED EVENT AGGREGATION</div><h2>Build quote-snapshot candles</h2></div><span className="step-pill">CLOSED BUCKETS ONLY</span></div>
        <p>Build immutable 1m, 5m or 15m OHLC snapshots from stored last-price events. This is not trade-price OHLC and does not create traded volume. An open interval is deferred until its end time has passed.</p>
        <div className="field-row candle-builder-grid">
          <div className="field"><label htmlFor="candleProvider">Provider</label><select id="candleProvider" value={this.state.marketCandleProvider} onChange={event => this.setState({ marketCandleProvider: event.target.value, marketCandlePage: null })}><option value="">Select provider</option>{(page?.providers || []).map((provider: string) => <option key={provider} value={provider}>{provider}</option>)}</select></div>
          <div className="field"><label htmlFor="candleInstrument">Instrument</label><select id="candleInstrument" value={this.state.marketCandleInstrument} onChange={event => this.setState({ marketCandleInstrument: event.target.value, marketCandlePage: null })}><option value="">Select instrument</option>{(page?.instruments || []).map((instrument: string) => <option key={instrument} value={instrument}>{instrument}</option>)}</select></div>
          <div className="field"><label htmlFor="candleInterval">Interval</label><select id="candleInterval" value={this.state.marketCandleInterval} onChange={event => this.setState({ marketCandleInterval: event.target.value, marketCandlePage: null })}><option value="1m">1 minute</option><option value="5m">5 minutes</option><option value="15m">15 minutes</option></select></div>
          <div className="field"><label htmlFor="candleFrom">From (local time)</label><input id="candleFrom" type="datetime-local" value={this.state.marketCandleFrom} onChange={event => this.setState({ marketCandleFrom: event.target.value })}/></div>
          <div className="field"><label htmlFor="candleTo">To (exclusive, local time)</label><input id="candleTo" type="datetime-local" value={this.state.marketCandleTo} onChange={event => this.setState({ marketCandleTo: event.target.value })}/></div>
        </div>
        <div className="help-callout"><b>Volume limitation:</b> stored quote events contain last price, not traded quantity. Derived candles store volume as 0 with status <code>UNAVAILABLE</code>. Do not use these candles for volume-based research or treat them as exchange trade candles. Use aligned From/To times and a maximum range of 31 days.</div>
        <div className="import-actions"><button type="button" className="run-button" disabled={this.state.marketCandleBuilding || this.state.marketCandleLoading || !this.state.marketCandleProvider || !this.state.marketCandleInstrument} onClick={() => this.buildQuoteCandles()}>{this.state.marketCandleBuilding ? "Building closed candles…" : "Build candles from stored events"}</button><button type="button" className="text-action" disabled={this.state.marketCandleLoading || !this.state.marketCandleProvider || !this.state.marketCandleInstrument} onClick={() => this.loadQuoteCandles()}>{this.state.marketCandleLoading ? "Loading…" : "Refresh candles"}</button></div>
        {this.state.marketCandleReport && <div className="import-stats"><div><span>Source events</span><b>{this.state.marketCandleReport.events_read}</b></div><div><span>Created</span><b>{this.state.marketCandleReport.candles_created}</b></div><div><span>Already present</span><b>{this.state.marketCandleReport.candles_already_present}</b></div><div><span>Open buckets deferred</span><b>{this.state.marketCandleReport.pending_buckets}</b></div><div><span>Source kind</span><b>{this.state.marketCandleReport.source_kind}</b></div><div><span>Volume</span><b>{this.state.marketCandleReport.volume_status}</b></div></div>}
      </section>
      <section className="panel quote-candles-panel">
        <div className="panel-heading"><div><div className="eyebrow">POSTGRESQL · DERIVED DATA</div><h2>Persisted quote-snapshot candles</h2></div><span className="step-pill">READ ONLY</span></div>
        {!this.state.marketCandlePage && <div className="empty-state"><b>No candle list loaded.</b><p>Choose a provider and instrument, then select Refresh candles or build candles from stored events.</p></div>}
        {this.state.marketCandlePage && (this.state.marketCandlePage.items || []).length === 0 && <div className="empty-state"><b>No persisted candles for this selection.</b><p>Build candles from a closed range of stored quote events first.</p></div>}
        {this.state.marketCandlePage && (this.state.marketCandlePage.items || []).length > 0 && <div className="table-wrap"><table><thead><tr><th>Interval start</th><th>Open</th><th>High</th><th>Low</th><th>Close</th><th>Volume</th><th>Volume status</th><th>Source events</th><th>Final</th></tr></thead><tbody>{(this.state.marketCandlePage.items || []).map((item: AnyMap) => <tr key={item.id}><td>{time(item.candle_start)}</td><td>{price(item.open)}</td><td>{price(item.high)}</td><td>{price(item.low)}</td><td>{price(item.close)}</td><td>{item.volume}</td><td>{item.volume_status}</td><td>{item.source_event_count}</td><td>{item.is_final ? "YES" : "NO"}</td></tr>)}</tbody></table></div>}
        <p className="form-footnote">Source: quote snapshots. These bars summarise observed last prices, not guaranteed trade OHLC. Volume remains unavailable. Existing candle identities are never silently replaced.</p>
      </section>
    </div>;
  }

  renderOverview(): any {
    const cfg = this.state.config;
    return <div className="section-content">
      {this.renderContextHelp("overview")}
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
            <button className="module-card" onClick={() => { this.setState({ activeTab: "data" }); this.loadImportCatalog(); }}><span className="module-icon">⇧</span><span><b>Historical data import</b><small>Preview candle CSVs, map local instrument masters and discover immutable datasets.</small></span><span className="module-arrow">→</span></button>
            <button className="module-card" onClick={() => { this.setState({ activeTab: "quality" }); this.loadQualityCatalog(); }}><span className="module-icon">✓</span><span><b>Historical data quality</b><small>Assess integrity, instrument coverage, candle consistency and adjustment limitations.</small></span><span className="module-arrow">→</span></button>
            <button className="module-card" onClick={() => { this.setState({ activeTab: "market" }); this.loadMarketEvents(0); }}><span className="module-icon">◉</span><span><b>Persisted market data</b><small>Inspect normalized quote events stored in PostgreSQL.</small></span><span className="module-arrow">→</span></button>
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
      {this.renderContextHelp("simulation")}
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">HISTORICAL TEST</div><h2>Configure paper simulation</h2></div><span className="step-pill">OFFLINE</span></div>
          <form onSubmit={this.runSimulation}>
            <div className="field"><label htmlFor="dataset">Historical candle dataset</label><select id="dataset" name="dataset" value={form.dataset} onChange={this.updateSimulation}>{(cfg?.datasets || []).map((file: string) => <option key={file} value={file}>{file}</option>)}</select>{this.fieldHelp("dataset")}</div>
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
      {this.renderContextHelp("decision")}
      <div className="workspace-grid">
        <section className="panel form-panel"><div className="panel-heading"><div><div className="eyebrow">EXISTING STOCK RULES</div><h2>Evaluate 15:10 IST decision</h2></div><span className="step-pill">DIAGNOSTIC</span></div>
          <form onSubmit={this.runDecision}>
            {<div className="field"><label htmlFor="instrument">Cash-equity instrument</label><select id="instrument" name="instrument" value={`${form.provider}|${form.exchange}|${form.segment}|${form.instrument}`} onChange={this.updateDecisionInstrument}>{(cfg?.instruments || []).map((item: AnyMap) => <option key={`${item.provider}|${item.exchange}|${item.segment}|${item.trading_symbol}`} value={`${item.provider}|${item.exchange}|${item.segment}|${item.trading_symbol}`}>{item.trading_symbol} · {item.exchange}</option>)}</select><small className="field-help">The local instrument master supplies this identity. Only supported cash-equity instruments are shown.</small></div>}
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
          {[['overview', '◫', 'Overview'], ['simulation', '◷', 'Paper simulation'], ['decision', '⌖', 'Stock decision'], ['screener', '⌕', 'Stock screener'], ['backtest', '↗', 'Stock backtest'], ['data', '⇧', 'Data import'], ['quality', '✓', 'Data quality'], ['market', '◉', 'Market data'], ['help', '?', 'Help & guide']].map(([id, icon, label]) => <button key={id} type="button" className={`nav-item ${tab === id ? 'active' : ''}`} aria-current={tab === id ? 'page' : undefined} aria-controls="main-content" onClick={() => { this.setState({ activeTab: id, error: '', success: '' }); if (id === "quality") this.loadQualityCatalog(); if (id === "market") this.loadMarketEvents(0); }}><span aria-hidden="true">{icon}</span>{label}</button>)}
        </nav>
        <div className="sidebar-bottom"><div className="mode-dot"></div><div><b>Offline environment</b><small>No broker connection</small></div></div>
      </aside>
      <main className="main" id="main-content" tabIndex={-1}>
        <header className="topbar"><div><div className="eyebrow">LOCAL DEVELOPMENT / V0.59.1</div><h1>{tab === 'overview' ? 'Research dashboard' : tab === 'simulation' ? 'Paper simulation' : tab === 'screener' ? 'Historical stock screener' : tab === 'backtest' ? 'Stock strategy backtest' : tab === 'data' ? 'Historical data import' : tab === 'quality' ? 'Historical data quality' : tab === 'market' ? 'Persisted market data' : tab === 'help' ? 'Help & guide' : 'Stock decision evaluator'}</h1></div><div className="top-status" role="status" aria-live="polite"><span className={`pulse ${this.state.connected ? 'connected' : 'disconnected'}`} aria-hidden="true"></span><span>{this.state.connected ? 'Local Go engine connected' : this.state.configLoading ? 'Connecting to local engine…' : 'Local Go engine unavailable'}</span>{!this.state.connected && !this.state.configLoading && <button type="button" className="retry-button" onClick={() => window.location.reload()}>Retry</button>}</div></header>
        <section className="notice"><div className="notice-icon">i</div><div><b>Local research environment</b><p>PostgreSQL market events and quote-snapshot candles · historical research · synthetic event capture. No live data or broker connectivity.</p></div><span className="notice-tag">PAPER ONLY</span></section>
        {this.state.error && <div className="compat-group"><div className="error-banner" role="alert" aria-live="assertive">{this.state.error}</div>{this.renderErrorGuidance()}</div>}
        {this.state.success && <div className="success-banner" role="status" aria-live="polite">{this.state.success}</div>}
        {tab === 'overview' ? this.renderOverview() : tab === 'simulation' ? this.renderSimulation() : tab === 'screener' ? this.renderScreener() : tab === 'backtest' ? this.renderStockBacktest() : tab === 'data' ? this.renderDataImport() : tab === 'quality' ? this.renderDataQuality() : tab === 'market' ? this.renderMarketData() : tab === 'help' ? this.renderHelp() : this.renderDecision()}
        <footer>TRADING GATE <span>·</span> React + TypeScript <span>·</span> Gin API <span>·</span> v0.59.1 <span>·</span> <a href="/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf" target="_blank" rel="noreferrer">User manual</a> <span>·</span> Synthetic fixtures are not market data</footer>
      </main>
    </div>;
  }
}

ReactDOM.render(<App />, document.getElementById("root"));
