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
	for _, path := range []string{"/api/health", "/api/config", "/", "/app.js", "/styles.css", "/vendor/react-16.0.0.production.min.js", "/vendor/react-dom-16.0.1.production.min.js", "/manual/Trading_Gate_v0.53_Complete_User_Manual.pdf", "/manual/Trading_Gate_v0.53_Complete_User_Manual.docx"} {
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
