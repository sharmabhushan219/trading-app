const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.resolve(__dirname, '../..');
const app = fs.readFileSync(path.join(root, 'internal/webapp/web/app.js'), 'utf8');
const html = fs.readFileSync(path.join(root, 'internal/webapp/web/index.html'), 'utf8');
const css = fs.readFileSync(path.join(root, 'internal/webapp/web/styles.css'), 'utf8');

test('dashboard exposes seven workspace screens plus the help guide', () => {
  for (const entry of ["'overview', '◫', 'Overview'", "'simulation', '◷', 'Paper simulation'", "'decision', '⌖', 'Stock decision'", "'screener', '⌕', 'Stock screener'", "'backtest', '↗', 'Stock backtest'", "'data', '⇧', 'Data import'", "'quality', '✓', 'Data quality'"]) {
    assert.ok(app.includes(entry), `navigation entry missing: ${entry}`);
  }
  for (const renderer of ['renderOverview', 'renderSimulation', 'renderDecision', 'renderScreener', 'renderStockBacktest', 'renderDataImport', 'renderDataQuality', 'renderHelp']) {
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
  assert.equal((app.match(/await readAPIResponse\(response,/g) || []).length, 11,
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
  assert.match(app, /LOCAL DEVELOPMENT \/ V0\.58/);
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


test('v0.58 retains the in-dashboard help guide and links to both complete manuals', () => {
  assert.match(app, /\['help', '\?', 'Help & guide'\]/);
  assert.match(app, /renderHelp\(\)/);
  assert.match(app, /Trading_Gate_v0\.53_Complete_User_Manual\.pdf/);
  assert.match(app, /Trading_Gate_v0\.53_Complete_User_Manual\.docx/);
  assert.match(app, /USER GUIDE \\u00B7 V0\.58/);
});

test('every existing workspace screen has contextual help', () => {
  for (const screen of ['overview', 'simulation', 'decision', 'screener', 'backtest', 'data', 'quality']) {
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

test('dashboard and frontend package identify release v0.58', () => {
  assert.match(app, /LOCAL DEVELOPMENT \/ V0\.58/);
  assert.match(app, /v0\.58/);
});


test('v0.58 retains the data import screen is wired to local import APIs', () => {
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
