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
            backtestDates: "2026-12-18, 2026-12-21", backtestCash: "100000", backtestQuantity: "1", backtestMaxOrder: "0", backtestMaxPosition: "0", backtestMaxGross: "0", backtestMaxDailyLoss: "0", backtestReport: null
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
            backtest: { title: "Preparing a stock backtest", intro: "This is the dashboard's rule-based multi-session stock paper simulation. It can create internal simulated orders and fills, but cannot place real orders.", steps: ["Select a multi-day 1-minute cash-equity dataset and the instrument-master provider.", "Enter chronological session dates and the completed daily, weekly and monthly history files.", "Set starting simulated cash, share quantity and any optional risk limits, then run the audit and replay.", "Read each session audit before interpreting fills, equity, realised P&L or drawdown. Fees and slippage are not currently modelled."] }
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
                React.createElement("div", { className: "eyebrow" }, "USER GUIDE \u00B7 V0.56"),
                React.createElement("h2", null, "Learn how to use Trading Gate"),
                React.createElement("p", null, "Plain-language guidance for the dashboard, historical data, paper simulations, reports and common problems."),
                React.createElement("div", { className: "help-links" },
                    React.createElement("a", { className: "run-button help-link-button", href: "/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf", target: "_blank", rel: "noreferrer" }, "Open complete PDF manual"),
                    React.createElement("a", { className: "secondary-link", href: "/manual/Trading_Gate_v0.53_Complete_User_Manual.docx", download: true }, "Download editable Word manual")),
                React.createElement("p", { className: "help-note" }, "The full manual was written for v0.53. This page adds v0.56 interface guidance. Some screenshots or labels in the manual may differ slightly from this release.")),
            React.createElement("section", { className: "panel help-section" },
                React.createElement("div", { className: "panel-heading" },
                    React.createElement("div", null,
                        React.createElement("div", { className: "eyebrow" }, "QUICK START"),
                        React.createElement("h2", null, "Start the application"))),
                React.createElement("ol", { className: "help-steps" },
                    React.createElement("li", null,
                        "Open a terminal in the v0.56 project directory that contains ",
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
                        React.createElement("li", null, "Contextual help and complete PDF/Word manuals."))),
                React.createElement("div", { className: "availability-group" },
                    React.createElement("h3", null, "Available from the command line (CLI-only workflows)"),
                    React.createElement("ul", null,
                        React.createElement("li", null, "CSV ingestion, dataset audit, provenance and registry operations."),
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
                            "Place a supported CSV in the project's ",
                            React.createElement("code", null, "testdata"),
                            " directory. The selector lists files recognised as candle data; unrelated CSVs are omitted.")),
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
                React.createElement("b", null, "Trading Gate v0.56 \u00B7 Offline historical research and paper simulation."),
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
                React.createElement("nav", { className: "nav-menu", "aria-label": "Main navigation" }, [['overview', '◫', 'Overview'], ['simulation', '◷', 'Paper simulation'], ['decision', '⌖', 'Stock decision'], ['screener', '⌕', 'Stock screener'], ['backtest', '↗', 'Stock backtest'], ['help', '?', 'Help & guide']].map(([id, icon, label]) => React.createElement("button", { key: id, type: "button", className: `nav-item ${tab === id ? 'active' : ''}`, "aria-current": tab === id ? 'page' : undefined, "aria-controls": "main-content", onClick: () => this.setState({ activeTab: id, error: '', success: '' }) },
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
                        React.createElement("div", { className: "eyebrow" }, "LOCAL DEVELOPMENT / V0.56"),
                        React.createElement("h1", null, tab === 'overview' ? 'Research dashboard' : tab === 'simulation' ? 'Paper simulation' : tab === 'screener' ? 'Historical stock screener' : tab === 'backtest' ? 'Stock strategy backtest' : tab === 'help' ? 'Help & guide' : 'Stock decision evaluator')),
                    React.createElement("div", { className: "top-status", role: "status", "aria-live": "polite" },
                        React.createElement("span", { className: `pulse ${this.state.connected ? 'connected' : 'disconnected'}`, "aria-hidden": "true" }),
                        React.createElement("span", null, this.state.connected ? 'Local Go engine connected' : this.state.configLoading ? 'Connecting to local engine…' : 'Local Go engine unavailable'),
                        !this.state.connected && !this.state.configLoading && React.createElement("button", { type: "button", className: "retry-button", onClick: () => window.location.reload() }, "Retry"))),
                React.createElement("section", { className: "notice" },
                    React.createElement("div", { className: "notice-icon" }, "i"),
                    React.createElement("div", null,
                        React.createElement("b", null, "Local research environment"),
                        React.createElement("p", null, "Historical CSV files \u00B7 causal replay \u00B7 long-only cash-equity paper simulation \u00B7 15:10 stock strategy backtest. No live data or broker connectivity.")),
                    React.createElement("span", { className: "notice-tag" }, "PAPER ONLY")),
                this.state.error && React.createElement(React.Fragment, null,
                    React.createElement("div", { className: "error-banner", role: "alert", "aria-live": "assertive" }, this.state.error),
                    this.renderErrorGuidance()),
                this.state.success && React.createElement("div", { className: "success-banner", role: "status", "aria-live": "polite" }, this.state.success),
                tab === 'overview' ? this.renderOverview() : tab === 'simulation' ? this.renderSimulation() : tab === 'screener' ? this.renderScreener() : tab === 'backtest' ? this.renderStockBacktest() : tab === 'help' ? this.renderHelp() : this.renderDecision(),
                React.createElement("footer", null,
                    "TRADING GATE ",
                    React.createElement("span", null, "\u00B7"),
                    " React + TypeScript ",
                    React.createElement("span", null, "\u00B7"),
                    " Local Go engine ",
                    React.createElement("span", null, "\u00B7"),
                    " v0.56 ",
                    React.createElement("span", null, "\u00B7"),
                    " ",
                    React.createElement("a", { href: "/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf", target: "_blank", rel: "noreferrer" }, "User manual"),
                    " ",
                    React.createElement("span", null, "\u00B7"),
                    " Synthetic fixtures are not market data")));
    }
}
ReactDOM.render(React.createElement(App, null), document.getElementById("root"));
