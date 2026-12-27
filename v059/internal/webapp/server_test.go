package webapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func projectRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestHealthAndConfigEndpoints(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/health", "/api/config", "/api/import/catalog", "/", "/app.js", "/styles.css", "/vendor/react-16.0.0.production.min.js", "/vendor/react-dom-16.0.1.production.min.js", "/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf", "/manual/Trading_Gate_v0.53_Complete_User_Manual.docx"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		app.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		if path == "/" && !bytes.Contains(rec.Body.Bytes(), []byte("id=\"root\"")) {
			t.Fatal("React dashboard root was not served")
		}
		if path == "/api/config" && (!bytes.Contains(rec.Body.Bytes(), []byte("stock_scan_snapshots.csv")) || !bytes.Contains(rec.Body.Bytes(), []byte("stock_strategy_multi_session_fixture.csv"))) {
			t.Fatal("stock snapshot or intraday backtest dataset was not exposed in API config")
		}
		if path == "/api/health" && (!bytes.Contains(rec.Body.Bytes(), []byte("OFFLINE_PAPER_ONLY")) || bytes.Contains(rec.Body.Bytes(), []byte("LIVE_MARKET"))) {
			t.Fatalf("health endpoint must declare offline-only mode: %s", rec.Body.String())
		}
		if path == "/api/import/catalog" && (!bytes.Contains(rec.Body.Bytes(), []byte("stock_backtest_daily_fixture.csv")) || !bytes.Contains(rec.Body.Bytes(), []byte("zerodha_instruments_fixture.csv"))) {
			t.Fatalf("import catalogue must discover local candle and instrument source files: %s", rec.Body.String())
		}
		if path == "/app.js" && !bytes.Contains(rec.Body.Bytes(), []byte("ReactDOM.render")) {
			t.Fatal("compiled React application was not served")
		}
		if strings.HasSuffix(path, ".pdf") && !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Fatal("embedded user manual PDF was not served as a PDF document")
		}
		if strings.HasSuffix(path, ".docx") && !bytes.HasPrefix(rec.Body.Bytes(), []byte("PK\x03\x04")) {
			t.Fatal("embedded editable user manual was not served as a DOCX archive")
		}
	}
}

func TestPaperSimulationEndpoint(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := SimulationRequest{Dataset: "paper_equity_fixture.csv", Provider: "fixture", Symbol: "RELIANCE", Interval: "1m", Date: "2026-12-18", From: "09:15", To: "09:20", Cash: "100000", Quantity: 1, MaxOrder: "0", MaxPosition: "0"}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/simulate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response SimulationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Report.Status != "COMPLETED" || response.Report.Pipeline.Audit.Status != "PASS" {
		t.Fatalf("unexpected report: %+v", response.Report)
	}
	if len(response.Report.Portfolio.Orders) != 2 || len(response.Report.Portfolio.Fills) != 2 {
		t.Fatalf("orders/fills=%d/%d", len(response.Report.Portfolio.Orders), len(response.Report.Portfolio.Fills))
	}
}

func TestSimulationRejectsDatasetPathTraversal(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := SimulationRequest{Dataset: "../secrets.csv", Provider: "fixture", Symbol: "RELIANCE", Interval: "1m", Date: "2026-12-18", From: "09:15", To: "09:20", Cash: "100000", Quantity: 1}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/simulate", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStockDecisionEntryCandidateEndpoint(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockDecisionRequest{
		Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", Instrument: "RELIANCE", ObservedAt: "2026-12-18T15:10:05+05:30", CurrentPrice: 106,
		PreviousDayHigh: 105, PreviousDayLow: 99,
		DailyDataset: "stock_ath_daily.csv", WeeklyDataset: "stock_ath_weekly.csv", MonthlyDataset: "stock_ath_monthly.csv",
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-decision", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response StockDecisionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Decision.Action != "ENTRY_CANDIDATE" {
		t.Fatalf("unexpected action: %+v", response.Decision)
	}
	if response.ATH == nil || !response.ATH.Eligible {
		t.Fatalf("expected detailed ATH result: %+v", response.ATH)
	}
}

func TestStockDecisionExitSkipsATHHistory(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockDecisionRequest{
		Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", Instrument: "RELIANCE", ObservedAt: "2026-12-18T15:10:05+05:30", CurrentPrice: 98,
		PreviousDayHigh: 105, PreviousDayLow: 99, PositionOpen: true,
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-decision", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response StockDecisionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Decision.Action != "EXIT_CANDIDATE" || response.ATH != nil {
		t.Fatalf("expected exit without ATH evaluation: %+v", response)
	}
}

func TestStockDecisionRejectsHistoryPathTraversal(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockDecisionRequest{
		Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", Instrument: "RELIANCE", ObservedAt: "2026-12-18T15:10:05+05:30", CurrentPrice: 106,
		PreviousDayHigh: 105, PreviousDayLow: 99, DailyDataset: "../outside.csv",
		WeeklyDataset: "stock_ath_weekly.csv", MonthlyDataset: "stock_ath_monthly.csv",
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-decision", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected path traversal rejection; status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStockDecisionRejectsDerivativeInstrument(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockDecisionRequest{
		Provider: "fixture", Exchange: "NFO", Segment: "NFO-OPT",
		Instrument: "SYNTH_NIFTY_20261222_26000_CE", ObservedAt: "2026-12-18T15:10:05+05:30",
		CurrentPrice: 106, PreviousDayHigh: 105, PreviousDayLow: 99, PositionOpen: true,
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-decision", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected derivative rejection; status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStockScreenerEndpoint(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockScreenerRequest{SnapshotDataset: "stock_scan_snapshots.csv", DailyDataset: "stock_ath_daily.csv", WeeklyDataset: "stock_ath_weekly.csv", MonthlyDataset: "stock_ath_monthly.csv"}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-screener", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response StockScreenerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Scanned != 3 || response.EntryCandidates != 2 || len(response.Rows) != 3 || response.Rows[0].Action != "ENTRY_CANDIDATE" || response.Rows[1].Action != "NO_ACTION" || response.Rows[2].Action != "ENTRY_CANDIDATE" {
		t.Fatalf("unexpected screener response: %+v", response)
	}
}

func TestStockScreenerRejectsPathTraversal(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"snapshot_dataset":"../outside.csv"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-screener", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected path traversal rejection; status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestResolveTestdataRejectsSymlinkEscape(t *testing.T) {
	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(project, "outside.csv")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(project, "testdata", "escape.csv")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := resolveTestdataCSV(project, "escape.csv"); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}

func TestStockBacktestEndpointRejectsUnsafeDatasets(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockBacktestRequest{Dataset: "../private.csv", Provider: "fixture", Dates: []string{"2026-12-18"}, DailyDataset: "stock_ath_daily.csv", WeeklyDataset: "stock_ath_weekly.csv", MonthlyDataset: "stock_ath_monthly.csv", Quantity: 1}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-backtest", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStockBacktestEndpointRequiresExplicitDates(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockBacktestRequest{Dataset: "paper_equity_fixture.csv", Provider: "fixture", DailyDataset: "stock_ath_daily.csv", WeeklyDataset: "stock_ath_weekly.csv", MonthlyDataset: "stock_ath_monthly.csv", Quantity: 1}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-backtest", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStockBacktestFailsClosedOnIncompleteSessionData(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module fixture\n\ngo 1.23\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(root, "testdata")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"instrument_master.csv", "paper_equity_fixture.csv", "stock_ath_daily.csv", "stock_ath_weekly.csv", "stock_ath_monthly.csv"} {
		content, err := os.ReadFile(filepath.Join(projectRoot(t), "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	app, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	payload := StockBacktestRequest{Dataset: "paper_equity_fixture.csv", Provider: "fixture", Dates: []string{"2026-12-18"}, DailyDataset: "stock_ath_daily.csv", WeeklyDataset: "stock_ath_weekly.csv", MonthlyDataset: "stock_ath_monthly.csv", Quantity: 1}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-backtest", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response StockBacktestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Report.Status != "FAILED" || len(response.Report.Sessions) != 1 || response.Report.Sessions[0].Audit.Status != "INCOMPLETE" {
		t.Fatalf("expected fail-closed incomplete audit report: %+v", response.Report)
	}
	if len(response.Report.Portfolio.Orders) != 0 || len(response.Report.Portfolio.Fills) != 0 {
		t.Fatal("incomplete session must not generate paper orders or fills")
	}
}

func TestStockBacktestEndToEndSyntheticMultiSessionFixture(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := StockBacktestRequest{Dataset: "stock_strategy_multi_session_fixture.csv", Provider: "fixture", Dates: []string{"2026-12-21", "2026-12-18"}, DailyDataset: "stock_backtest_daily_fixture.csv", WeeklyDataset: "stock_backtest_weekly_fixture.csv", MonthlyDataset: "stock_backtest_monthly_fixture.csv", From: "09:15", To: "15:30", Cash: "100000", Quantity: 1}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/stock-backtest", bytes.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response StockBacktestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Report.Status != "COMPLETED" || len(response.Report.Sessions) != 2 {
		t.Fatalf("unexpected report: %+v", response.Report)
	}
	if len(response.Report.Portfolio.Orders) != 2 || len(response.Report.Portfolio.Fills) != 2 {
		t.Fatalf("orders/fills=%d/%d", len(response.Report.Portfolio.Orders), len(response.Report.Portfolio.Fills))
	}
	if response.Report.Portfolio.Fills[0].Side != "BUY" || response.Report.Portfolio.Fills[1].Side != "SELL" {
		t.Fatalf("unexpected trade sides: %+v", response.Report.Portfolio.Fills)
	}
	if response.Report.OpenPositions != 0 || response.Report.Analytics.TradeCount != 1 {
		t.Fatalf("unexpected ending portfolio/analytics: %+v", response.Report)
	}
}

func TestDecodeJSONRequestRejectsTrailingValuesAndData(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "one value with whitespace", body: `{"value":1}  `, wantErr: false},
		{name: "second JSON value", body: `{"value":1}{"value":2}`, wantErr: true},
		{name: "trailing non JSON data", body: `{"value":1} trailing`, wantErr: true},
		{name: "unknown field", body: `{"value":1,"extra":2}`, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/test", strings.NewReader(test.body))
			var destination struct {
				Value int `json:"value"`
			}
			err := decodeJSONRequest(req, &destination)
			if (err != nil) != test.wantErr {
				t.Fatalf("decodeJSONRequest() error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && destination.Value != 1 {
				t.Fatalf("decoded value = %d, want 1", destination.Value)
			}
		})
	}
}

func TestAPIRejectsCrossOriginPost(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/simulate", strings.NewReader(`{"dataset":"paper_equity_fixture.csv"}`))
	req.Header.Set("Origin", "http://untrusted.example")
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST status = %d, want %d; body=%s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

func TestAPIAcceptsSameOriginAndOriginlessLocalClients(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"http://127.0.0.1:8090", ""} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/simulate", strings.NewReader(`{}`))
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, req)
		if rec.Code == http.StatusForbidden {
			t.Fatalf("local request with Origin %q was incorrectly forbidden", origin)
		}
	}
}

func newImportTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module import-test\n\ngo 1.23\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "testdata"), 0700); err != nil {
		t.Fatal(err)
	}
	candleCSV := "instrument,interval,timestamp,open,high,low,close,volume\nABC,1m,2026-12-18 09:15,10,11,9,10,1\nABC,1m,2026-12-18 09:16,10,12,9,11,2\n"
	if err := os.WriteFile(filepath.Join(root, "testdata", "candles.csv"), []byte(candleCSV), 0600); err != nil {
		t.Fatal(err)
	}
	master, err := os.ReadFile(filepath.Join(projectRoot(t), "testdata", "zerodha_instruments_fixture.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "testdata", "zerodha.csv"), master, 0600); err != nil {
		t.Fatal(err)
	}
	app, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	return app, root
}

func TestCandleImportPreviewPublishAndDatasetDiscovery(t *testing.T) {
	app, root := newImportTestServer(t)
	previewBody := `{"source_file":"candles.csv","timestamp_convention":"start"}`
	previewRec := httptest.NewRecorder()
	previewReq := httptest.NewRequest(http.MethodPost, "/api/import/candles/preview", strings.NewReader(previewBody))
	app.Handler().ServeHTTP(previewRec, previewReq)
	if previewRec.Code != http.StatusOK {
		t.Fatalf("preview status=%d body=%s", previewRec.Code, previewRec.Body.String())
	}
	if strings.Contains(previewRec.Body.String(), root) {
		t.Fatalf("preview response disclosed an absolute source path: %s", previewRec.Body.String())
	}
	if !strings.Contains(previewRec.Body.String(), `"ready_to_publish":true`) || !strings.Contains(previewRec.Body.String(), `"valid_rows":2`) {
		t.Fatalf("unexpected preview response: %s", previewRec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "output", "datasets")); !os.IsNotExist(err) {
		t.Fatal("preview must not publish a dataset")
	}

	publishBody := `{"source_file":"candles.csv","timestamp_convention":"start","dataset_name":"abc-1m-v1"}`
	publishRec := httptest.NewRecorder()
	publishReq := httptest.NewRequest(http.MethodPost, "/api/import/candles/publish", strings.NewReader(publishBody))
	app.Handler().ServeHTTP(publishRec, publishReq)
	if publishRec.Code != http.StatusCreated {
		t.Fatalf("publish status=%d body=%s", publishRec.Code, publishRec.Body.String())
	}
	if strings.Contains(publishRec.Body.String(), root) || !strings.Contains(publishRec.Body.String(), `"dataset_path":"output/datasets/abc-1m-v1"`) {
		t.Fatalf("publish response must use project-relative paths: %s", publishRec.Body.String())
	}
	secondRec := httptest.NewRecorder()
	secondReq := httptest.NewRequest(http.MethodPost, "/api/import/candles/publish", strings.NewReader(publishBody))
	app.Handler().ServeHTTP(secondRec, secondReq)
	if secondRec.Code != http.StatusConflict {
		t.Fatalf("existing dataset should be protected; status=%d body=%s", secondRec.Code, secondRec.Body.String())
	}

	catalogRec := httptest.NewRecorder()
	catalogReq := httptest.NewRequest(http.MethodGet, "/api/import/catalog", nil)
	app.Handler().ServeHTTP(catalogRec, catalogReq)
	if catalogRec.Code != http.StatusOK || !strings.Contains(catalogRec.Body.String(), "abc-1m-v1") || !strings.Contains(catalogRec.Body.String(), `"integrity":"PASS"`) {
		t.Fatalf("dataset discovery failed: status=%d body=%s", catalogRec.Code, catalogRec.Body.String())
	}
}

func TestInstrumentMappingPreviewAndPublishAreOfflineAndImmutable(t *testing.T) {
	app, root := newImportTestServer(t)
	previewBody := `{"provider":"zerodha","source_file":"zerodha.csv","default_underlying":"NIFTY"}`
	previewRec := httptest.NewRecorder()
	previewReq := httptest.NewRequest(http.MethodPost, "/api/import/instruments/preview", strings.NewReader(previewBody))
	app.Handler().ServeHTTP(previewRec, previewReq)
	if previewRec.Code != http.StatusOK || !strings.Contains(previewRec.Body.String(), `"total_mapped":4`) {
		t.Fatalf("instrument preview failed: status=%d body=%s", previewRec.Code, previewRec.Body.String())
	}
	if strings.Contains(previewRec.Body.String(), root) {
		t.Fatalf("instrument preview disclosed an absolute source path: %s", previewRec.Body.String())
	}
	publishBody := `{"provider":"zerodha","source_file":"zerodha.csv","default_underlying":"NIFTY","output_name":"zerodha-normalized-v1"}`
	publishRec := httptest.NewRecorder()
	publishReq := httptest.NewRequest(http.MethodPost, "/api/import/instruments/publish", strings.NewReader(publishBody))
	app.Handler().ServeHTTP(publishRec, publishReq)
	if publishRec.Code != http.StatusCreated {
		t.Fatalf("instrument publish failed: status=%d body=%s", publishRec.Code, publishRec.Body.String())
	}
	outputPath := filepath.Join(root, "output", "instruments", "zerodha-normalized-v1.csv")
	before, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	secondRec := httptest.NewRecorder()
	secondReq := httptest.NewRequest(http.MethodPost, "/api/import/instruments/publish", strings.NewReader(publishBody))
	app.Handler().ServeHTTP(secondRec, secondReq)
	if secondRec.Code != http.StatusConflict {
		t.Fatalf("existing instrument master should be protected; status=%d body=%s", secondRec.Code, secondRec.Body.String())
	}
	after, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("existing normalized instrument master was modified")
	}
}

func TestImportEndpointsRejectPathTraversalAndInvalidNames(t *testing.T) {
	app, _ := newImportTestServer(t)
	cases := []struct {
		path string
		body string
	}{
		{path: "/api/import/candles/preview", body: `{"source_file":"../outside.csv","timestamp_convention":"start"}`},
		{path: "/api/import/candles/publish", body: `{"source_file":"candles.csv","timestamp_convention":"start","dataset_name":"../outside"}`},
		{path: "/api/import/instruments/preview", body: `{"provider":"zerodha","source_file":"../outside.csv"}`},
		{path: "/api/import/instruments/publish", body: `{"provider":"zerodha","source_file":"zerodha.csv","output_name":"../outside"}`},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		app.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected path/name rejection, status=%d body=%s", tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestImportSourceRejectsSymbolicLinks(t *testing.T) {
	app, root := newImportTestServer(t)
	outside := filepath.Join(t.TempDir(), "outside.csv")
	if err := os.WriteFile(outside, []byte("not a candle dataset"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "testdata", "linked.csv")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symbolic links are unavailable: %v", err)
	}
	if _, err := app.localTestdataFile("linked.csv", ".csv"); err == nil {
		t.Fatal("expected symbolic-link source to be rejected")
	}
}

func TestImportCatalogSeparatesCandleFilesFromInstrumentMasters(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/import/catalog", nil)
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status=%d body=%s", rec.Code, rec.Body.String())
	}
	var catalog ImportCatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	foundCandle := false
	for _, source := range catalog.CandleSources {
		if source.FileName == "stock_backtest_daily_fixture.csv" && source.Supported {
			foundCandle = true
		}
	}
	if !foundCandle {
		t.Fatal("expected bundled candle CSV to be discovered as a supported candle source")
	}
	foundZerodha, foundAngelOne := false, false
	for _, source := range catalog.InstrumentSources {
		if source == "zerodha_instruments_fixture.csv" {
			foundZerodha = true
		}
		if source == "angel_scrip_master_fixture.json" {
			foundAngelOne = true
		}
		if source == "stock_backtest_daily_fixture.csv" {
			t.Fatal("candle CSV must not appear in the instrument-master source list")
		}
	}
	if !foundZerodha || !foundAngelOne {
		t.Fatalf("expected both provider master fixtures; sources=%v", catalog.InstrumentSources)
	}
}

func TestAngelOneInstrumentMappingPreview(t *testing.T) {
	app, root := newImportTestServer(t)
	fixture, err := os.ReadFile(filepath.Join(projectRoot(t), "testdata", "angel_scrip_master_fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "testdata", "angel.json"), fixture, 0600); err != nil {
		t.Fatal(err)
	}
	body := `{"provider":"angelone","source_file":"angel.json","default_underlying":"NIFTY"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/import/instruments/preview", strings.NewReader(body))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total_mapped":4`) || !strings.Contains(rec.Body.String(), `"provider":"angel_one"`) {
		t.Fatalf("Angel One mapping preview failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), root) {
		t.Fatalf("Angel One preview disclosed an absolute source path: %s", rec.Body.String())
	}
}

func TestQualityCatalogAndCertificationEndpoints(t *testing.T) {
	project := projectRoot(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module test-project\n\ngo 1.23\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stock_backtest_daily_fixture.csv", "session_calendar_fixture.json"} {
		data, err := os.ReadFile(filepath.Join(project, "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "testdata"), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "testdata", name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(root, "testdata", "stock_backtest_daily_fixture.csv")
	datasetPath := filepath.Join(root, "output", "datasets", "v058-fixture")
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: datasetPath, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}
	app, err := New(root)
	if err != nil {
		t.Fatal(err)
	}

	catalogResponse := httptest.NewRecorder()
	app.Handler().ServeHTTP(catalogResponse, httptest.NewRequest(http.MethodGet, "/api/quality/catalog", nil))
	if catalogResponse.Code != http.StatusOK || !strings.Contains(catalogResponse.Body.String(), "session_calendar_fixture.json") || !strings.Contains(catalogResponse.Body.String(), "v058-fixture") {
		t.Fatalf("quality catalog status=%d body=%s", catalogResponse.Code, catalogResponse.Body.String())
	}

	payload, _ := json.Marshal(QualityCertificationRequest{DatasetName: "v058-fixture", SourceFile: "stock_backtest_daily_fixture.csv", CalendarFile: "session_calendar_fixture.json"})
	reportResponse := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/quality/certify", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	app.Handler().ServeHTTP(reportResponse, request)
	if reportResponse.Code != http.StatusCreated {
		t.Fatalf("quality report status=%d body=%s", reportResponse.Code, reportResponse.Body.String())
	}
	var response struct {
		Report     map[string]any `json:"report"`
		ReportPath string         `json:"report_path"`
	}
	if err := json.Unmarshal(reportResponse.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Report["certification_status"] != "QUALITY_REVIEW_REQUIRED" || response.ReportPath == "" {
		t.Fatalf("unexpected certification response: %+v", response)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(response.ReportPath))); err != nil {
		t.Fatalf("quality report was not persisted: %v", err)
	}
}

func TestQualityCertificationRejectsDatasetPathTraversal(t *testing.T) {
	app, err := New(projectRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(QualityCertificationRequest{DatasetName: "../outside"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/quality/certify", bytes.NewReader(payload))
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
