const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.resolve(__dirname, '../..');
const app = fs.readFileSync(path.join(root, 'internal/webapp/web/app.js'), 'utf8');
const html = fs.readFileSync(path.join(root, 'internal/webapp/web/index.html'), 'utf8');
const css = fs.readFileSync(path.join(root, 'internal/webapp/web/styles.css'), 'utf8');

test('dashboard exposes eight workspace screens plus the help guide', () => {
  for (const entry of ["'overview', '◫', 'Overview'", "'simulation', '◷', 'Paper simulation'", "'decision', '⌖', 'Stock decision'", "'screener', '⌕', 'Stock screener'", "'backtest', '↗', 'Stock backtest'", "'data', '⇧', 'Data import'", "'quality', '✓', 'Data quality'", "'market', '◉', 'Market data'"]) {
    assert.ok(app.includes(entry), `navigation entry missing: ${entry}`);
  }
  for (const renderer of ['renderOverview', 'renderSimulation', 'renderDecision', 'renderScreener', 'renderStockBacktest', 'renderDataImport', 'renderDataQuality', 'renderMarketData', 'renderHelp']) {
    assert.ok(app.includes(`${renderer}()`), `${renderer} renderer missing`);
  }
});

test('dashboard has accessible navigation and a keyboard skip link', () => {
  assert.match(app, /className: "skip-link"/);
  assert.match(app, /aria-label": "Main navigation"/);
  assert.match(app, /"aria-current": tab === id \? 'page'/);
  assert.match(app, /id: "main-content", tabIndex: -1/);
  assert.match(html, /name="viewport"/);
});

test('mobile layout keeps the navigation visible and horizontally scrollable', () => {
  assert.match(css, /\.sidebar \.nav-menu\{display:flex;flex-direction:row/);
  assert.match(css, /overflow-x:auto/);
  assert.match(css, /\.sidebar \.nav-item\{display:flex/);
});

test('all dashboard API requests use one defensive JSON response reader', () => {
  assert.match(app, /async function readAPIResponse\(response, operation\)/);
  assert.match(app, /const body = await response\.text\(\)/);
  assert.match(app, /server returned an unreadable response/);
  assert.match(app, /server returned an empty response/);
  assert.equal((app.match(/await readAPIResponse\(response,/g) || []).length, 14,
    'all action handlers should use the shared defensive response reader');
  assert.doesNotMatch(app, /response\.json\(\)/, 'direct response.json() bypasses defensive error handling');
});

test('screen actions provide completion feedback and do not retain stale results', () => {
  for (const resultState of ['simulationReport: null', 'decisionResult: null', 'screenerResult: null', 'backtestReport: null']) {
    assert.ok(app.includes(resultState), `missing stale-result reset: ${resultState}`);
  }
  assert.match(app, /className: "success-banner", role: "status"/);
  assert.match(app, /className: "error-banner", role: "alert"/);
});

test('dashboard clearly declares local offline mode and current UI version', () => {
  assert.match(app, /LOCAL DEVELOPMENT \/ V0\.59\.1/);
  assert.match(app, /No live data or broker connectivity/);
  assert.match(app, /No broker connection/);
});


test('defensive API response reader handles JSON success, server errors, invalid bodies and empty bodies', async () => {
  const helperSource = app.match(/async function readAPIResponse\([\s\S]*?\n}/);
  assert.ok(helperSource, 'readAPIResponse helper not found');
  const readAPIResponse = vm.runInNewContext(`${helperSource[0]}\nreadAPIResponse`, {});

  const ok = await readAPIResponse({ ok: true, status: 200, text: async () => '{"ready":true}' }, 'Load failed');
  assert.equal(ok.ready, true);

  await assert.rejects(
    readAPIResponse({ ok: false, status: 422, text: async () => '{"error":"dataset rejected"}' }, 'Run failed'),
    /dataset rejected/
  );
  await assert.rejects(
    readAPIResponse({ ok: false, status: 502, text: async () => '<html>gateway error</html>' }, 'Run failed'),
    /unreadable response \(HTTP 502\)/
  );
  await assert.rejects(
    readAPIResponse({ ok: true, status: 200, text: async () => '' }, 'Run failed'),
    /empty response/
  );
});


test('v0.59 retains the in-dashboard help guide and links to both complete manuals', () => {
  assert.match(app, /\['help', '\?', 'Help & guide'\]/);
  assert.match(app, /renderHelp\(\)/);
  assert.match(app, /Trading_Gate_v0\.53_Complete_User_Manual\.pdf/);
  assert.match(app, /Trading_Gate_v0\.53_Complete_User_Manual\.docx/);
  assert.match(app, /USER GUIDE \\u00B7 V0\.59\.1/);
});

test('every existing workspace screen has contextual help', () => {
  for (const screen of ['overview', 'simulation', 'decision', 'screener', 'backtest', 'data', 'quality', 'market']) {
    assert.ok(app.includes(`renderContextHelp("${screen}")`), `contextual help missing for ${screen}`);
  }
  assert.match(app, /Need help with this screen\?/);
  assert.match(app, /Open the full Help & guide/);
});

test('help guide distinguishes dashboard, CLI-only and unavailable features', () => {
  assert.match(app, /Available in the dashboard/);
  assert.match(app, /Available from the command line \(CLI-only workflows\)/);
  assert.match(app, /Not available in this application/);
  assert.match(app, /no manual Buy\/Sell ticket/i);
  assert.match(app, /No broker connection/);
});

test('field definitions and error recovery guidance are available in the UI', () => {
  assert.match(app, /FIELD_HELP/);
  assert.match(app, /Maximum gross exposure/);
  assert.match(app, /renderErrorGuidance/);
  assert.match(app, /The dashboard cannot reach the local Go server/);
  assert.match(app, /The input data did not pass validation/);
});

test('dashboard and frontend package identify release v0.59', () => {
  assert.match(app, /LOCAL DEVELOPMENT \/ V0\.59\.1/);
  assert.match(app, /v0\.59\.1/);
});


test('v0.59 retains the data import screen is wired to local import APIs', () => {
  assert.match(app, /renderDataImport\(\)/);
  assert.match(app, /Historical data import/);
  assert.match(app, /\/api\/import\/catalog/);
  assert.match(app, /\/api\/import\/candles\/preview/);
  assert.match(app, /\/api\/import\/candles\/publish/);
  assert.match(app, /\/api\/import\/instruments\/preview/);
  assert.match(app, /\/api\/import\/instruments\/publish/);
});

test('data import UI distinguishes preview, publication and dataset discovery', () => {
  assert.match(app, /Preview CSV/);
  assert.match(app, /Publish immutable dataset/);
  assert.match(app, /Preview instrument mapping/);
  assert.match(app, /Publish normalized master/);
  assert.match(app, /Existing dashboard simulation selectors still use CSV files directly inside/);
  assert.match(app, /does not automatically replace the active dashboard master/);
});

test('data import UI makes local-only and no-overwrite boundaries clear', () => {
  assert.match(app, /testdata/);
  assert.match(app, /Existing dataset names cannot be replaced/);
  assert.match(app, /No broker/);
  assert.match(app, /This screen reads local files only/);
});


test('data quality screen is connected to local assessment APIs', () => {
  assert.match(app, /renderDataQuality\(\)/);
  assert.match(app, /\/api\/quality\/catalog/);
  assert.match(app, /\/api\/quality\/certify/);
  assert.match(app, /Run quality assessment/);
  assert.match(app, /Historical data quality/);
});

test('quality report distinguishes checks from research approval and corporate-action evidence', () => {
  assert.match(app, /report\.research_eligibility/);
  assert.match(app, /corporate_actions/);
  assert.match(app, /Adjusted prices:/);
  assert.match(app, /200-daily-bar minimum remains unchanged/);
  assert.match(app, /A quality report is evidence only/);
});

test('quality UI presents instrument-level and interval-level findings', () => {
  assert.match(app, /Instrument-level assessment/);
  assert.match(app, /Interval-level coverage and OHLCV summary/);
  assert.match(app, /Missing sessions/);
  assert.match(app, /Zero volume/);
});


test('v0.59 declares the Gin and PostgreSQL platform endpoints', () => {
  const goMod = fs.readFileSync(path.join(root, 'go.mod'), 'utf8');
  const ginServer = fs.readFileSync(path.join(root, 'internal/platform/ginapp/server.go'), 'utf8');
  const dbConfig = fs.readFileSync(path.join(root, 'internal/persistence/config.go'), 'utf8');
  assert.match(goMod, /github\.com\/gin-gonic\/gin v1\.11\.0/);
  assert.match(goMod, /gorm\.io\/gorm v1\.25\.12/);
  assert.match(goMod, /gorm\.io\/driver\/postgres v1\.5\.11/);
  assert.match(ginServer, /api\/platform\/health/);
  assert.match(ginServer, /api\/platform\/database/);
  assert.match(dbConfig, /TRADING_GATE_DATABASE_URL/);
});

test('v0.59 keeps live broker connectivity and real-order routes disabled', () => {
  const ginServer = fs.readFileSync(path.join(root, 'internal/platform/ginapp/server.go'), 'utf8');
  const provider = fs.readFileSync(path.join(root, 'internal/marketstream/provider.go'), 'utf8');
  assert.match(ginServer, /"broker_connected":\s*false/);
  assert.match(ginServer, /"broker_order_api_exposed":\s*false/);
  assert.match(provider, /must not expose order-placement methods/);
  assert.match(app, /No broker connection/);
});

test('market data dashboard screen reads persisted PostgreSQL events through the Gin API', () => {
  assert.match(app, /\['market', '◉', 'Market data'\]/);
  assert.match(app, /renderMarketData\(\)/);
  assert.match(app, /\/api\/market-data\/events/);
  assert.match(app, /marketDataPage/);
  assert.match(app, /latest_received_at/);
  assert.match(app, /page\.has_more/);
});

test('market data screen supports provider and instrument filters plus bounded pagination', () => {
  assert.match(app, /marketProviderFilter/);
  assert.match(app, /marketInstrumentFilter/);
  assert.match(app, /limit", "25"/);
  assert.match(app, /Previous/);
  assert.match(app, /Next/);
  assert.match(app, /Apply filters/);
});

test('market data UI is explicit that records are persisted history, not live quotes', () => {
  assert.match(app, /Persisted market events/);
  assert.match(app, /does not request live prices or contact a market-data provider/);
  assert.match(app, /latest timestamp is not a live-feed health guarantee/);
  assert.match(app, /synthetic-stream/);
});

test('market data help and feature availability describe PostgreSQL requirements', () => {
  assert.match(app, /market: \{ title: "Inspecting PostgreSQL market events and candles"/);
  assert.match(app, /PostgreSQL market-event inspection and quote-snapshot candle aggregation/);
  assert.match(app, /TRADING_GATE_DATABASE_URL/);
});

test('dashboard bundle stays compatible with the bundled React 16.0 runtime', () => {
  assert.doesNotMatch(app, /React\.Fragment/, 'React 16.0 does not provide React.Fragment');
  assert.match(app, /compat-group/, 'fragment fallback wrappers should be compiled into the bundle');
  assert.match(css, /\.compat-group\{display:contents\}/, 'compatibility wrapper should not change the visual layout');
});


test('v0.59.1 exposes quote-event candle build and read APIs', () => {
  const ginServer = fs.readFileSync(path.join(root, 'internal/platform/ginapp/server.go'), 'utf8');
  const candleRoutes = fs.readFileSync(path.join(root, 'internal/platform/ginapp/candles.go'), 'utf8');
  assert.match(ginServer, /GET\("\/api\/market-data\/candles", s\.marketDataCandles\)/);
  assert.match(ginServer, /POST\("\/api\/market-data\/candles\/build", s\.buildMarketDataCandles\)/);
  assert.match(candleRoutes, /MaxBytesReader/);
  assert.match(candleRoutes, /DisallowUnknownFields/);
  assert.match(candleRoutes, /sameOriginOrNoOrigin/);
});

test('market data screen can build and inspect persisted quote-snapshot candles', () => {
  assert.match(app, /Build quote-snapshot candles/);
  assert.match(app, /Build candles from stored events/);
  assert.match(app, /\/api\/market-data\/candles\/build/);
  assert.match(app, /\/api\/market-data\/candles\?/);
  assert.match(app, /marketCandleInterval/);
  assert.match(app, /marketCandleFrom/);
  assert.match(app, /marketCandleTo/);
});

test('quote-snapshot candles explicitly report unavailable trade volume', () => {
  const builder = fs.readFileSync(path.join(root, 'internal/marketdata/quote_aggregation.go'), 'utf8');
  const persistence = fs.readFileSync(path.join(root, 'internal/persistence/candle_builder.go'), 'utf8');
  assert.match(builder, /QUOTE_SNAPSHOT/);
  assert.match(builder, /UNAVAILABLE/);
  assert.match(builder, /must not be interpreted as zero traded volume/);
  assert.match(persistence, /SourceEventDigest/);
  assert.match(persistence, /ErrQuoteCandleEvidenceConflict/);
});
