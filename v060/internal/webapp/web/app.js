"use strict";
const initialSimulation = {
    dataset: "paper_equity_fixture.csv", provider: "fixture", symbol: "RELIANCE", interval: "1m",
    date: "2026-12-18", from: "09:15", to: "09:20", cash: "100000", quantity: "1",
    max_order_value: "0", max_position_value: "0", max_gross_exposure: "0", max_daily_loss: "0"
};
const initialDecision = {
    provider: "fixture", exchange: "NSE", segment: "NSE-EQ", instrument: "RELIANCE", observed_at: "2026-12-18T15:10:05+05:30", current_price: "106",
    previous_day_high: "105", previous_day_low: "99", position_open: false,
    daily_dataset: "stock_ath_daily.csv", weekly_dataset: "stock_ath_weekly.csv", monthly_dataset: "stock_ath_monthly.csv"
};
function money(paise) {
    return new Intl.NumberFormat("en-IN", { style: "currency", currency: "INR", maximumFractionDigits: 2 }).format(Number(paise || 0) / 100);
}
function time(value) {
    if (!value)
        return "—";
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat("en-IN", { dateStyle: "medium", timeStyle: "medium", timeZone: "Asia/Kolkata" }).format(date);
}
function safe(value) { return value == null || value === "" ? "—" : String(value); }
function toDateTimeLocalInput(value) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime()))
        return "";
    const pad = (part) => String(part).padStart(2, "0");
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}
const FIELD_HELP = {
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
async function readAPIResponse(response, operation) {
    const body = await response.text();
    let data = {};
    if (body.trim() !== "") {
        try {
            data = JSON.parse(body);
        }
        catch (_error) {
            throw new Error(`${operation}: server returned an unreadable response (HTTP ${response.status}).`);
        }
    }
    if (!response.ok) {
        const serverMessage = data && typeof data.error === "string" ? data.error.trim() : "";
        throw new Error(serverMessage || `${operation} (HTTP ${response.status}).`);
    }
    if (body.trim() === "")
        throw new Error(`${operation}: server returned an empty response.`);
    return data;
}
class App extends React.Component {
    constructor(props) {
        super(props);
        this.loadImportCatalog = async () => {
            this.setState({ importCatalogLoading: true });
            try {
                const response = await fetch("/api/import/catalog");
                const catalog = await readAPIResponse(response, "Loading local import catalogue failed");
                const supported = (catalog.candle_sources || []).filter((item) => item.supported);
                const instrumentSources = catalog.instrument_sources || [];
                this.setState(previous => {
                    var _a;
                    return ({
                        importCatalog: catalog,
                        importCatalogLoading: false,
                        candleImportSource: supported.some((item) => item.file_name === previous.candleImportSource) ? previous.candleImportSource : (((_a = supported[0]) === null || _a === void 0 ? void 0 : _a.file_name) || ""),
                        instrumentImportSource: instrumentSources.includes(previous.instrumentImportSource) ? previous.instrumentImportSource : (instrumentSources[0] || "")
                    });
                });
            }
            catch (error) {
                this.setState({ importCatalogLoading: false, error: error.message || "Could not load local import catalogue." });
            }
        };
        this.loadMarketEvents = async (offset = this.state.marketOffset, providerFilter = this.state.marketProviderFilter, instrumentFilter = this.state.marketInstrumentFilter) => {
            var _a, _b;
            this.setState({ marketDataLoading: true, error: "", success: "" });
            try {
                const params = new URLSearchParams();
                params.set("limit", "25");
                params.set("offset", String(offset));
                if (providerFilter)
                    params.set("provider", providerFilter);
                if (instrumentFilter)
                    params.set("instrument", instrumentFilter);
                const response = await fetch(`/api/market-data/events?${params.toString()}`);
                const page = await readAPIResponse(response, "Loading persisted market events failed");
                const current = this.state;
                let fromValue = current.marketCandleFrom;
                let toValue = current.marketCandleTo;
                if ((!fromValue || !toValue) && (page.items || []).length > 0) {
                    const timestamps = page.items.map((item) => new Date(item.exchange_time)).filter((item) => !Number.isNaN(item.getTime()));
                    if (timestamps.length > 0) {
                        const earliest = new Date(Math.min(...timestamps.map((item) => item.getTime())));
                        earliest.setSeconds(0, 0);
                        const latest = new Date(Math.max(...timestamps.map((item) => item.getTime())));
                        latest.setSeconds(0, 0);
                        latest.setMinutes(latest.getMinutes() + 1);
                        if (!fromValue)
                            fromValue = toDateTimeLocalInput(earliest.toISOString());
                        if (!toValue)
                            toValue = toDateTimeLocalInput(latest.toISOString());
                    }
                }
                this.setState({
                    marketDataPage: page, marketOffset: offset, marketDataLoading: false,
                    marketCandleProvider: current.marketCandleProvider || providerFilter || ((_a = page.providers) === null || _a === void 0 ? void 0 : _a[0]) || "",
                    marketCandleInstrument: current.marketCandleInstrument || instrumentFilter || ((_b = page.instruments) === null || _b === void 0 ? void 0 : _b[0]) || "",
                    marketCandleFrom: fromValue, marketCandleTo: toValue
                });
            }
            catch (error) {
                this.setState({ marketDataPage: null, marketDataLoading: false, error: error.message || "Could not load persisted market events." });
            }
        };
        this.loadQuoteCandles = async (provider = this.state.marketCandleProvider, instrument = this.state.marketCandleInstrument, interval = this.state.marketCandleInterval) => {
            if (!provider || !instrument || !interval)
                return;
            this.setState({ marketCandleLoading: true });
            try {
                const params = new URLSearchParams({ provider, instrument, interval, limit: "50", offset: "0" });
                const response = await fetch(`/api/market-data/candles?${params.toString()}`);
                const page = await readAPIResponse(response, "Loading persisted candles failed");
                this.setState({ marketCandlePage: page, marketCandleLoading: false });
            }
            catch (error) {
                this.setState({ marketCandlePage: null, marketCandleLoading: false, error: error.message || "Could not load persisted quote candles." });
            }
        };
        this.buildQuoteCandles = async () => {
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
            }
            catch (error) {
                this.setState({ marketCandleBuilding: false, marketCandleReport: error.report || null, error: error.message || "Could not build quote-snapshot candles." });
            }
        };
        this.loadQualityCatalog = async () => {
            this.setState({ qualityCatalogLoading: true });
            try {
                const response = await fetch("/api/quality/catalog");
                const catalog = await readAPIResponse(response, "Loading data-quality catalogue failed");
                this.setState(previous => {
                    var _a, _b, _c;
                    return ({
                        qualityCatalog: catalog,
                        qualityCatalogLoading: false,
                        qualityDatasetName: (catalog.datasets || []).some((item) => item.name === previous.qualityDatasetName) ? previous.qualityDatasetName : (((_b = (_a = catalog.datasets) === null || _a === void 0 ? void 0 : _a[0]) === null || _b === void 0 ? void 0 : _b.name) || ""),
                        qualitySourceFile: (catalog.sources || []).includes(previous.qualitySourceFile) ? previous.qualitySourceFile : "",
                        qualityCalendarFile: (catalog.calendars || []).includes(previous.qualityCalendarFile) ? previous.qualityCalendarFile : (((_c = catalog.calendars) === null || _c === void 0 ? void 0 : _c[0]) || "")
                    });
                });
            }
            catch (error) {
                this.setState({ qualityCatalogLoading: false, error: error.message || "Could not load data-quality catalogue." });
            }
        };
        this.runQualityCertification = async () => {
            var _a;
            this.setState({ busy: true, error: "", success: "", qualityReport: null });
            try {
                const response = await fetch("/api/quality/certify", {
                    method: "POST", headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ dataset_name: this.state.qualityDatasetName, source_file: this.state.qualitySourceFile, calendar_file: this.state.qualityCalendarFile })
                });
                const data = await readAPIResponse(response, "Historical data quality assessment failed");
                this.setState({ qualityReport: data, success: `Quality assessment saved: ${((_a = data.report) === null || _a === void 0 ? void 0 : _a.certification_status) || "report generated"}. This report does not grant research approval.` });
            }
            catch (error) {
                this.setState({ error: error.message || "Historical data quality assessment failed." });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.updateSimulation = (event) => {
            const { name, value } = event.target;
            this.setState(previous => ({ simulationForm: { ...previous.simulationForm, [name]: value } }));
        };
        this.updateDecision = (event) => {
            const { name, value, type, checked } = event.target;
            this.setState(previous => ({ decisionForm: { ...previous.decisionForm, [name]: type === "checkbox" ? checked : value } }));
        };
        this.updateDecisionInstrument = (event) => {
            const [provider, exchange, segment, instrument] = String(event.target.value).split("|");
            this.setState(previous => ({ decisionForm: { ...previous.decisionForm, provider, exchange, segment, instrument } }));
        };
        this.previewCandleImport = async () => {
            this.setState({ busy: true, error: "", success: "", candlePreview: null });
            try {
                const response = await fetch("/api/import/candles/preview", {
                    method: "POST", headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ source_file: this.state.candleImportSource, timestamp_convention: this.state.candleTimestampConvention })
                });
                const preview = await readAPIResponse(response, "Candle CSV preview failed");
                this.setState({ candlePreview: preview, success: preview.ready_to_publish ? "Preview complete. Review every warning before publishing the immutable dataset." : "Preview complete, but this file cannot be published." });
            }
            catch (error) {
                this.setState({ error: error.message || "Candle CSV preview failed." });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.publishCandleImport = async () => {
            var _a;
            this.setState({ busy: true, error: "", success: "", candlePreview: null });
            try {
                const response = await fetch("/api/import/candles/publish", {
                    method: "POST", headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ source_file: this.state.candleImportSource, timestamp_convention: this.state.candleTimestampConvention, dataset_name: this.state.candleDatasetName })
                });
                const data = await readAPIResponse(response, "Publishing candle dataset failed");
                this.setState({ success: `Dataset published: ${((_a = data.result) === null || _a === void 0 ? void 0 : _a.dataset_path) || this.state.candleDatasetName}. Inspect the source report and provenance before research use.` });
                await this.loadImportCatalog();
            }
            catch (error) {
                this.setState({ error: error.message || "Candle dataset publishing failed." });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.previewInstrumentImport = async () => {
            this.setState({ busy: true, error: "", success: "", instrumentPreview: null });
            try {
                const response = await fetch("/api/import/instruments/preview", {
                    method: "POST", headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ provider: this.state.instrumentImportProvider, source_file: this.state.instrumentImportSource, default_underlying: this.state.instrumentDefaultUnderlying })
                });
                const preview = await readAPIResponse(response, "Instrument mapping preview failed");
                this.setState({ instrumentPreview: preview, success: `Mapped ${preview.total_mapped} supported instruments. Review the normalized fields before publishing.` });
            }
            catch (error) {
                this.setState({ error: error.message || "Instrument mapping preview failed." });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.publishInstrumentImport = async () => {
            this.setState({ busy: true, error: "", success: "", instrumentPreview: null });
            try {
                const response = await fetch("/api/import/instruments/publish", {
                    method: "POST", headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ provider: this.state.instrumentImportProvider, source_file: this.state.instrumentImportSource, default_underlying: this.state.instrumentDefaultUnderlying, output_name: this.state.instrumentOutputName })
                });
                const data = await readAPIResponse(response, "Publishing normalized instrument master failed");
                this.setState({ success: `Normalized instrument master created: ${data.output_file}. This does not replace the active dashboard instrument master automatically.` });
                await this.loadImportCatalog();
            }
            catch (error) {
                this.setState({ error: error.message || "Instrument master publishing failed." });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.runSimulation = async (event) => {
            event.preventDefault();
            this.setState({ busy: true, error: "", success: "", simulationReport: null });
            try {
                const form = this.state.simulationForm;
                const response = await fetch("/api/simulate", {
                    method: "POST", headers: { "Content-Type": "application/json" },
                    body: JSON.stringify({ ...form, quantity: Number(form.quantity) })
                });
                const data = await readAPIResponse(response, "Paper simulation failed");
                if (!data.report || !data.report.pipeline)
                    throw new Error("Paper simulation returned an incomplete report.");
                this.setState({ simulationReport: data.report, success: "Paper simulation completed. Review the audit, simulated orders and fills below." });
            }
            catch (error) {
                this.setState({ error: error.message || "Paper simulation failed" });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.runDecision = async (event) => {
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
                if (!data.decision)
                    throw new Error("Stock decision response did not contain a decision.");
                this.setState({ decisionResult: data, success: "Stock decision evaluation completed. This is a diagnostic result, not an order." });
            }
            catch (error) {
                this.setState({ error: error.message || "Stock decision evaluation failed" });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.runScreener = async () => {
            this.setState({ busy: true, error: "", success: "", screenerResult: null });
            try {
                const response = await fetch("/api/stock-screener", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ snapshot_dataset: this.state.screenerDataset, daily_dataset: "stock_ath_daily.csv", weekly_dataset: "stock_ath_weekly.csv", monthly_dataset: "stock_ath_monthly.csv" }) });
                const data = await readAPIResponse(response, "Stock screener failed");
                this.setState({ screenerResult: data, success: `Historical screener completed: ${data.scanned || 0} snapshots evaluated. No orders were generated.` });
            }
            catch (error) {
                this.setState({ error: error.message || "Stock screener failed" });
            }
            finally {
                this.setState({ busy: false });
            }
        };
        this.runStockBacktest = async (event) => {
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
                if (!data.report)
                    throw new Error("Stock strategy backtest returned no report.");
                this.setState({ backtestReport: data.report, success: "Stock strategy backtest completed. Review the session, portfolio, order and fill evidence below." });
            }
            catch (error) {
                this.setState({ error: error.message || "Stock strategy backtest failed" });
            }
            finally {
                this.setState({ busy: false });
            }
        };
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
    fieldHelp(name) {
        const description = FIELD_HELP[name];
        return description ? React.createElement("small", { className: "field-help" }, description) : null;
    }
    renderContextHelp(screen) {
        const guidance = {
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
        if (!item)
            return null;
        return React.createElement("details", { className: "context-help" },
            React.createElement("summary", null,
                React.createElement("span", { className: "context-help-icon", "aria-hidden": "true" }, "?"),
                " Need help with this screen?"),
            React.createElement("div", { className: "context-help-body" },
                React.createElement("b", null, item.title),
                React.createElement("p", null, item.intro),
                React.createElement("ol", null, item.steps.map((step, index) => React.createElement("li", { key: index }, step))),
                React.createElement("a", { href: "#help", onClick: (event) => { event.preventDefault(); this.setState({ activeTab: "help", error: "", success: "" }); } }, "Open the full Help & guide")));
    }
    renderErrorGuidance() {
        if (!this.state.error)
            return null;
        const message = this.state.error.toLowerCase();
        let title = "What to check next";
        let advice = "Read the complete error above, confirm the selected local dataset and inputs, then open Help & guide → Troubleshooting for the relevant workflow.";
        if (message.includes("failed to fetch") || message.includes("local go engine") || message.includes("loading dashboard configuration")) {
            title = "The dashboard cannot reach the local Go server";
            advice = "Start the application with `go run ./cmd/tgweb` from the directory containing go.mod. Keep that terminal running and open http://127.0.0.1:8090 in the browser. Then use Retry.";
        }
        else if (message.includes("cross-origin") || message.includes("http 403")) {
            title = "Open the dashboard from its local address";
            advice = "Use http://127.0.0.1:8090 in the same browser tab. Do not open index.html as a file or access the dashboard through a different host name.";
        }
        else if (message.includes("dataset") || message.includes("no such file") || message.includes("not found")) {
            title = "Check the selected historical file";
            advice = "Confirm the CSV exists directly inside the project's testdata directory, is listed in the selector, and contains the instrument, interval and dates requested by this screen.";
        }
        else if (message.includes("http 422") || message.includes("audit") || message.includes("incomplete") || message.includes("missing")) {
            title = "The input data did not pass validation";
            advice = "Read the audit findings and compare the file with the expected exchange sessions and candle timestamps. A technically readable file can still have incomplete coverage; do not bypass the approval gate.";
        }
        else if (message.includes("http 400") || message.includes("invalid request") || message.includes("required")) {
            title = "Check the form values";
            advice = "Check required fields, numeric values, date format, time-zone offset and the exact dataset filename. Correct the input and submit again.";
        }
        return React.createElement("div", { className: "error-guidance" },
            React.createElement("b", null, title),
            React.createElement("p", null, advice),
            React.createElement("button", { type: "button", onClick: () => this.setState({ activeTab: "help", error: "", success: "" }) }, "Open Help & guide"));
    }
    renderHelp() {
        return React.createElement("div", { className: "section-content help-page" },
            React.createElement("section", { className: "help-hero panel" },
                React.createElement("div", { className: "eyebrow" }, "USER GUIDE \u00B7 V0.59.1"),
                React.createElement("h2", null, "Learn how to use Trading Gate"),
                React.createElement("p", null, "Plain-language guidance for the dashboard, historical data, paper simulations, reports and common problems."),
                React.createElement("div", { className: "help-links" },
                    React.createElement("a", { className: "run-button help-link-button", href: "/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf", target: "_blank", rel: "noreferrer" }, "Open complete PDF manual"),
                    React.createElement("a", { className: "secondary-link", href: "/manual/Trading_Gate_v0.53_Complete_User_Manual.docx", download: true }, "Download editable Word manual")),
                React.createElement("p", { className: "help-note" }, "The full manual was written for v0.53. This page adds later PostgreSQL, market-event and quote-snapshot candle guidance. Some screenshots or labels in the manual may differ slightly from this release.")),
            React.createElement("section", { className: "panel help-section" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "QUICK START"),
                        React.createElement("h2", null, "Start the application"))),
                React.createElement("ol", { className: "help-steps" },
                    React.createElement("li", null,
                        "Open a terminal in the v0.59.1 project directory that contains ",
                        React.createElement("code", null, "go.mod"),
                        "."),
                    React.createElement("li", null,
                        "Run ",
                        React.createElement("code", null, "go run ./cmd/tgweb"),
                        " and keep the terminal open."),
                    React.createElement("li", null,
                        "Open ",
                        React.createElement("a", { href: "http://127.0.0.1:8090" }, "http://127.0.0.1:8090"),
                        " in your browser."),
                    React.createElement("li", null,
                        "Check that the top-right status says ",
                        React.createElement("b", null, "Local Go engine connected"),
                        ".")),
                React.createElement("div", { className: "help-callout" }, "Use local historical CSV files only. The dashboard is offline and paper-only. It has no manual Buy/Sell ticket and no broker order connection.")),
            React.createElement("section", { className: "panel help-section" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "WHICH SCREEN?"),
                        React.createElement("h2", null, "Dashboard screen guide"))),
                React.createElement("div", { className: "help-card-grid" },
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Overview"),
                        React.createElement("p", null, "Check local server status, recognised dataset count and available cash-equity instruments. The count does not certify data completeness.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Paper simulation"),
                        React.createElement("p", null, "Run the causal close-momentum demonstration on a historical candle file. Inspect the audit, simulated orders, fills, positions and descriptive metrics.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Stock decision"),
                        React.createElement("p", null, "Evaluate one 15:10 IST snapshot against existing ATH and previous-day rules. This is diagnostic only; no order is created.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Stock screener"),
                        React.createElement("p", null, "Evaluate a batch of stock snapshots. Review each candidate or rejection reason. No orders are generated.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Stock backtest"),
                        React.createElement("p", null, "Run the rule-based multi-session cash-equity strategy. This workflow can create simulated paper orders and next-eligible-candle fills.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Historical data import"),
                        React.createElement("p", null, "Preview local candle CSVs, inspect row issues, map provider instrument masters and discover immutable datasets.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Data quality"),
                        React.createElement("p", null, "Assess a published immutable dataset for integrity, OHLCV consistency, historical depth, exchange-session coverage and corporate-action limitations. This does not grant research approval.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Market data"),
                        React.createElement("p", null, "Read persisted quote events, build closed 1m/5m/15m quote-snapshot candles and browse both records and derived bars. Snapshot-derived volume is explicitly unavailable. This does not fetch live data.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Help & guide"),
                        React.createElement("p", null, "Find field definitions, feature availability, performance explanations, common errors and the full manuals.")))),
            React.createElement("section", { className: "panel help-section" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "FEATURE AVAILABILITY"),
                        React.createElement("h2", null, "What this version can and cannot do"))),
                React.createElement("div", { className: "availability-group" },
                    React.createElement("h3", null, "Available in the dashboard"),
                    React.createElement("ul", null,
                        React.createElement("li", null, "Overview and local engine connection status."),
                        React.createElement("li", null, "Historical candle paper simulation with simulated orders and fills."),
                        React.createElement("li", null, "Single-snapshot stock decision diagnostics."),
                        React.createElement("li", null, "Batch historical stock screener diagnostics."),
                        React.createElement("li", null, "Multi-session stock strategy paper backtest with simulated orders and fills."),
                        React.createElement("li", null, "Historical candle import preview and immutable dataset publishing from local testdata files."),
                        React.createElement("li", null, "Provider instrument-master mapping preview and normalized master publishing."),
                        React.createElement("li", null, "Imported dataset discovery and integrity display."),
                        React.createElement("li", null, "Historical data-quality assessment for immutable dataset integrity, instrument depth, candle consistency, calendar coverage and corporate-action limitations."),
                        React.createElement("li", null, "PostgreSQL market-event inspection and quote-snapshot candle aggregation with filters and provenance (requires configured database and migration 000002)."),
                        React.createElement("li", null, "Contextual help and complete PDF/Word manuals."))),
                React.createElement("div", { className: "availability-group" },
                    React.createElement("h3", null, "Available from the command line (CLI-only workflows)"),
                    React.createElement("ul", null,
                        React.createElement("li", null, "Advanced dataset audit, provenance and registry operations."),
                        React.createElement("li", null, "Historical coverage audit, research approval and end-to-end research pipeline."),
                        React.createElement("li", null, "Conflict investigation/review, reproducible run recording and run comparison."),
                        React.createElement("li", null, "Robustness analysis, consolidated research reporting and offline acceptance checks.")),
                    React.createElement("p", null,
                        "Use each command's ",
                        React.createElement("code", null, "--help"),
                        " output and the matching README/docs file for its exact inputs.")),
                React.createElement("div", { className: "availability-group unavailable" },
                    React.createElement("h3", null, "Not available in this application"),
                    React.createElement("ul", null,
                        React.createElement("li", null, "Manual Buy/Sell order entry or real order placement."),
                        React.createElement("li", null, "Broker account connection, broker credentials or live market data."),
                        React.createElement("li", null, "Live automated trading or derivatives order execution.")))),
            React.createElement("section", { className: "panel help-section" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "IMPORTANT TERMS"),
                        React.createElement("h2", null, "Field and report glossary"))),
                React.createElement("dl", { className: "term-list" },
                    React.createElement("div", null,
                        React.createElement("dt", null, "Dataset"),
                        React.createElement("dd", null, "A local CSV file containing historical candles or decision snapshots. Selecting a file does not mean it passed quality checks.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Instrument"),
                        React.createElement("dd", null, "The cash-equity security identified by the local instrument master, such as its trading symbol and exchange.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Candle interval"),
                        React.createElement("dd", null, "The time represented by one OHLCV bar, for example 1m or 5m. OHLCV means open, high, low, close and volume.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "ATH"),
                        React.createElement("dd", null, "All-time high within the history actually supplied and accepted by the evaluator. Short history cannot establish a true lifetime high.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Candidate"),
                        React.createElement("dd", null, "A diagnostic strategy condition. A candidate is not automatically an order or a fill.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Paper order"),
                        React.createElement("dd", null, "An internal simulated instruction held by the paper portfolio. It is not sent to a broker.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Fill"),
                        React.createElement("dd", null, "A simulated execution record. In the causal engines, an order is filled only at a later eligible candle open.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Equity"),
                        React.createElement("dd", null, "Cash plus the marked value of open simulated positions.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Realised P&L"),
                        React.createElement("dd", null, "Simulated profit or loss recognised on positions that have been closed.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Unrealised P&L"),
                        React.createElement("dd", null, "Estimated change in value on positions that remain open, based on the report's latest mark.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Drawdown"),
                        React.createElement("dd", null, "The decline from a prior peak in the simulated equity curve. It describes historical movement; it is not a forecast.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Coverage"),
                        React.createElement("dd", null, "How many expected timestamps or sessions are present in the supplied data. Incomplete coverage must remain visible.")),
                    React.createElement("div", null,
                        React.createElement("dt", null, "Research approval"),
                        React.createElement("dd", null, "A fail-closed eligibility decision. A blocked dataset must not be evaluated as an approved research dataset.")))),
            React.createElement("section", { className: "panel help-section" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "READING PERFORMANCE"),
                        React.createElement("h2", null, "How to understand a simulation report"))),
                React.createElement("div", { className: "help-card-grid" },
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Starting and ending equity"),
                        React.createElement("p", null, "Compare the starting simulated portfolio value with the ending value. Ending equity includes cash and the report's mark of open positions.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Orders vs fills"),
                        React.createElement("p", null, "An order can remain pending, be rejected or be filled. Count actual fill records separately from order records.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Realised vs unrealised P&L"),
                        React.createElement("p", null, "Realised P&L relates to closed positions. Unrealised P&L relates to positions still open at the final mark.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Maximum drawdown"),
                        React.createElement("p", null, "This is the largest observed peak-to-trough decline in the measured equity series. Check the measurement window before comparing reports.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Audit status"),
                        React.createElement("p", null, "Read data audit findings before interpreting performance. A completed simulation does not mean the historical data is complete or independently verified.")),
                    React.createElement("article", { className: "help-card" },
                        React.createElement("h3", null, "Costs and limitations"),
                        React.createElement("p", null, "Fees, taxes, market impact and slippage are not fully modelled in the current dashboard simulation. Results are descriptive synthetic/offline research only."))),
                React.createElement("div", { className: "help-callout" }, "Do not compare reports unless dataset identity, strategy rules, session dates, configuration and cost assumptions are compatible. Historical simulation does not establish future performance.")),
            React.createElement("section", { className: "panel help-section" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "TROUBLESHOOTING"),
                        React.createElement("h2", null, "Common problems and what to do"))),
                React.createElement("div", { className: "troubleshoot-list" },
                    React.createElement("details", null,
                        React.createElement("summary", null, "\u201CLocal Go engine unavailable\u201D or \u201CFailed to fetch\u201D"),
                        React.createElement("p", null,
                            "Start ",
                            React.createElement("code", null, "go run ./cmd/tgweb"),
                            " from the directory containing go.mod. Keep it running, open ",
                            React.createElement("code", null, "http://127.0.0.1:8090"),
                            " and press Retry.")),
                    React.createElement("details", null,
                        React.createElement("summary", null, "Dataset is missing or not shown"),
                        React.createElement("p", null,
                            "Open Data import, refresh the catalogue and check the source format message. Place candle CSVs or local instrument-master exports directly in the project's ",
                            React.createElement("code", null, "testdata"),
                            " directory. The import API rejects path traversal and symbolic links.")),
                    React.createElement("details", null,
                        React.createElement("summary", null, "Audit says INCOMPLETE or reports missing bars"),
                        React.createElement("p", null, "Check the exchange calendar, session date, interval, timestamp convention and whether all expected candles were supplied. Do not interpret missing bars as a clean pass.")),
                    React.createElement("details", null,
                        React.createElement("summary", null, "Research pipeline says BLOCKED_BEFORE_EVALUATION"),
                        React.createElement("p", null, "The selected dataset did not pass research approval. Read the approval report and fix the underlying history, provenance or conflict issue. Do not lower the threshold just to force an evaluation.")),
                    React.createElement("details", null,
                        React.createElement("summary", null, "No simulated fills appear"),
                        React.createElement("p", null, "A candidate may not have been generated, an order may have been rejected by a risk limit, or no later eligible candle open may exist in the replay window. Inspect orders, reasons, audit findings and the replay window.")),
                    React.createElement("details", null,
                        React.createElement("summary", null, "Cross-origin request rejected (HTTP 403)"),
                        React.createElement("p", null,
                            "Open the dashboard from its local origin, ",
                            React.createElement("code", null, "http://127.0.0.1:8090"),
                            ". Do not launch the embedded HTML with a ",
                            React.createElement("code", null, "file://"),
                            " URL.")))),
            React.createElement("section", { className: "help-footnote" },
                React.createElement("b", null, "Trading Gate v0.59.1 \u00B7 Offline historical research and paper simulation."),
                React.createElement("p", null, "No broker connection, credentials, live market data, derivatives workflow, manual real order entry or external order execution is available.")));
    }
    componentDidMount() {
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
    renderStockBacktest() {
        const report = this.state.backtestReport;
        const cfg = this.state.config;
        const portfolio = (report === null || report === void 0 ? void 0 : report.portfolio) || {};
        const analytics = (report === null || report === void 0 ? void 0 : report.analytics) || {};
        return React.createElement("div", { className: "section-content" },
            this.renderContextHelp("backtest"),
            React.createElement("div", { className: "workspace-grid" },
                React.createElement("section", { className: "panel form-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "CAUSAL HISTORICAL STRATEGY"),
                            React.createElement("h2", null, "Stock rules backtest")),
                        React.createElement("span", { className: "step-pill" }, "PAPER ONLY")),
                    React.createElement("form", { onSubmit: this.runStockBacktest },
                        React.createElement("div", { className: "field" },
                            React.createElement("label", { htmlFor: "backtestDataset" }, "Multi-day 1-minute cash-equity CSV"),
                            React.createElement("select", { id: "backtestDataset", value: this.state.backtestDataset, onChange: e => this.setState({ backtestDataset: e.target.value }) },
                                React.createElement("option", { value: "" }, "Select a historical dataset"),
                                ((cfg === null || cfg === void 0 ? void 0 : cfg.intraday_datasets) || (cfg === null || cfg === void 0 ? void 0 : cfg.datasets) || []).map((f) => React.createElement("option", { key: f, value: f }, f))),
                            React.createElement("small", { className: "field-help" }, "Choose a CSV containing 1-minute candles for every selected session. The same dates must be present in the exchange calendar and audit window.")),
                        React.createElement("div", { className: "field-row" },
                            React.createElement("div", { className: "field" },
                                React.createElement("label", { htmlFor: "backtestProvider" }, "Instrument-master provider"),
                                React.createElement("input", { id: "backtestProvider", value: this.state.backtestProvider, onChange: e => this.setState({ backtestProvider: e.target.value }) })),
                            React.createElement("div", { className: "field" },
                                React.createElement("label", { htmlFor: "backtestCash" }, "Starting cash (\u20B9)"),
                                React.createElement("input", { id: "backtestCash", type: "number", min: "0.01", step: "0.01", value: this.state.backtestCash, onChange: e => this.setState({ backtestCash: e.target.value }) }))),
                        React.createElement("div", { className: "field" },
                            React.createElement("label", { htmlFor: "backtestDates" }, "Session dates (YYYY-MM-DD, comma or newline separated)"),
                            React.createElement("textarea", { id: "backtestDates", rows: 3, value: this.state.backtestDates, onChange: e => this.setState({ backtestDates: e.target.value }), placeholder: "2026-12-18, 2026-12-21" }),
                            React.createElement("small", { className: "field-help" }, "Enter real exchange session dates in chronological order. Every selected day needs sufficient intraday candles and completed higher-timeframe history.")),
                        React.createElement("div", { className: "field-row" },
                            React.createElement("div", { className: "field" },
                                React.createElement("label", { htmlFor: "backtestDaily" }, "Daily history CSV"),
                                React.createElement("select", { id: "backtestDaily", value: this.state.backtestDailyDataset, onChange: e => this.setState({ backtestDailyDataset: e.target.value }) }, ((cfg === null || cfg === void 0 ? void 0 : cfg.datasets) || []).map((f) => React.createElement("option", { key: f, value: f }, f)))),
                            React.createElement("div", { className: "field" },
                                React.createElement("label", { htmlFor: "backtestWeekly" }, "Weekly history CSV"),
                                React.createElement("select", { id: "backtestWeekly", value: this.state.backtestWeeklyDataset, onChange: e => this.setState({ backtestWeeklyDataset: e.target.value }) }, ((cfg === null || cfg === void 0 ? void 0 : cfg.datasets) || []).map((f) => React.createElement("option", { key: f, value: f }, f))))),
                        React.createElement("div", { className: "field" },
                            React.createElement("label", { htmlFor: "backtestMonthly" }, "Monthly history CSV"),
                            React.createElement("select", { id: "backtestMonthly", value: this.state.backtestMonthlyDataset, onChange: e => this.setState({ backtestMonthlyDataset: e.target.value }) }, ((cfg === null || cfg === void 0 ? void 0 : cfg.datasets) || []).map((f) => React.createElement("option", { key: f, value: f }, f)))),
                        React.createElement("div", { className: "field" },
                            React.createElement("label", { htmlFor: "backtestQuantity" }, "Entry quantity (shares per stock)"),
                            React.createElement("input", { id: "backtestQuantity", type: "number", min: "1", step: "1", value: this.state.backtestQuantity, onChange: e => this.setState({ backtestQuantity: e.target.value }) })),
                        React.createElement("details", { className: "advanced" },
                            React.createElement("summary", null,
                                "Simulated risk limits ",
                                React.createElement("span", null, "Optional")),
                            React.createElement("div", { className: "field-row" },
                                React.createElement("div", { className: "field" },
                                    React.createElement("label", { htmlFor: "backtestMaxOrder" }, "Maximum order value (\u20B9)"),
                                    React.createElement("input", { id: "backtestMaxOrder", type: "number", min: "0", step: "0.01", value: this.state.backtestMaxOrder, onChange: e => this.setState({ backtestMaxOrder: e.target.value }) })),
                                React.createElement("div", { className: "field" },
                                    React.createElement("label", { htmlFor: "backtestMaxPosition" }, "Maximum position value (\u20B9)"),
                                    React.createElement("input", { id: "backtestMaxPosition", type: "number", min: "0", step: "0.01", value: this.state.backtestMaxPosition, onChange: e => this.setState({ backtestMaxPosition: e.target.value }) }))),
                            React.createElement("div", { className: "field-row" },
                                React.createElement("div", { className: "field" },
                                    React.createElement("label", { htmlFor: "backtestMaxGross" }, "Maximum gross exposure (\u20B9)"),
                                    React.createElement("input", { id: "backtestMaxGross", type: "number", min: "0", step: "0.01", value: this.state.backtestMaxGross, onChange: e => this.setState({ backtestMaxGross: e.target.value }) })),
                                React.createElement("div", { className: "field" },
                                    React.createElement("label", { htmlFor: "backtestMaxDailyLoss" }, "Maximum daily loss (\u20B9)"),
                                    React.createElement("input", { id: "backtestMaxDailyLoss", type: "number", min: "0", step: "0.01", value: this.state.backtestMaxDailyLoss, onChange: e => this.setState({ backtestMaxDailyLoss: e.target.value }) }))),
                            React.createElement("small", null, "Zero disables a limit. Daily loss is measured from the marked equity at the start of each selected session.")),
                        React.createElement("div", { className: "strategy-note" },
                            React.createElement("span", { className: "strategy-glyph" }, "\u2316"),
                            React.createElement("div", null,
                                React.createElement("b", null, "Actual stock rules, not the momentum demo"),
                                React.createElement("p", null, "At 15:10 IST, evaluate the completed 15:09\u201315:10 candle against completed prior daily, weekly and monthly highs. Exit an existing position below the prior trading day's low."))),
                        React.createElement("button", { className: "run-button", type: "submit", disabled: this.state.busy || !this.state.backtestDataset || !this.state.backtestDates.trim() }, this.state.busy ? "Auditing and replaying sessions…" : "Run stock strategy backtest"),
                        React.createElement("p", { className: "form-footnote" }, "Requires complete 1-minute session data for each selected date, plus completed daily/weekly/monthly history. Audit window: 09:15\u201315:30 IST. Fees and slippage are not modelled."))),
                React.createElement("section", { className: "panel process-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "CAUSAL RULE CONTRACT"),
                            React.createElement("h2", null, "How decisions are timed"))),
                    ["Replay the 15:09 candle until it completes at 15:10", "Evaluate ATH only from completed prior daily, weekly and monthly periods", "Use the previous completed daily bar for breakout and exit thresholds", "Queue a long-only cash-equity paper order", "Fill only at a later eligible candle open", "Carry cash, positions and risk state into the next session"].map((label, i) => React.createElement("div", { className: "pipeline-step", key: label },
                        React.createElement("div", { className: "step-number" }, i + 1),
                        React.createElement("div", null,
                            React.createElement("b", null, label),
                            React.createElement("p", null, i === 0 ? "No unfinished 15:10 candle or future price is visible to the strategy." : "Validated by the Go causal replay and paper portfolio packages.")))),
                    React.createElement("div", { className: "guardrail" },
                        React.createElement("span", null, "\u2713"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Daily risk baseline"),
                            React.createElement("p", null, "Configured daily-loss limit resets to marked portfolio equity at each new session."))))),
            report && React.createElement("section", { className: "results-section" },
                React.createElement("div", { className: "section-head" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "MULTI-SESSION RESULT"),
                        React.createElement("h2", null, "Stock strategy report")),
                    React.createElement("span", { className: `result-badge ${report.status === "COMPLETED" ? "pass" : "fail"}` }, safe(report.status))),
                React.createElement("div", { className: "result-metrics" },
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Ending equity"),
                        React.createElement("strong", null, money(report.ending_equity_paise)),
                        React.createElement("small", null, "Cash plus marked positions")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Cash"),
                        React.createElement("strong", null, money(portfolio.cash_paise)),
                        React.createElement("small", null, "Shared portfolio balance")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Realised P&L"),
                        React.createElement("strong", null, money(portfolio.realised_pnl_paise)),
                        React.createElement("small", null, "Closed positions")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Completed trades"),
                        React.createElement("strong", null, safe(analytics.trade_count)),
                        React.createElement("small", null, "Sell fills"))),
                React.createElement("div", { className: "result-metrics" },
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Total return"),
                        React.createElement("strong", null,
                            safe(analytics.total_return_percent),
                            "%")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Maximum drawdown"),
                        React.createElement("strong", null,
                            safe(analytics.max_drawdown_percent),
                            "%")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Open positions"),
                        React.createElement("strong", null, safe(report.open_positions))),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Sessions audited"),
                        React.createElement("strong", null, (report.sessions || []).length))),
                React.createElement("div", { className: "panel table-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "SESSION AUDITS"),
                            React.createElement("h3", null, "Per-session status"))),
                    React.createElement("div", { className: "table-wrap" },
                        React.createElement("table", null,
                            React.createElement("thead", null,
                                React.createElement("tr", null,
                                    React.createElement("th", null, "Session"),
                                    React.createElement("th", null, "Audit"),
                                    React.createElement("th", null, "Replay status"),
                                    React.createElement("th", null, "Events"))),
                            React.createElement("tbody", null, (report.sessions || []).map((session, i) => { var _a, _b, _c, _d; return React.createElement("tr", { key: i },
                                React.createElement("td", null, ((_a = session.audit) === null || _a === void 0 ? void 0 : _a.session_date) || `Session ${i + 1}`),
                                React.createElement("td", null, (_b = session.audit) === null || _b === void 0 ? void 0 : _b.status),
                                React.createElement("td", null, session.status),
                                React.createElement("td", null, (_d = (_c = session.causal_replay) === null || _c === void 0 ? void 0 : _c.event_count) !== null && _d !== void 0 ? _d : "—")); }))))),
                React.createElement("div", { className: "panel table-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "SIMULATED EXECUTION"),
                            React.createElement("h3", null,
                                "Fills \u00B7 ",
                                (portfolio.fills || []).length))),
                    React.createElement("div", { className: "table-wrap" },
                        React.createElement("table", null,
                            React.createElement("thead", null,
                                React.createElement("tr", null,
                                    React.createElement("th", null, "Symbol"),
                                    React.createElement("th", null, "Side"),
                                    React.createElement("th", null, "Quantity"),
                                    React.createElement("th", null, "Fill price"),
                                    React.createElement("th", null, "Time (IST)"))),
                            React.createElement("tbody", null, (portfolio.fills || []).length ? (portfolio.fills || []).map((fill) => { var _a; return React.createElement("tr", { key: fill.order_id },
                                React.createElement("td", null, (_a = fill.instrument) === null || _a === void 0 ? void 0 : _a.trading_symbol),
                                React.createElement("td", null, fill.side),
                                React.createElement("td", null, fill.quantity),
                                React.createElement("td", null, money(fill.price_paise)),
                                React.createElement("td", null, time(fill.timestamp))); }) : React.createElement("tr", null,
                                React.createElement("td", { colSpan: 5, className: "empty-row" }, "No simulated fills.")))))),
                React.createElement("div", { className: "panel raw-panel" },
                    React.createElement("details", null,
                        React.createElement("summary", null, "View complete multi-session JSON report"),
                        React.createElement("pre", null, JSON.stringify(report, null, 2)))),
                React.createElement("p", { className: "form-footnote" }, report.status === "COMPLETED" ? "Simulation completed. This is historical paper research, not a prediction or guarantee." : "The run did not complete; inspect per-session audit findings and error details before interpreting results.")));
    }
    renderScreener() {
        var _a;
        const result = this.state.screenerResult;
        const datasets = ((_a = this.state.config) === null || _a === void 0 ? void 0 : _a.stock_snapshot_datasets) || [];
        return React.createElement("div", { className: "section-content" },
            this.renderContextHelp("screener"),
            React.createElement("div", { className: "workspace-grid" },
                React.createElement("section", { className: "panel form-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "BATCH STOCK EVALUATION"),
                            React.createElement("h2", null, "Historical stock screener")),
                        React.createElement("span", { className: "step-pill" }, "OFFLINE")),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "scanDataset" }, "Decision snapshot CSV"),
                        React.createElement("select", { id: "scanDataset", value: this.state.screenerDataset, onChange: e => this.setState({ screenerDataset: e.target.value }) }, datasets.map((f) => React.createElement("option", { key: f }, f))),
                        React.createElement("small", { className: "field-help" }, "Choose a stock_scan_*.csv file with one timestamped decision snapshot per row. The screener produces candidates only, not orders.")),
                    React.createElement("div", { className: "strategy-note" },
                        React.createElement("span", { className: "strategy-glyph" }, "\u2315"),
                        React.createElement("div", null,
                            React.createElement("b", null, "One row per stock snapshot"),
                            React.createElement("p", null, "Each row must include instrument identity, 15:10 IST timestamp, observed price, previous-day high/low and whether a paper position is open."))),
                    React.createElement("button", { className: "run-button", disabled: this.state.busy, onClick: this.runScreener }, this.state.busy ? "Scanning supplied snapshots…" : "Run historical screener"),
                    React.createElement("p", { className: "form-footnote" }, "Uses the existing Go stockdecision and ATH evaluators. Missing or invalid history is reported per row. No orders are generated.")),
                React.createElement("section", { className: "panel process-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "SCREENING RULES"),
                            React.createElement("h2", null, "Existing decision logic"))),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "1"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Cash-equity identity"),
                            React.createElement("p", null, "Every snapshot is resolved against the local instrument master; derivatives are rejected."))),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "2"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Completed-period ATH"),
                            React.createElement("p", null, "Daily, weekly and monthly histories must be completed before the snapshot."))),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "3"),
                        React.createElement("div", null,
                            React.createElement("b", null, "15:10 decision"),
                            React.createElement("p", null, "Entry candidate requires all ATH checks and price strictly above previous-day high. Open positions use the previous-day-low exit rule."))))),
            result && React.createElement("section", { className: "panel decision-result" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "SCREENER RESULTS"),
                        React.createElement("h2", null,
                            result.scanned,
                            " snapshots evaluated")),
                    React.createElement("span", { className: "result-badge pass" }, "COMPLETED")),
                React.createElement("div", { className: "decision-summary" },
                    React.createElement("div", null,
                        React.createElement("span", null, "Entry candidates"),
                        React.createElement("b", null, result.entry_candidates)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Exit candidates"),
                        React.createElement("b", null, result.exit_candidates)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Rejected rows"),
                        React.createElement("b", null, result.rejected)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Dataset"),
                        React.createElement("b", null, safe(result.snapshot_dataset)))),
                React.createElement("div", { className: "table-wrap" },
                    React.createElement("table", null,
                        React.createElement("thead", null,
                            React.createElement("tr", null,
                                React.createElement("th", null, "Instrument"),
                                React.createElement("th", null, "Action"),
                                React.createElement("th", null, "Observed price"),
                                React.createElement("th", null, "Decision key"),
                                React.createElement("th", null, "Details"))),
                        React.createElement("tbody", null, (result.rows || []).map((row, i) => React.createElement("tr", { key: `${row.instrument}-${i}` },
                            React.createElement("td", null, row.instrument),
                            React.createElement("td", null,
                                React.createElement("span", { className: `result-badge ${row.action === "ENTRY_CANDIDATE" || row.action === "EXIT_CANDIDATE" ? "pass" : "idle"}` }, row.action || "REJECTED")),
                            React.createElement("td", null, row.current_price ? `₹${row.current_price.toFixed(2)}` : "—"),
                            React.createElement("td", null, row.decision_key || "—"),
                            React.createElement("td", null, row.error || (row.reasons || []).join("; "))))))),
                React.createElement("p", { className: "form-footnote" }, result.note),
                React.createElement("div", { className: "raw-panel" },
                    React.createElement("details", null,
                        React.createElement("summary", null, "View screener JSON"),
                        React.createElement("pre", null, JSON.stringify(result, null, 2))))));
    }
    field(label, name, value, onChange, type = "text", extra = {}) {
        return React.createElement("div", { className: "field" },
            React.createElement("label", { htmlFor: name }, label),
            React.createElement("input", { id: name, name: name, type: type, value: value, onChange: onChange, ...extra }),
            this.fieldHelp(name));
    }
    renderDataImport() {
        var _a, _b, _c, _d, _e, _f, _g, _h, _j, _k, _l, _m, _o, _p;
        const catalog = this.state.importCatalog || {};
        const candleSources = (catalog.candle_sources || []).filter((item) => item.supported);
        const instrumentSources = catalog.instrument_sources || [];
        const datasets = catalog.datasets || [];
        const candlePreview = this.state.candlePreview;
        const instrumentPreview = this.state.instrumentPreview;
        const candleSource = candleSources.find((item) => item.file_name === this.state.candleImportSource);
        return React.createElement("div", { className: "section-content import-page" },
            this.renderContextHelp("data"),
            React.createElement("div", { className: "import-intro panel" },
                React.createElement("div", { className: "eyebrow" }, "LOCAL HISTORICAL DATA"),
                React.createElement("h2", null, "Import and inspect data"),
                React.createElement("p", null,
                    "Place your own CSV or JSON export directly inside the project's ",
                    React.createElement("code", null, "testdata"),
                    " folder, refresh the catalogue, preview it, and then publish a new immutable dataset or normalized instrument master."),
                React.createElement("div", { className: "help-callout" }, "This screen reads local files only. It does not connect to a broker, fetch market data, or upload files to a network service. Previewing never publishes anything.")),
            React.createElement("section", { className: "panel import-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "CANDLE CSV WORKFLOW"),
                        React.createElement("h2", null, "1. Preview and publish historical candles")),
                    React.createElement("span", { className: "step-pill" }, "IMMUTABLE DATASET")),
                React.createElement("div", { className: "field-row" },
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "candleImportSource" }, "Source candle CSV"),
                        React.createElement("select", { id: "candleImportSource", value: this.state.candleImportSource, onChange: (event) => this.setState({ candleImportSource: event.target.value, candlePreview: null }) }, candleSources.map((item) => React.createElement("option", { key: item.file_name, value: item.file_name },
                            item.file_name,
                            " \u00B7 ",
                            item.valid_rows,
                            " valid rows \u00B7 ",
                            item.status))),
                        React.createElement("small", { className: "field-help" }, "Only candle CSV files recognised in testdata are selectable. Copy new files there using your file manager or terminal, then refresh the catalogue.")),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "candleTimestampConvention" }, "Source timestamp meaning"),
                        React.createElement("select", { id: "candleTimestampConvention", value: this.state.candleTimestampConvention, onChange: (event) => this.setState({ candleTimestampConvention: event.target.value, candlePreview: null }) },
                            React.createElement("option", { value: "start" }, "Timestamp marks candle start"),
                            React.createElement("option", { value: "end" }, "Timestamp marks candle end")),
                        React.createElement("small", { className: "field-help" }, "Choose the source vendor's convention. Trading Gate stores normalized candle-start timestamps."))),
                React.createElement("div", { className: "field" },
                    React.createElement("label", { htmlFor: "candleDatasetName" }, "New dataset name"),
                    React.createElement("input", { id: "candleDatasetName", value: this.state.candleDatasetName, onChange: (event) => this.setState({ candleDatasetName: event.target.value }), placeholder: "example-stock-daily-v1" }),
                    React.createElement("small", { className: "field-help" }, "Use letters, numbers, dots, underscores or hyphens. Existing dataset names cannot be replaced.")),
                React.createElement("div", { className: "import-actions" },
                    React.createElement("button", { className: "run-button", type: "button", disabled: this.state.busy || !this.state.candleImportSource, onClick: this.previewCandleImport }, this.state.busy ? "Working…" : "Preview CSV"),
                    React.createElement("button", { className: "secondary-action", type: "button", disabled: this.state.busy || !((_a = this.state.candlePreview) === null || _a === void 0 ? void 0 : _a.ready_to_publish), onClick: this.publishCandleImport }, "Publish immutable dataset"),
                    React.createElement("button", { className: "text-action", type: "button", disabled: this.state.importCatalogLoading || this.state.busy, onClick: this.loadImportCatalog }, "Refresh catalogue")),
                candleSource && React.createElement("p", { className: "form-footnote" },
                    "Catalogue status: ",
                    React.createElement("b", null, candleSource.status),
                    " \u00B7 ",
                    candleSource.rows_read,
                    " source rows \u00B7 ",
                    candleSource.issue_count,
                    " row issues \u00B7 ",
                    candleSource.gap_count,
                    " gap ranges."),
                candlePreview && React.createElement("div", { className: "import-result" },
                    React.createElement("div", { className: "import-result-heading" },
                        React.createElement("b", null,
                            "Preview result \u00B7 ",
                            candlePreview.source_file),
                        React.createElement("span", { className: `result-badge ${candlePreview.ready_to_publish ? "pass" : "idle"}` }, candlePreview.ready_to_publish ? "READY TO PUBLISH" : "BLOCKED")),
                    React.createElement("div", { className: "import-stats" },
                        React.createElement("div", null,
                            React.createElement("span", null, "Rows read"),
                            React.createElement("b", null, (_c = (_b = candlePreview.source_report) === null || _b === void 0 ? void 0 : _b.rows_read) !== null && _c !== void 0 ? _c : 0)),
                        React.createElement("div", null,
                            React.createElement("span", null, "Valid rows"),
                            React.createElement("b", null, (_e = (_d = candlePreview.source_report) === null || _d === void 0 ? void 0 : _d.valid_rows) !== null && _e !== void 0 ? _e : 0)),
                        React.createElement("div", null,
                            React.createElement("span", null, "Duplicates"),
                            React.createElement("b", null, (_g = (_f = candlePreview.source_report) === null || _f === void 0 ? void 0 : _f.duplicate_candles) !== null && _g !== void 0 ? _g : 0)),
                        React.createElement("div", null,
                            React.createElement("span", null, "Gap ranges"),
                            React.createElement("b", null, (((_h = candlePreview.source_report) === null || _h === void 0 ? void 0 : _h.missing_intervals) || []).length))),
                    React.createElement("p", null,
                        React.createElement("b", null, "Instruments:"),
                        " ",
                        (((_j = candlePreview.source_report) === null || _j === void 0 ? void 0 : _j.instruments) || []).join(", ") || "—",
                        " \u00B7 ",
                        React.createElement("b", null, "Intervals:"),
                        " ",
                        (((_k = candlePreview.source_report) === null || _k === void 0 ? void 0 : _k.intervals) || []).join(", ") || "—"),
                    React.createElement("p", null,
                        React.createElement("b", null, "Source SHA-256:"),
                        " ",
                        React.createElement("code", null, candlePreview.source_sha256)),
                    (candlePreview.publish_warnings || []).map((warning, i) => React.createElement("div", { className: "import-warning", key: i },
                        "Review: ",
                        warning)),
                    (candlePreview.blocking_reasons || []).map((reason, i) => React.createElement("div", { className: "error-guidance", key: i }, reason)),
                    (((_l = candlePreview.source_report) === null || _l === void 0 ? void 0 : _l.issues) || []).length > 0 && React.createElement("details", null,
                        React.createElement("summary", null,
                            "View row validation issues (",
                            candlePreview.source_report.issues.length,
                            ")"),
                        React.createElement("ul", { className: "import-issue-list" }, candlePreview.source_report.issues.slice(0, 20).map((issue, i) => React.createElement("li", { key: i },
                            "Row ",
                            issue.row,
                            " \u00B7 ",
                            issue.code,
                            ": ",
                            issue.message)))),
                    React.createElement("div", { className: "table-wrap" },
                        React.createElement("table", null,
                            React.createElement("thead", null,
                                React.createElement("tr", null,
                                    React.createElement("th", null, "Instrument"),
                                    React.createElement("th", null, "Interval"),
                                    React.createElement("th", null, "Timestamp"),
                                    React.createElement("th", null, "Open"),
                                    React.createElement("th", null, "High"),
                                    React.createElement("th", null, "Low"),
                                    React.createElement("th", null, "Close"),
                                    React.createElement("th", null, "Volume"))),
                            React.createElement("tbody", null, (candlePreview.sample || []).map((candle, i) => React.createElement("tr", { key: i },
                                React.createElement("td", null, candle.instrument),
                                React.createElement("td", null, candle.interval),
                                React.createElement("td", null, time(candle.timestamp)),
                                React.createElement("td", null, candle.open),
                                React.createElement("td", null, candle.high),
                                React.createElement("td", null, candle.low),
                                React.createElement("td", null, candle.close),
                                React.createElement("td", null, candle.volume)))))))),
            React.createElement("section", { className: "panel import-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "INSTRUMENT MASTER MAPPING"),
                        React.createElement("h2", null, "2. Preview and publish normalized instruments")),
                    React.createElement("span", { className: "step-pill" }, "READ-ONLY SOURCE")),
                React.createElement("div", { className: "field-row" },
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "instrumentImportProvider" }, "Source format"),
                        React.createElement("select", { id: "instrumentImportProvider", value: this.state.instrumentImportProvider, onChange: (event) => this.setState({ instrumentImportProvider: event.target.value, instrumentPreview: null, instrumentImportSource: event.target.value === "angelone" ? "angel_scrip_master_fixture.json" : "zerodha_instruments_fixture.csv" }) },
                            React.createElement("option", { value: "zerodha" }, "Zerodha instruments CSV"),
                            React.createElement("option", { value: "angelone" }, "Angel One scrip master JSON"))),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "instrumentImportSource" }, "Local master file"),
                        React.createElement("select", { id: "instrumentImportSource", value: this.state.instrumentImportSource, onChange: (event) => this.setState({ instrumentImportSource: event.target.value, instrumentPreview: null }) }, instrumentSources.filter((name) => this.state.instrumentImportProvider === "angelone" ? name.toLowerCase().endsWith(".json") : name.toLowerCase().endsWith(".csv")).map((name) => React.createElement("option", { key: name }, name))))),
                React.createElement("div", { className: "field-row" },
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "instrumentDefaultUnderlying" }, "Default underlying (when source is blank)"),
                        React.createElement("input", { id: "instrumentDefaultUnderlying", value: this.state.instrumentDefaultUnderlying, onChange: (event) => this.setState({ instrumentDefaultUnderlying: event.target.value.toUpperCase() }) }),
                        React.createElement("small", { className: "field-help" }, "Used only for option rows whose source file does not provide an underlying name. It does not add or enable any trading capability.")),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "instrumentOutputName" }, "Normalized master output name"),
                        React.createElement("input", { id: "instrumentOutputName", value: this.state.instrumentOutputName, onChange: (event) => this.setState({ instrumentOutputName: event.target.value }) }),
                        React.createElement("small", { className: "field-help" }, "Published under output/instruments as a new CSV. Existing files are never overwritten."))),
                React.createElement("div", { className: "import-actions" },
                    React.createElement("button", { className: "run-button", type: "button", disabled: this.state.busy || !this.state.instrumentImportSource, onClick: this.previewInstrumentImport }, "Preview instrument mapping"),
                    React.createElement("button", { className: "secondary-action", type: "button", disabled: this.state.busy || !(instrumentPreview === null || instrumentPreview === void 0 ? void 0 : instrumentPreview.total_mapped), onClick: this.publishInstrumentImport }, "Publish normalized master")),
                instrumentPreview && React.createElement("div", { className: "import-result" },
                    React.createElement("div", { className: "import-result-heading" },
                        React.createElement("b", null,
                            "Mapping preview \u00B7 ",
                            instrumentPreview.source_file),
                        React.createElement("span", { className: "result-badge pass" },
                            instrumentPreview.total_mapped,
                            " MAPPED")),
                    React.createElement("div", { className: "import-stats" },
                        React.createElement("div", null,
                            React.createElement("span", null, "Source rows"),
                            React.createElement("b", null, (_m = instrumentPreview.report) === null || _m === void 0 ? void 0 : _m.rows_read)),
                        React.createElement("div", null,
                            React.createElement("span", null, "Mapped rows"),
                            React.createElement("b", null, (_o = instrumentPreview.report) === null || _o === void 0 ? void 0 : _o.imported)),
                        React.createElement("div", null,
                            React.createElement("span", null, "Skipped unsupported"),
                            React.createElement("b", null, (_p = instrumentPreview.report) === null || _p === void 0 ? void 0 : _p.skipped_unsupported)),
                        React.createElement("div", null,
                            React.createElement("span", null, "Provider"),
                            React.createElement("b", null, instrumentPreview.provider))),
                    React.createElement("p", null, "Provider-specific fields are normalized into Trading Gate's shared instrument schema. Unsupported rows are skipped, not guessed."),
                    React.createElement("div", { className: "table-wrap" },
                        React.createElement("table", null,
                            React.createElement("thead", null,
                                React.createElement("tr", null,
                                    React.createElement("th", null, "Symbol"),
                                    React.createElement("th", null, "Type"),
                                    React.createElement("th", null, "Exchange"),
                                    React.createElement("th", null, "Segment"),
                                    React.createElement("th", null, "Token"),
                                    React.createElement("th", null, "Underlying"),
                                    React.createElement("th", null, "Expiry"),
                                    React.createElement("th", null, "Strike"),
                                    React.createElement("th", null, "Lot size"),
                                    React.createElement("th", null, "Tick size"))),
                            React.createElement("tbody", null, (instrumentPreview.sample || []).map((item, i) => React.createElement("tr", { key: i },
                                React.createElement("td", null, item.trading_symbol),
                                React.createElement("td", null, item.type),
                                React.createElement("td", null, item.exchange),
                                React.createElement("td", null, item.segment),
                                React.createElement("td", null, item.token),
                                React.createElement("td", null, item.underlying || "—"),
                                React.createElement("td", null, item.expiry || "—"),
                                React.createElement("td", null, item.strike || "—"),
                                React.createElement("td", null, item.lot_size),
                                React.createElement("td", null, item.tick_size))))))),
                React.createElement("p", { className: "form-footnote" }, "The normalized master is stored separately. Publishing it does not automatically replace the active dashboard master in testdata.")),
            React.createElement("section", { className: "panel import-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "IMPORTED DATASET DISCOVERY"),
                        React.createElement("h2", null, "3. Existing immutable datasets")),
                    React.createElement("button", { className: "text-action", type: "button", onClick: this.loadImportCatalog }, "Refresh")),
                this.state.importCatalogLoading && React.createElement("p", { className: "form-footnote" }, "Reading local import catalogue\u2026"),
                React.createElement("div", { className: "table-wrap" },
                    React.createElement("table", null,
                        React.createElement("thead", null,
                            React.createElement("tr", null,
                                React.createElement("th", null, "Dataset"),
                                React.createElement("th", null, "Rows"),
                                React.createElement("th", null, "Instruments"),
                                React.createElement("th", null, "Intervals"),
                                React.createElement("th", null, "Integrity"),
                                React.createElement("th", null, "Dataset ID"))),
                        React.createElement("tbody", null, datasets.length ? datasets.map((item) => React.createElement("tr", { key: item.name },
                            React.createElement("td", null, item.name),
                            React.createElement("td", null, item.rows),
                            React.createElement("td", null, (item.instruments || []).join(", ")),
                            React.createElement("td", null, (item.intervals || []).join(", ")),
                            React.createElement("td", null,
                                React.createElement("span", { className: `result-badge ${item.integrity === "PASS" ? "pass" : "idle"}` }, item.integrity)),
                            React.createElement("td", null,
                                React.createElement("code", null, item.dataset_id)))) : React.createElement("tr", null,
                            React.createElement("td", { colSpan: 6, className: "empty-row" }, "No imported candle datasets found. Preview and publish one above."))))),
                React.createElement("p", { className: "form-footnote" },
                    "Imported candle datasets are stored under ",
                    React.createElement("code", null, "output/datasets"),
                    " and discovered here. Existing dashboard simulation selectors still use CSV files directly inside ",
                    React.createElement("code", null, "testdata"),
                    "; use the CLI research pipeline for immutable dataset directories.")));
    }
    renderDataQuality() {
        var _a, _b;
        const catalog = this.state.qualityCatalog || {};
        const datasets = catalog.datasets || [];
        const calendars = catalog.calendars || [];
        const sources = catalog.sources || [];
        const result = this.state.qualityReport;
        const report = result === null || result === void 0 ? void 0 : result.report;
        const status = (report === null || report === void 0 ? void 0 : report.certification_status) || "";
        return React.createElement("div", { className: "section-content import-page" },
            this.renderContextHelp("quality"),
            React.createElement("div", { className: "import-intro panel" },
                React.createElement("div", { className: "eyebrow" }, "HISTORICAL DATA QUALITY"),
                React.createElement("h2", null, "Assess an immutable dataset"),
                React.createElement("p", null, "Check dataset integrity, historical depth, exchange-calendar coverage, OHLCV validity and important data limitations before research."),
                React.createElement("div", { className: "help-callout" }, "A quality report is evidence only. It does not approve a dataset or establish strategy validity. Corporate-action and adjusted-price treatment remains unknown unless supported by separate evidence.")),
            React.createElement("section", { className: "panel import-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "DATA QUALITY ASSESSMENT"),
                        React.createElement("h2", null, "1. Select dataset and evidence")),
                    React.createElement("span", { className: "step-pill" }, "READ-ONLY CHECK")),
                React.createElement("div", { className: "field-row" },
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "qualityDatasetName" }, "Immutable dataset"),
                        React.createElement("select", { id: "qualityDatasetName", value: this.state.qualityDatasetName, onChange: (event) => this.setState({ qualityDatasetName: event.target.value, qualityReport: null }) },
                            React.createElement("option", { value: "" }, "Select a dataset"),
                            datasets.map((item) => React.createElement("option", { key: item.name, value: item.name },
                                item.name,
                                " \u00B7 ",
                                item.rows,
                                " rows \u00B7 ",
                                item.integrity))),
                        React.createElement("small", { className: "field-help" }, "Only datasets already published under output/datasets are assessed. Source CSV files in testdata are not assessed directly.")),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "qualityCalendarFile" }, "Exchange calendar"),
                        React.createElement("select", { id: "qualityCalendarFile", value: this.state.qualityCalendarFile, onChange: (event) => this.setState({ qualityCalendarFile: event.target.value, qualityReport: null }) },
                            React.createElement("option", { value: "" }, "No calendar (coverage not assessed)"),
                            calendars.map((name) => React.createElement("option", { key: name, value: name }, name))),
                        React.createElement("small", { className: "field-help" }, "The calendar defines expected trading sessions and intraday candle times. Synthetic calendars are demonstrations, not official exchange records."))),
                React.createElement("div", { className: "field" },
                    React.createElement("label", { htmlFor: "qualitySourceFile" }, "Original source CSV (optional)"),
                    React.createElement("select", { id: "qualitySourceFile", value: this.state.qualitySourceFile, onChange: (event) => this.setState({ qualitySourceFile: event.target.value, qualityReport: null }) },
                        React.createElement("option", { value: "" }, "Do not compare source bytes"),
                        sources.map((name) => React.createElement("option", { key: name, value: name }, name))),
                    React.createElement("small", { className: "field-help" }, "When selected, its SHA-256 is compared with the source hash recorded in the dataset manifest. Matching bytes do not prove the publisher is authoritative.")),
                React.createElement("div", { className: "import-actions" },
                    React.createElement("button", { className: "run-button", type: "button", disabled: this.state.busy || this.state.qualityCatalogLoading || !this.state.qualityDatasetName, onClick: this.runQualityCertification }, "Run quality assessment"),
                    React.createElement("button", { className: "text-action", type: "button", disabled: this.state.qualityCatalogLoading || this.state.busy, onClick: this.loadQualityCatalog }, "Refresh catalogue")),
                !this.state.qualityCatalog && React.createElement("p", { className: "form-footnote" }, "Load the catalogue to discover immutable datasets and locally supplied exchange calendars."),
                this.state.qualityCatalogLoading && React.createElement("p", { className: "form-footnote" }, "Loading local quality catalogue\u2026")),
            report && React.createElement("section", { className: "panel import-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "CERTIFICATION RESULT"),
                        React.createElement("h2", null, report.dataset_id || this.state.qualityDatasetName)),
                    React.createElement("span", { className: `result-badge ${status === "QUALITY_CHECKS_PASS_WITH_LIMITATIONS" ? "pass" : "idle"}` }, status)),
                React.createElement("div", { className: "import-stats" },
                    React.createElement("div", null,
                        React.createElement("span", null, "Integrity"),
                        React.createElement("b", null, report.integrity_status)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Registry"),
                        React.createElement("b", null, report.registry_status)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Instruments"),
                        React.createElement("b", null, report.instrument_count)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Series"),
                        React.createElement("b", null, report.series_count)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Calendar"),
                        React.createElement("b", null, report.calendar_status)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Minimum daily bars"),
                        React.createElement("b", null, report.minimum_daily_bars))),
                React.createElement("div", { className: "help-callout" },
                    React.createElement("b", null,
                        "Research eligibility: ",
                        report.research_eligibility),
                    React.createElement("br", null),
                    "This report does not replace the research approval gate. The existing 200 daily bars per instrument requirement is unchanged."),
                React.createElement("h3", null, "Instrument-level assessment"),
                React.createElement("div", { className: "table-wrap" },
                    React.createElement("table", null,
                        React.createElement("thead", null,
                            React.createElement("tr", null,
                                React.createElement("th", null, "Instrument"),
                                React.createElement("th", null, "Daily bars"),
                                React.createElement("th", null, "Depth"),
                                React.createElement("th", null, "Daily coverage"),
                                React.createElement("th", null, "Missing sessions"),
                                React.createElement("th", null, "Assessment"))),
                        React.createElement("tbody", null, (report.instruments || []).map((item) => React.createElement("tr", { key: item.instrument },
                            React.createElement("td", null, item.instrument),
                            React.createElement("td", null, item.daily_bars),
                            React.createElement("td", null, item.historical_depth_status),
                            React.createElement("td", null, item.daily_coverage_status),
                            React.createElement("td", null, item.missing_sessions),
                            React.createElement("td", null, item.assessment)))))),
                React.createElement("h3", null, "Interval-level coverage and OHLCV summary"),
                React.createElement("div", { className: "table-wrap" },
                    React.createElement("table", null,
                        React.createElement("thead", null,
                            React.createElement("tr", null,
                                React.createElement("th", null, "Instrument"),
                                React.createElement("th", null, "Interval"),
                                React.createElement("th", null, "Bars"),
                                React.createElement("th", null, "Zero volume"),
                                React.createElement("th", null, "Expected"),
                                React.createElement("th", null, "Missing"),
                                React.createElement("th", null, "Coverage"),
                                React.createElement("th", null, "Status"))),
                        React.createElement("tbody", null, (report.series || []).map((item, i) => React.createElement("tr", { key: `${item.instrument}-${item.interval}-${i}` },
                            React.createElement("td", null, item.instrument),
                            React.createElement("td", null, item.interval),
                            React.createElement("td", null, item.bars),
                            React.createElement("td", null, item.zero_volume_bars),
                            React.createElement("td", null, item.expected_bars || "—"),
                            React.createElement("td", null, item.missing_bars || 0),
                            React.createElement("td", null, item.coverage_percent ? `${item.coverage_percent.toFixed(2)}%` : "—"),
                            React.createElement("td", null, item.coverage_status)))))),
                React.createElement("h3", null, "Corporate actions and adjusted prices"),
                React.createElement("div", { className: "error-guidance" },
                    React.createElement("b", null, (_a = report.corporate_actions) === null || _a === void 0 ? void 0 :
                        _a.status,
                        " \u00B7 Adjusted prices: ", (_b = report.corporate_actions) === null || _b === void 0 ? void 0 :
                        _b.adjusted_price_status),
                    React.createElement("p", null, "Splits, bonuses, rights issues and dividends are not verified by the candle file alone. Treat long-history price comparisons as limited until adjustment evidence is independently reviewed.")),
                (report.issues || []).length > 0 && React.createElement("div", { className: "compat-group" },
                    React.createElement("h3", null, "Issues"),
                    React.createElement("ul", { className: "import-issue-list" }, report.issues.map((item, i) => React.createElement("li", { key: i },
                        item.severity,
                        " \u00B7 ",
                        item.code,
                        ": ",
                        item.detail)))),
                (report.warnings || []).length > 0 && React.createElement("div", { className: "compat-group" },
                    React.createElement("h3", null, "Warnings"),
                    React.createElement("ul", { className: "import-issue-list" }, report.warnings.map((item, i) => React.createElement("li", { key: i }, item)))),
                (report.limitations || []).length > 0 && React.createElement("details", null,
                    React.createElement("summary", null, "Read all limitations"),
                    React.createElement("ul", { className: "import-issue-list" }, report.limitations.map((item, i) => React.createElement("li", { key: i }, item)))),
                React.createElement("p", { className: "form-footnote" },
                    "Saved report: ",
                    React.createElement("code", null, result.report_path),
                    " \u00B7 SHA-256: ",
                    React.createElement("code", null, report.report_sha256))));
    }
    renderMarketData() {
        var _a, _b, _c, _d;
        const page = this.state.marketDataPage;
        const items = (page === null || page === void 0 ? void 0 : page.items) || [];
        const latest = (page === null || page === void 0 ? void 0 : page.latest_received_at) ? new Date(page.latest_received_at) : null;
        const ageSeconds = latest && !Number.isNaN(latest.getTime()) ? Math.max(0, Math.floor((Date.now() - latest.getTime()) / 1000)) : null;
        const latestAge = ageSeconds == null ? "No persisted events" : ageSeconds < 60 ? `${ageSeconds}s ago` : ageSeconds < 3600 ? `${Math.floor(ageSeconds / 60)}m ago` : `${Math.floor(ageSeconds / 3600)}h ago`;
        const price = (value) => value == null ? "—" : `₹${Number(value).toLocaleString("en-IN", { minimumFractionDigits: 2, maximumFractionDigits: 4 })}`;
        const start = page && page.total > 0 ? page.offset + 1 : 0;
        const end = page ? Math.min(page.offset + items.length, page.total) : 0;
        return React.createElement("div", { className: "section-content" },
            this.renderContextHelp("market"),
            React.createElement("section", { className: "panel market-data-intro" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "POSTGRESQL \u00B7 READ ONLY"),
                        React.createElement("h2", null, "Persisted market events")),
                    React.createElement("span", { className: "step-pill" }, "DATABASE RECORDS")),
                React.createElement("p", null, "Browse normalized quote events stored in the Trading Gate PostgreSQL database. This screen reads existing records only; it does not request live prices or contact a market-data provider."),
                React.createElement("div", { className: "help-callout" },
                    "To create demonstration records, start PostgreSQL and run ",
                    React.createElement("code", null, "go run ./cmd/tgsynthstream --symbols INFY,RELIANCE,TCS --ticks 5 --interval 250ms"),
                    " from another terminal. The provider label will be ",
                    React.createElement("code", null, "synthetic-stream"),
                    ".")),
            React.createElement("section", { className: "metrics" },
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Matching events"),
                        React.createElement("span", { className: "metric-icon" }, "\u25A4")),
                    React.createElement("strong", null, page ? page.total : "—"),
                    React.createElement("small", null, "Current filters")),
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Known providers"),
                        React.createElement("span", { className: "metric-icon" }, "\u2301")),
                    React.createElement("strong", null, (_b = (_a = page === null || page === void 0 ? void 0 : page.providers) === null || _a === void 0 ? void 0 : _a.length) !== null && _b !== void 0 ? _b : "—"),
                    React.createElement("small", null, "In persisted event history")),
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Known instruments"),
                        React.createElement("span", { className: "metric-icon" }, "\u25C8")),
                    React.createElement("strong", null, (_d = (_c = page === null || page === void 0 ? void 0 : page.instruments) === null || _c === void 0 ? void 0 : _c.length) !== null && _d !== void 0 ? _d : "—"),
                    React.createElement("small", null, "In persisted event history")),
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Latest received"),
                        React.createElement("span", { className: "metric-icon" }, "\u25F7")),
                    React.createElement("strong", { className: "market-age" }, latestAge),
                    React.createElement("small", null, (page === null || page === void 0 ? void 0 : page.latest_received_at) ? time(page.latest_received_at) : "No timestamp available"))),
            React.createElement("section", { className: "panel market-filter-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "FILTERS"),
                        React.createElement("h2", null, "Find stored events")),
                    React.createElement("button", { type: "button", className: "text-action", disabled: this.state.marketDataLoading, onClick: () => this.loadMarketEvents(0) }, "Refresh")),
                React.createElement("div", { className: "field-row" },
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "marketProvider" }, "Provider"),
                        React.createElement("select", { id: "marketProvider", value: this.state.marketProviderFilter, onChange: event => this.setState({ marketProviderFilter: event.target.value }) },
                            React.createElement("option", { value: "" }, "All providers"),
                            ((page === null || page === void 0 ? void 0 : page.providers) || []).map((provider) => React.createElement("option", { key: provider, value: provider }, provider)))),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "marketInstrument" }, "Instrument"),
                        React.createElement("select", { id: "marketInstrument", value: this.state.marketInstrumentFilter, onChange: event => this.setState({ marketInstrumentFilter: event.target.value }) },
                            React.createElement("option", { value: "" }, "All instruments"),
                            ((page === null || page === void 0 ? void 0 : page.instruments) || []).map((instrument) => React.createElement("option", { key: instrument, value: instrument }, instrument))))),
                React.createElement("div", { className: "import-actions" },
                    React.createElement("button", { className: "run-button", type: "button", disabled: this.state.marketDataLoading, onClick: () => this.loadMarketEvents(0) }, this.state.marketDataLoading ? "Loading database records…" : "Apply filters"),
                    React.createElement("button", { className: "text-action", type: "button", disabled: this.state.marketDataLoading, onClick: () => { this.setState({ marketProviderFilter: "", marketInstrumentFilter: "" }); this.loadMarketEvents(0, "", ""); } }, "Clear filters"))),
            React.createElement("section", { className: "panel market-events-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "NORMALIZED QUOTE EVENTS"),
                        React.createElement("h2", null, "Event history")),
                    React.createElement("span", { className: "step-pill" }, "READ ONLY")),
                this.state.marketDataLoading && React.createElement("p", { className: "form-footnote" }, "Loading records from PostgreSQL\u2026"),
                !this.state.marketDataLoading && !page && React.createElement("div", { className: "empty-state" },
                    React.createElement("b", null, "Market event history is not available yet."),
                    React.createElement("p", null,
                        "Confirm PostgreSQL is running, ",
                        React.createElement("code", null, "TRADING_GATE_DATABASE_URL"),
                        " points to the Trading Gate database, and the schema migration has been applied. Start the dashboard with ",
                        React.createElement("code", null, "go run ./cmd/tgweb --require-database"),
                        ", then refresh.")),
                !this.state.marketDataLoading && page && items.length === 0 && React.createElement("div", { className: "empty-state" },
                    React.createElement("b", null, "No matching market events."),
                    React.createElement("p", null, "Run the synthetic stream command or clear the filters to inspect other persisted records.")),
                page && items.length > 0 && React.createElement("div", { className: "compat-group" },
                    React.createElement("div", { className: "table-wrap" },
                        React.createElement("table", null,
                            React.createElement("thead", null,
                                React.createElement("tr", null,
                                    React.createElement("th", null, "ID"),
                                    React.createElement("th", null, "Provider"),
                                    React.createElement("th", null, "Instrument"),
                                    React.createElement("th", null, "Type"),
                                    React.createElement("th", null, "Last price"),
                                    React.createElement("th", null, "Bid"),
                                    React.createElement("th", null, "Ask"),
                                    React.createElement("th", null, "Exchange time"),
                                    React.createElement("th", null, "Received time"))),
                            React.createElement("tbody", null, items.map((item) => React.createElement("tr", { key: item.id },
                                React.createElement("td", null, item.id),
                                React.createElement("td", null, item.provider),
                                React.createElement("td", null,
                                    React.createElement("b", null, item.instrument)),
                                React.createElement("td", null, item.event_type),
                                React.createElement("td", null, price(item.last_price)),
                                React.createElement("td", null, price(item.bid)),
                                React.createElement("td", null, price(item.ask)),
                                React.createElement("td", null, time(item.exchange_time)),
                                React.createElement("td", null, time(item.received_at))))))),
                    React.createElement("div", { className: "market-pagination" },
                        React.createElement("span", null,
                            "Showing ",
                            start,
                            "\u2013",
                            end,
                            " of ",
                            page.total),
                        React.createElement("div", null,
                            React.createElement("button", { type: "button", className: "secondary-button", disabled: this.state.marketDataLoading || page.offset === 0, onClick: () => this.loadMarketEvents(Math.max(0, page.offset - page.limit)) }, "Previous"),
                            React.createElement("button", { type: "button", className: "secondary-button", disabled: this.state.marketDataLoading || !page.has_more, onClick: () => this.loadMarketEvents(page.offset + page.limit) }, "Next")))),
                React.createElement("p", { className: "form-footnote" }, "Exchange time is the event timestamp supplied by the provider. Received time is when Trading Gate persisted the event. The latest timestamp is not a live-feed health guarantee.")),
            React.createElement("section", { className: "panel candle-builder-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "PERSISTED EVENT AGGREGATION"),
                        React.createElement("h2", null, "Build quote-snapshot candles")),
                    React.createElement("span", { className: "step-pill" }, "CLOSED BUCKETS ONLY")),
                React.createElement("p", null, "Build immutable 1m, 5m or 15m OHLC snapshots from stored last-price events. This is not trade-price OHLC and does not create traded volume. An open interval is deferred until its end time has passed."),
                React.createElement("div", { className: "field-row candle-builder-grid" },
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "candleProvider" }, "Provider"),
                        React.createElement("select", { id: "candleProvider", value: this.state.marketCandleProvider, onChange: event => this.setState({ marketCandleProvider: event.target.value, marketCandlePage: null }) },
                            React.createElement("option", { value: "" }, "Select provider"),
                            ((page === null || page === void 0 ? void 0 : page.providers) || []).map((provider) => React.createElement("option", { key: provider, value: provider }, provider)))),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "candleInstrument" }, "Instrument"),
                        React.createElement("select", { id: "candleInstrument", value: this.state.marketCandleInstrument, onChange: event => this.setState({ marketCandleInstrument: event.target.value, marketCandlePage: null }) },
                            React.createElement("option", { value: "" }, "Select instrument"),
                            ((page === null || page === void 0 ? void 0 : page.instruments) || []).map((instrument) => React.createElement("option", { key: instrument, value: instrument }, instrument)))),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "candleInterval" }, "Interval"),
                        React.createElement("select", { id: "candleInterval", value: this.state.marketCandleInterval, onChange: event => this.setState({ marketCandleInterval: event.target.value, marketCandlePage: null }) },
                            React.createElement("option", { value: "1m" }, "1 minute"),
                            React.createElement("option", { value: "5m" }, "5 minutes"),
                            React.createElement("option", { value: "15m" }, "15 minutes"))),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "candleFrom" }, "From (local time)"),
                        React.createElement("input", { id: "candleFrom", type: "datetime-local", value: this.state.marketCandleFrom, onChange: event => this.setState({ marketCandleFrom: event.target.value }) })),
                    React.createElement("div", { className: "field" },
                        React.createElement("label", { htmlFor: "candleTo" }, "To (exclusive, local time)"),
                        React.createElement("input", { id: "candleTo", type: "datetime-local", value: this.state.marketCandleTo, onChange: event => this.setState({ marketCandleTo: event.target.value }) }))),
                React.createElement("div", { className: "help-callout" },
                    React.createElement("b", null, "Volume limitation:"),
                    " stored quote events contain last price, not traded quantity. Derived candles store volume as 0 with status ",
                    React.createElement("code", null, "UNAVAILABLE"),
                    ". Do not use these candles for volume-based research or treat them as exchange trade candles. Use aligned From/To times and a maximum range of 31 days."),
                React.createElement("div", { className: "import-actions" },
                    React.createElement("button", { type: "button", className: "run-button", disabled: this.state.marketCandleBuilding || this.state.marketCandleLoading || !this.state.marketCandleProvider || !this.state.marketCandleInstrument, onClick: () => this.buildQuoteCandles() }, this.state.marketCandleBuilding ? "Building closed candles…" : "Build candles from stored events"),
                    React.createElement("button", { type: "button", className: "text-action", disabled: this.state.marketCandleLoading || !this.state.marketCandleProvider || !this.state.marketCandleInstrument, onClick: () => this.loadQuoteCandles() }, this.state.marketCandleLoading ? "Loading…" : "Refresh candles")),
                this.state.marketCandleReport && React.createElement("div", { className: "import-stats" },
                    React.createElement("div", null,
                        React.createElement("span", null, "Source events"),
                        React.createElement("b", null, this.state.marketCandleReport.events_read)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Created"),
                        React.createElement("b", null, this.state.marketCandleReport.candles_created)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Already present"),
                        React.createElement("b", null, this.state.marketCandleReport.candles_already_present)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Open buckets deferred"),
                        React.createElement("b", null, this.state.marketCandleReport.pending_buckets)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Source kind"),
                        React.createElement("b", null, this.state.marketCandleReport.source_kind)),
                    React.createElement("div", null,
                        React.createElement("span", null, "Volume"),
                        React.createElement("b", null, this.state.marketCandleReport.volume_status)))),
            React.createElement("section", { className: "panel quote-candles-panel" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "POSTGRESQL \u00B7 DERIVED DATA"),
                        React.createElement("h2", null, "Persisted quote-snapshot candles")),
                    React.createElement("span", { className: "step-pill" }, "READ ONLY")),
                !this.state.marketCandlePage && React.createElement("div", { className: "empty-state" },
                    React.createElement("b", null, "No candle list loaded."),
                    React.createElement("p", null, "Choose a provider and instrument, then select Refresh candles or build candles from stored events.")),
                this.state.marketCandlePage && (this.state.marketCandlePage.items || []).length === 0 && React.createElement("div", { className: "empty-state" },
                    React.createElement("b", null, "No persisted candles for this selection."),
                    React.createElement("p", null, "Build candles from a closed range of stored quote events first.")),
                this.state.marketCandlePage && (this.state.marketCandlePage.items || []).length > 0 && React.createElement("div", { className: "table-wrap" },
                    React.createElement("table", null,
                        React.createElement("thead", null,
                            React.createElement("tr", null,
                                React.createElement("th", null, "Interval start"),
                                React.createElement("th", null, "Open"),
                                React.createElement("th", null, "High"),
                                React.createElement("th", null, "Low"),
                                React.createElement("th", null, "Close"),
                                React.createElement("th", null, "Volume"),
                                React.createElement("th", null, "Volume status"),
                                React.createElement("th", null, "Source events"),
                                React.createElement("th", null, "Final"))),
                        React.createElement("tbody", null, (this.state.marketCandlePage.items || []).map((item) => React.createElement("tr", { key: item.id },
                            React.createElement("td", null, time(item.candle_start)),
                            React.createElement("td", null, price(item.open)),
                            React.createElement("td", null, price(item.high)),
                            React.createElement("td", null, price(item.low)),
                            React.createElement("td", null, price(item.close)),
                            React.createElement("td", null, item.volume),
                            React.createElement("td", null, item.volume_status),
                            React.createElement("td", null, item.source_event_count),
                            React.createElement("td", null, item.is_final ? "YES" : "NO")))))),
                React.createElement("p", { className: "form-footnote" }, "Source: quote snapshots. These bars summarise observed last prices, not guaranteed trade OHLC. Volume remains unavailable. Existing candle identities are never silently replaced.")));
    }
    renderOverview() {
        var _a, _b, _c, _d;
        const cfg = this.state.config;
        return React.createElement("div", { className: "section-content" },
            this.renderContextHelp("overview"),
            React.createElement("section", { className: "metrics" },
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Go engine"),
                        React.createElement("span", { className: "metric-icon" }, "\u2301")),
                    React.createElement("strong", { className: this.state.connected ? "positive" : "negative" }, this.state.connected ? "CONNECTED" : "OFFLINE"),
                    React.createElement("small", null, "Local API \u00B7 loopback")),
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Historical datasets"),
                        React.createElement("span", { className: "metric-icon" }, "\u25A7")),
                    React.createElement("strong", null, (_b = (_a = cfg === null || cfg === void 0 ? void 0 : cfg.datasets) === null || _a === void 0 ? void 0 : _a.length) !== null && _b !== void 0 ? _b : "—"),
                    React.createElement("small", null, "Recognised local CSV files")),
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Cash-equity instruments"),
                        React.createElement("span", { className: "metric-icon" }, "\u25C8")),
                    React.createElement("strong", null, (_d = (_c = cfg === null || cfg === void 0 ? void 0 : cfg.instruments) === null || _c === void 0 ? void 0 : _c.length) !== null && _d !== void 0 ? _d : "—"),
                    React.createElement("small", null, "Resolved from instrument master")),
                React.createElement("article", { className: "metric-card" },
                    React.createElement("div", { className: "metric-top" },
                        React.createElement("span", null, "Operating mode"),
                        React.createElement("span", { className: "metric-icon" }, "\u25C9")),
                    React.createElement("strong", { className: "positive" }, "OFFLINE"),
                    React.createElement("small", null, "Historical CSV \u00B7 simulated fills only"))),
            React.createElement("div", { className: "workspace-grid" },
                React.createElement("section", { className: "panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "AVAILABLE MODULES"),
                            React.createElement("h2", null, "Research workspace"))),
                    React.createElement("div", { className: "module-list" },
                        React.createElement("button", { className: "module-card", onClick: () => this.setState({ activeTab: "simulation" }) },
                            React.createElement("span", { className: "module-icon" }, "\u25F7"),
                            React.createElement("span", null,
                                React.createElement("b", null, "Causal paper simulation"),
                                React.createElement("small", null, "Audit historical candles, replay events and inspect simulated fills.")),
                            React.createElement("span", { className: "module-arrow" }, "\u2192")),
                        React.createElement("button", { className: "module-card", onClick: () => this.setState({ activeTab: "decision" }) },
                            React.createElement("span", { className: "module-icon" }, "\u2316"),
                            React.createElement("span", null,
                                React.createElement("b", null, "Stock decision evaluator"),
                                React.createElement("small", null, "Run the existing 15:10 IST ATH and previous-day breakout/exit rules.")),
                            React.createElement("span", { className: "module-arrow" }, "\u2192")),
                        React.createElement("button", { className: "module-card", onClick: () => this.setState({ activeTab: "screener" }) },
                            React.createElement("span", { className: "module-icon" }, "\u2315"),
                            React.createElement("span", null,
                                React.createElement("b", null, "Historical stock screener"),
                                React.createElement("small", null, "Evaluate multiple supplied stock snapshots in one batch.")),
                            React.createElement("span", { className: "module-arrow" }, "\u2192")),
                        React.createElement("button", { className: "module-card", onClick: () => this.setState({ activeTab: "backtest" }) },
                            React.createElement("span", { className: "module-icon" }, "\u2197"),
                            React.createElement("span", null,
                                React.createElement("b", null, "Causal stock strategy backtest"),
                                React.createElement("small", null, "Run actual 15:10 ATH breakout and previous-day-low exit rules across sessions.")),
                            React.createElement("span", { className: "module-arrow" }, "\u2192")),
                        React.createElement("button", { className: "module-card", onClick: () => { this.setState({ activeTab: "data" }); this.loadImportCatalog(); } },
                            React.createElement("span", { className: "module-icon" }, "\u21E7"),
                            React.createElement("span", null,
                                React.createElement("b", null, "Historical data import"),
                                React.createElement("small", null, "Preview candle CSVs, map local instrument masters and discover immutable datasets.")),
                            React.createElement("span", { className: "module-arrow" }, "\u2192")),
                        React.createElement("button", { className: "module-card", onClick: () => { this.setState({ activeTab: "quality" }); this.loadQualityCatalog(); } },
                            React.createElement("span", { className: "module-icon" }, "\u2713"),
                            React.createElement("span", null,
                                React.createElement("b", null, "Historical data quality"),
                                React.createElement("small", null, "Assess integrity, instrument coverage, candle consistency and adjustment limitations.")),
                            React.createElement("span", { className: "module-arrow" }, "\u2192")),
                        React.createElement("button", { className: "module-card", onClick: () => { this.setState({ activeTab: "market" }); this.loadMarketEvents(0); } },
                            React.createElement("span", { className: "module-icon" }, "\u25C9"),
                            React.createElement("span", null,
                                React.createElement("b", null, "Persisted market data"),
                                React.createElement("small", null, "Inspect normalized quote events stored in PostgreSQL.")),
                            React.createElement("span", { className: "module-arrow" }, "\u2192")))),
                React.createElement("section", { className: "panel process-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "SYSTEM GUARDRAILS"),
                            React.createElement("h2", null, "Current boundaries"))),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "1"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Local historical data"),
                            React.createElement("p", null, "Only supplied CSV datasets and synthetic fixtures are used."))),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "2"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Fail-closed validation"),
                            React.createElement("p", null, "Dataset and history integrity checks run before evaluation."))),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "3"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Separated diagnostics and paper strategy"),
                            React.createElement("p", null, "The evaluator and screener are diagnostic; the separate causal stock backtest creates simulated paper orders only."))),
                    React.createElement("div", { className: "guardrail" },
                        React.createElement("span", null, "\u2713"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Paper-only guardrail"),
                            React.createElement("p", null, "No broker order API, credentials to dashboard, or real-money execution endpoint."))))));
    }
    renderSimulation() {
        var _a;
        const form = this.state.simulationForm;
        const cfg = this.state.config;
        const report = this.state.simulationReport;
        const audit = ((_a = report === null || report === void 0 ? void 0 : report.pipeline) === null || _a === void 0 ? void 0 : _a.audit) || {};
        const portfolio = (report === null || report === void 0 ? void 0 : report.portfolio) || {};
        const orders = portfolio.orders || [];
        const fills = portfolio.fills || [];
        const positions = Object.values(portfolio.positions || {});
        const analytics = (report === null || report === void 0 ? void 0 : report.analytics) || {};
        const input = (name, label, type = "text", extra = {}) => this.field(label, name, form[name], this.updateSimulation, type, extra);
        return React.createElement("div", { className: "section-content" },
            this.renderContextHelp("simulation"),
            React.createElement("div", { className: "workspace-grid" },
                React.createElement("section", { className: "panel form-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "HISTORICAL TEST"),
                            React.createElement("h2", null, "Configure paper simulation")),
                        React.createElement("span", { className: "step-pill" }, "OFFLINE")),
                    React.createElement("form", { onSubmit: this.runSimulation },
                        React.createElement("div", { className: "field" },
                            React.createElement("label", { htmlFor: "dataset" }, "Historical candle dataset"),
                            React.createElement("select", { id: "dataset", name: "dataset", value: form.dataset, onChange: this.updateSimulation }, ((cfg === null || cfg === void 0 ? void 0 : cfg.datasets) || []).map((file) => React.createElement("option", { key: file, value: file }, file))),
                            this.fieldHelp("dataset")),
                        React.createElement("div", { className: "field-row" },
                            input("provider", "Provider namespace"),
                            React.createElement("div", { className: "field" },
                                React.createElement("label", { htmlFor: "symbol" }, "Cash-equity symbol"),
                                React.createElement("select", { id: "symbol", name: "symbol", value: form.symbol, onChange: this.updateSimulation }, ((cfg === null || cfg === void 0 ? void 0 : cfg.instruments) || []).map((item) => React.createElement("option", { key: item.trading_symbol, value: item.trading_symbol },
                                    item.trading_symbol,
                                    " \u00B7 ",
                                    item.exchange))))),
                        React.createElement("div", { className: "field-row" },
                            React.createElement("div", { className: "field" },
                                React.createElement("label", { htmlFor: "interval" }, "Candle interval"),
                                React.createElement("select", { id: "interval", name: "interval", value: form.interval, onChange: this.updateSimulation }, ["1m", "5m", "15m", "30m", "1h"].map(v => React.createElement("option", { key: v }, v)))),
                            input("date", "Session date", "date")),
                        React.createElement("div", { className: "field-row" },
                            input("from", "Window start (IST)", "time"),
                            input("to", "Window end (IST)", "time")),
                        React.createElement("div", { className: "field-row" },
                            input("cash", "Starting cash (₹)", "number", { min: "0.01", step: "0.01" }),
                            input("quantity", "Entry quantity (shares)", "number", { min: "1", step: "1" })),
                        React.createElement("details", { className: "advanced" },
                            React.createElement("summary", null,
                                "Simulated risk limits ",
                                React.createElement("span", null, "Optional")),
                            React.createElement("div", { className: "field-row" },
                                input("max_order_value", "Maximum order value (₹)", "number", { min: "0", step: "0.01" }),
                                input("max_position_value", "Maximum position value (₹)", "number", { min: "0", step: "0.01" })),
                            React.createElement("div", { className: "field-row" },
                                input("max_gross_exposure", "Maximum gross exposure (₹)", "number", { min: "0", step: "0.01" }),
                                input("max_daily_loss", "Maximum loss from starting equity (₹)", "number", { min: "0", step: "0.01" })),
                            React.createElement("small", null, "Zero disables a limit. A breach stops the replay, cancels pending orders and preserves the report.")),
                        React.createElement("div", { className: "strategy-note" },
                            React.createElement("span", { className: "strategy-glyph" }, "\u2318"),
                            React.createElement("div", null,
                                React.createElement("b", null, "Strategy: Close momentum demo"),
                                React.createElement("p", null, "Pipeline smoke test only. It is not a validated or recommended strategy."))),
                        React.createElement("button", { className: "run-button", type: "submit", disabled: this.state.busy }, this.state.busy ? "Running audit and replay…" : "Run offline paper simulation"))),
                React.createElement("section", { className: "panel process-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "EXECUTION PIPELINE"),
                            React.createElement("h2", null, "Simulation stages"))),
                    ["Load and resolve instruments", "Audit dataset completeness", "Replay completed candles causally", "Queue paper orders after signal batches", "Fill at a later eligible candle open", "Mark the portfolio at final close"].map((label, i) => React.createElement("div", { className: "pipeline-step", key: label },
                        React.createElement("div", { className: "step-number" }, i + 1),
                        React.createElement("div", null,
                            React.createElement("b", null, label),
                            React.createElement("p", null, i === 3 ? "No order can fill on the candle that generated its signal." : i === 4 ? "Idealised bar-open fills; fees and slippage are not modelled." : "Processed by the existing Go domain packages.")))),
                    React.createElement("div", { className: "guardrail" },
                        React.createElement("span", null, "\u2713"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Audit gate"),
                            React.createElement("p", null, "Replay is not started unless the historical dataset audit passes."))))),
            report && React.createElement("section", { className: "results-section" },
                React.createElement("div", { className: "section-head" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "LATEST RUN"),
                        React.createElement("h2", null, "Simulation report")),
                    React.createElement("span", { className: `result-badge ${report.status === "COMPLETED" && audit.status === "PASS" ? "pass" : "fail"}` },
                        report.status || "ERROR",
                        " \u00B7 AUDIT ",
                        audit.status || "—")),
                React.createElement("div", { className: "result-metrics" },
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Ending equity"),
                        React.createElement("strong", null, money(report.ending_equity_paise)),
                        React.createElement("small", null, "Cash plus marked positions")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Cash balance"),
                        React.createElement("strong", null, money(portfolio.cash_paise)),
                        React.createElement("small", null, "Available simulated cash")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Realised P&L"),
                        React.createElement("strong", null, money(portfolio.realised_pnl_paise)),
                        React.createElement("small", null, "Closed simulated positions")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Unrealised P&L"),
                        React.createElement("strong", null, money(report.unrealised_pnl_paise)),
                        React.createElement("small", null, "Open positions at final mark"))),
                React.createElement("div", { className: "result-metrics" },
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Total return"),
                        React.createElement("strong", null,
                            safe(analytics.total_return_percent),
                            "%"),
                        React.createElement("small", null, "Starting-to-ending equity")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Maximum drawdown"),
                        React.createElement("strong", null,
                            safe(analytics.max_drawdown_percent),
                            "%"),
                        React.createElement("small", null, "Peak-to-trough equity")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Per-event volatility"),
                        React.createElement("strong", null,
                            safe(analytics.per_observation_volatility_percent),
                            "%"),
                        React.createElement("small", null, "Equity-return standard deviation")),
                    React.createElement("article", { className: "result-card" },
                        React.createElement("span", null, "Sharpe / Sortino"),
                        React.createElement("strong", null,
                            safe(analytics.sharpe_ratio),
                            " / ",
                            safe(analytics.sortino_ratio)),
                        React.createElement("small", null, "Per-event descriptive ratios; not annualised"))),
                React.createElement("div", { className: "panel audit-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "DATA QUALITY GATE"),
                            React.createElement("h3", null, "Audit details")),
                        React.createElement("span", { className: `result-badge ${audit.status === "PASS" ? "pass" : "fail"}` }, safe(audit.status))),
                    React.createElement("div", { className: "audit-stats" }, [["Input rows", audit.input_rows], ["Valid candles", audit.valid_candles], ["Missing bars", audit.missing_bars_total], ["Errors / warnings", `${audit.error_count || 0} / ${audit.warning_count || 0}`]].map(([label, value]) => React.createElement("div", { className: "audit-stat", key: label },
                        React.createElement("span", null, label),
                        React.createElement("b", null, safe(value))))),
                    (audit.findings || []).slice(0, 20).map((item, i) => React.createElement("div", { className: `finding ${item.severity === "ERROR" ? "error" : ""}`, key: i },
                        React.createElement("b", null, item.code),
                        " \u00B7 ",
                        item.message))),
                React.createElement("div", { className: "tables-grid" },
                    React.createElement("div", { className: "panel table-panel" },
                        React.createElement("div", { className: "panel-heading" },
                            React.createElement("div", null,
                                React.createElement("div", { className: "eyebrow" }, "SIMULATED ACTIVITY"),
                                React.createElement("h3", null,
                                    "Orders \u00B7 ",
                                    orders.length))),
                        React.createElement("div", { className: "table-wrap" },
                            React.createElement("table", null,
                                React.createElement("thead", null,
                                    React.createElement("tr", null,
                                        React.createElement("th", null, "Symbol"),
                                        React.createElement("th", null, "Side"),
                                        React.createElement("th", null, "Qty"),
                                        React.createElement("th", null, "Status"),
                                        React.createElement("th", null, "Created"))),
                                React.createElement("tbody", null, orders.length ? orders.map((o) => { var _a; return React.createElement("tr", { key: o.id },
                                    React.createElement("td", null, (_a = o.instrument) === null || _a === void 0 ? void 0 : _a.trading_symbol),
                                    React.createElement("td", null, o.side),
                                    React.createElement("td", null, o.quantity),
                                    React.createElement("td", null, o.status),
                                    React.createElement("td", null, time(o.created_at))); }) : React.createElement("tr", null,
                                    React.createElement("td", { colSpan: 5, className: "empty-row" }, "No simulated orders.")))))),
                    React.createElement("div", { className: "panel table-panel" },
                        React.createElement("div", { className: "panel-heading" },
                            React.createElement("div", null,
                                React.createElement("div", { className: "eyebrow" }, "NEXT-OPEN EXECUTION"),
                                React.createElement("h3", null,
                                    "Fills \u00B7 ",
                                    fills.length))),
                        React.createElement("div", { className: "table-wrap" },
                            React.createElement("table", null,
                                React.createElement("thead", null,
                                    React.createElement("tr", null,
                                        React.createElement("th", null, "Symbol"),
                                        React.createElement("th", null, "Side"),
                                        React.createElement("th", null, "Qty"),
                                        React.createElement("th", null, "Price"),
                                        React.createElement("th", null, "Time"))),
                                React.createElement("tbody", null, fills.length ? fills.map((f) => { var _a; return React.createElement("tr", { key: f.order_id },
                                    React.createElement("td", null, (_a = f.instrument) === null || _a === void 0 ? void 0 : _a.trading_symbol),
                                    React.createElement("td", null, f.side),
                                    React.createElement("td", null, f.quantity),
                                    React.createElement("td", null, money(f.price_paise)),
                                    React.createElement("td", null, time(f.timestamp))); }) : React.createElement("tr", null,
                                    React.createElement("td", { colSpan: 5, className: "empty-row" }, "No fills."))))))),
                React.createElement("div", { className: "panel raw-panel" },
                    React.createElement("details", null,
                        React.createElement("summary", null, "View complete JSON report"),
                        React.createElement("pre", null, JSON.stringify(report, null, 2))))));
    }
    renderDecision() {
        const form = this.state.decisionForm;
        const result = this.state.decisionResult;
        const cfg = this.state.config;
        const input = (name, label, type = "text") => this.field(label, name, String(form[name]), this.updateDecision, type);
        const historySelect = (name, label) => React.createElement("div", { className: "field" },
            React.createElement("label", { htmlFor: name }, label),
            React.createElement("select", { id: name, name: name, value: String(form[name]), onChange: this.updateDecision }, ((cfg === null || cfg === void 0 ? void 0 : cfg.datasets) || []).filter((f) => f.indexOf("stock_ath_") === 0).map((file) => React.createElement("option", { key: file }, file))));
        const decision = result === null || result === void 0 ? void 0 : result.decision;
        const ath = result === null || result === void 0 ? void 0 : result.ath;
        return React.createElement("div", { className: "section-content" },
            this.renderContextHelp("decision"),
            React.createElement("div", { className: "workspace-grid" },
                React.createElement("section", { className: "panel form-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "EXISTING STOCK RULES"),
                            React.createElement("h2", null, "Evaluate 15:10 IST decision")),
                        React.createElement("span", { className: "step-pill" }, "DIAGNOSTIC")),
                    React.createElement("form", { onSubmit: this.runDecision },
                        React.createElement("div", { className: "field" },
                            React.createElement("label", { htmlFor: "instrument" }, "Cash-equity instrument"),
                            React.createElement("select", { id: "instrument", name: "instrument", value: `${form.provider}|${form.exchange}|${form.segment}|${form.instrument}`, onChange: this.updateDecisionInstrument }, ((cfg === null || cfg === void 0 ? void 0 : cfg.instruments) || []).map((item) => React.createElement("option", { key: `${item.provider}|${item.exchange}|${item.segment}|${item.trading_symbol}`, value: `${item.provider}|${item.exchange}|${item.segment}|${item.trading_symbol}` },
                                item.trading_symbol,
                                " \u00B7 ",
                                item.exchange))),
                            React.createElement("small", { className: "field-help" }, "The local instrument master supplies this identity. Only supported cash-equity instruments are shown.")),
                        input("observed_at", "Decision snapshot timestamp (RFC3339)"),
                        React.createElement("div", { className: "field-row" },
                            input("current_price", "Observed price (₹)", "number"),
                            input("previous_day_high", "Previous day high (₹)", "number")),
                        React.createElement("div", { className: "field-row" }, input("previous_day_low", "Previous day low (₹)", "number")),
                        React.createElement("label", { className: "check-field" },
                            React.createElement("input", { type: "checkbox", name: "position_open", checked: form.position_open, onChange: this.updateDecision }),
                            " Existing paper position is open"),
                        !form.position_open && React.createElement("div", { className: "section-content" },
                            React.createElement("div", { className: "strategy-note" },
                                React.createElement("span", { className: "strategy-glyph" }, "\u2316"),
                                React.createElement("div", null,
                                    React.createElement("b", null, "ATH history inputs"),
                                    React.createElement("p", null, "Only completed daily, weekly and monthly periods before the decision snapshot are eligible."))),
                            React.createElement("div", { className: "field-row" },
                                historySelect("daily_dataset", "Daily history CSV"),
                                historySelect("weekly_dataset", "Weekly history CSV")),
                            historySelect("monthly_dataset", "Monthly history CSV")),
                        React.createElement("button", { className: "run-button", type: "submit", disabled: this.state.busy }, this.state.busy ? "Evaluating existing rules…" : "Evaluate stock decision"),
                        React.createElement("p", { className: "form-footnote" }, "Must be within 15:10:00\u201315:10:59 Asia/Kolkata. No order is created."))),
                React.createElement("section", { className: "panel process-panel" },
                    React.createElement("div", { className: "panel-heading" },
                        React.createElement("div", null,
                            React.createElement("div", { className: "eyebrow" }, "RULE SUMMARY"),
                            React.createElement("h2", null, "What the evaluator checks"))),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "1"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Flat portfolio \u00B7 entry candidate"),
                            React.createElement("p", null, "Current price must be at/above the historical high on daily, weekly and monthly histories, and strictly above the previous trading day's high."))),
                    React.createElement("div", { className: "pipeline-line" }),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "2"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Existing position \u00B7 exit candidate"),
                            React.createElement("p", null, "Exit candidate when the 15:10 snapshot price is strictly below the previous trading day's low. ATH history is not needed."))),
                    React.createElement("div", { className: "pipeline-line" }),
                    React.createElement("div", { className: "pipeline-step" },
                        React.createElement("div", { className: "step-number" }, "3"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Otherwise no action / hold"),
                            React.createElement("p", null, "Equality does not satisfy the strict previous-day breakout or exit comparison."))),
                    React.createElement("div", { className: "guardrail" },
                        React.createElement("span", null, "\u2713"),
                        React.createElement("div", null,
                            React.createElement("b", null, "Historical look-ahead guard"),
                            React.createElement("p", null, "The Go evaluator rejects history containing the current daily, weekly or monthly period."))))),
            result && decision && React.createElement("section", { className: "panel decision-result" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "STOCK DECISION OUTPUT"),
                        React.createElement("h2", null,
                            decision.instrument,
                            " \u00B7 ",
                            decision.decision_key)),
                    React.createElement("span", { className: `result-badge ${decision.action === "ENTRY_CANDIDATE" || decision.action === "EXIT_CANDIDATE" ? "pass" : "idle"}` }, decision.action)),
                React.createElement("div", { className: "decision-summary" },
                    React.createElement("div", null,
                        React.createElement("span", null, "Observed at"),
                        React.createElement("b", null, time(decision.observed_at))),
                    React.createElement("div", null,
                        React.createElement("span", null, "Current price"),
                        React.createElement("b", null, money(Math.round(decision.current_price * 100)))),
                    React.createElement("div", null,
                        React.createElement("span", null, "Position open"),
                        React.createElement("b", null, decision.position_open ? "YES" : "NO")),
                    React.createElement("div", null,
                        React.createElement("span", null, "ATH eligible"),
                        React.createElement("b", null, decision.ath_eligible == null ? "NOT CHECKED" : decision.ath_eligible ? "YES" : "NO"))),
                React.createElement("h3", null, "Decision reasons"),
                React.createElement("ul", { className: "reason-list" }, (decision.reasons || []).map((reason, i) => React.createElement("li", { key: i }, reason))),
                ath && React.createElement("div", { className: "section-content" },
                    React.createElement("h3", null, "Completed-history ATH checks"),
                    React.createElement("div", { className: "table-wrap" },
                        React.createElement("table", null,
                            React.createElement("thead", null,
                                React.createElement("tr", null,
                                    React.createElement("th", null, "Timeframe"),
                                    React.createElement("th", null, "Bars checked"),
                                    React.createElement("th", null, "Historical high"),
                                    React.createElement("th", null, "Observed price"),
                                    React.createElement("th", null, "At / above high"))),
                            React.createElement("tbody", null, [ath.daily, ath.weekly, ath.monthly].map((row) => React.createElement("tr", { key: row.timeframe },
                                React.createElement("td", null, row.timeframe),
                                React.createElement("td", null, row.bars_checked),
                                React.createElement("td", null, row.historical_high.toFixed(2)),
                                React.createElement("td", null, row.current_price.toFixed(2)),
                                React.createElement("td", null, row.at_or_above_historical_high ? "PASS" : "FAIL"))))))),
                React.createElement("p", { className: "form-footnote" }, result.note),
                React.createElement("div", { className: "raw-panel" },
                    React.createElement("details", null,
                        React.createElement("summary", null, "View decision JSON"),
                        React.createElement("pre", null, JSON.stringify(result, null, 2))))));
    }
    render() {
        const tab = this.state.activeTab;
        return React.createElement("div", { className: "shell" },
            React.createElement("a", { href: "#main-content", className: "skip-link" }, "Skip to main content"),
            React.createElement("aside", { className: "sidebar" },
                React.createElement("div", { className: "brand" },
                    React.createElement("div", { className: "brand-mark" }, "TG"),
                    React.createElement("div", null,
                        React.createElement("strong", null, "TRADING GATE"),
                        React.createElement("span", null, "RESEARCH CONSOLE"))),
                React.createElement("div", { className: "nav-label" }, "WORKSPACE"),
                React.createElement("nav", { className: "nav-menu", "aria-label": "Main navigation" }, [['overview', '◫', 'Overview'], ['simulation', '◷', 'Paper simulation'], ['decision', '⌖', 'Stock decision'], ['screener', '⌕', 'Stock screener'], ['backtest', '↗', 'Stock backtest'], ['data', '⇧', 'Data import'], ['quality', '✓', 'Data quality'], ['market', '◉', 'Market data'], ['help', '?', 'Help & guide']].map(([id, icon, label]) => React.createElement("button", { key: id, type: "button", className: `nav-item ${tab === id ? 'active' : ''}`, "aria-current": tab === id ? 'page' : undefined, "aria-controls": "main-content", onClick: () => { this.setState({ activeTab: id, error: '', success: '' }); if (id === "quality")
                        this.loadQualityCatalog(); if (id === "market")
                        this.loadMarketEvents(0); } },
                    React.createElement("span", { "aria-hidden": "true" }, icon),
                    label))),
                React.createElement("div", { className: "sidebar-bottom" },
                    React.createElement("div", { className: "mode-dot" }),
                    React.createElement("div", null,
                        React.createElement("b", null, "Offline environment"),
                        React.createElement("small", null, "No broker connection")))),
            React.createElement("main", { className: "main", id: "main-content", tabIndex: -1 },
                React.createElement("header", { className: "topbar" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "LOCAL DEVELOPMENT / V0.59.1"),
                        React.createElement("h1", null, tab === 'overview' ? 'Research dashboard' : tab === 'simulation' ? 'Paper simulation' : tab === 'screener' ? 'Historical stock screener' : tab === 'backtest' ? 'Stock strategy backtest' : tab === 'data' ? 'Historical data import' : tab === 'quality' ? 'Historical data quality' : tab === 'market' ? 'Persisted market data' : tab === 'help' ? 'Help & guide' : 'Stock decision evaluator')),
                    React.createElement("div", { className: "top-status", role: "status", "aria-live": "polite" },
                        React.createElement("span", { className: `pulse ${this.state.connected ? 'connected' : 'disconnected'}`, "aria-hidden": "true" }),
                        React.createElement("span", null, this.state.connected ? 'Local Go engine connected' : this.state.configLoading ? 'Connecting to local engine…' : 'Local Go engine unavailable'),
                        !this.state.connected && !this.state.configLoading && React.createElement("button", { type: "button", className: "retry-button", onClick: () => window.location.reload() }, "Retry"))),
                React.createElement("section", { className: "notice" },
                    React.createElement("div", { className: "notice-icon" }, "i"),
                    React.createElement("div", null,
                        React.createElement("b", null, "Local research environment"),
                        React.createElement("p", null, "PostgreSQL market events and quote-snapshot candles \u00B7 historical research \u00B7 synthetic event capture. No live data or broker connectivity.")),
                    React.createElement("span", { className: "notice-tag" }, "PAPER ONLY")),
                this.state.error && React.createElement("div", { className: "compat-group" },
                    React.createElement("div", { className: "error-banner", role: "alert", "aria-live": "assertive" }, this.state.error),
                    this.renderErrorGuidance()),
                this.state.success && React.createElement("div", { className: "success-banner", role: "status", "aria-live": "polite" }, this.state.success),
                tab === 'overview' ? this.renderOverview() : tab === 'simulation' ? this.renderSimulation() : tab === 'screener' ? this.renderScreener() : tab === 'backtest' ? this.renderStockBacktest() : tab === 'data' ? this.renderDataImport() : tab === 'quality' ? this.renderDataQuality() : tab === 'market' ? this.renderMarketData() : tab === 'help' ? this.renderHelp() : this.renderDecision(),
                React.createElement("footer", null,
                    "TRADING GATE ",
                    React.createElement("span", null, "\u00B7"),
                    " React + TypeScript ",
                    React.createElement("span", null, "\u00B7"),
                    " Gin API ",
                    React.createElement("span", null, "\u00B7"),
                    " v0.59.1 ",
                    React.createElement("span", null, "\u00B7"),
                    " ",
                    React.createElement("a", { href: "/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf", target: "_blank", rel: "noreferrer" }, "User manual"),
                    " ",
                    React.createElement("span", null, "\u00B7"),
                    " Synthetic fixtures are not market data")));
    }
}
ReactDOM.render(React.createElement(App, null), document.getElementById("root"));
