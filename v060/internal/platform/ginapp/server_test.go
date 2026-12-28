package ginapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func projectRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestGinHealthEndpoint(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/platform/health", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", res.Code, res.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["framework"] != "gin" || body["mode"] != "OFFLINE_PAPER_ONLY" {
		t.Fatalf("unexpected health payload: %#v", body)
	}
}

func TestDatabaseHealthReportsNotConfigured(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/platform/database", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("unexpected status %d", res.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "not_configured" {
		t.Fatalf("unexpected database status: %#v", body)
	}
}

func TestLegacyDashboardRoutesAreDelegated(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("legacy route returned %d: %s", res.Code, res.Body.String())
	}
}

func TestResearchDatasetReadinessRequiresPostgreSQL(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/research/datasets/1/readiness", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", response.Code, response.Body.String())
	}
}

func TestResearchDatasetReadinessRejectsInvalidIDAndThreshold(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/api/research/datasets/0/readiness",
		"/api/research/datasets/nope/readiness",
		"/api/research/datasets/1/readiness?minimum_daily_bars=0",
		"/api/research/datasets/1/readiness?minimum_daily_bars=100001",
		"/api/research/datasets/1/readiness?minimum_daily_bars=abc",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d, want 400: %s", target, response.Code, response.Body.String())
		}
	}
}

func TestMarketEventsRequiresPostgreSQL(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/market-data/events", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("unexpected status %d: %s", res.Code, res.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] == nil {
		t.Fatalf("expected actionable database error, got %#v", body)
	}
}

func TestMarketEventsRejectsInvalidPagination(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/api/market-data/events?limit=101",
		"/api/market-data/events?limit=abc",
		"/api/market-data/events?offset=-1",
		"/api/market-data/events?offset=100001",
		"/api/market-data/events?provider=provider-name-that-is-too-long-for-the-column",
		"/api/market-data/events?provider=bad%0Aprovider",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d, want 400: %s", target, res.Code, res.Body.String())
		}
	}
}

func TestQuoteCandleListRequiresExplicitFilters(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/market-data/candles", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", response.Code, response.Body.String())
	}
}

func TestQuoteCandleBuildRejectsCrossOriginAndWrongContentType(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"provider":"synthetic-stream","instrument":"INFY","interval":"1m","from":"2026-12-27T18:27:00+05:30","to":"2026-12-27T18:28:00+05:30"}`

	crossOrigin := httptest.NewRequest(http.MethodPost, "/api/market-data/candles/build", strings.NewReader(body))
	crossOrigin.Header.Set("Content-Type", "application/json")
	crossOrigin.Header.Set("Origin", "http://evil.example")
	crossOrigin.Host = "127.0.0.1:8090"
	crossOriginResponse := httptest.NewRecorder()
	handler.ServeHTTP(crossOriginResponse, crossOrigin)
	if crossOriginResponse.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, want 403", crossOriginResponse.Code)
	}

	wrongType := httptest.NewRequest(http.MethodPost, "/api/market-data/candles/build", strings.NewReader(body))
	wrongType.Header.Set("Content-Type", "text/plain")
	wrongTypeResponse := httptest.NewRecorder()
	handler.ServeHTTP(wrongTypeResponse, wrongType)
	if wrongTypeResponse.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("content type status = %d, want 415", wrongTypeResponse.Code)
	}
}

func TestQuoteCandleBuildRejectsExtraJSONAndRequiresDatabase(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	validBody := `{"provider":"synthetic-stream","instrument":"INFY","interval":"1m","from":"2026-12-27T18:27:00+05:30","to":"2026-12-27T18:28:00+05:30"}`

	extra := httptest.NewRequest(http.MethodPost, "/api/market-data/candles/build", strings.NewReader(validBody+` {"ignored":true}`))
	extra.Header.Set("Content-Type", "application/json")
	extraResponse := httptest.NewRecorder()
	handler.ServeHTTP(extraResponse, extra)
	if extraResponse.Code != http.StatusBadRequest {
		t.Fatalf("extra JSON status = %d, want 400: %s", extraResponse.Code, extraResponse.Body.String())
	}

	missingDB := httptest.NewRequest(http.MethodPost, "/api/market-data/candles/build", strings.NewReader(validBody))
	missingDB.Header.Set("Content-Type", "application/json")
	missingDBResponse := httptest.NewRecorder()
	handler.ServeHTTP(missingDBResponse, missingDB)
	if missingDBResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing database status = %d, want 503: %s", missingDBResponse.Code, missingDBResponse.Body.String())
	}
}

func TestHistoricalDatasetEndpointsRequirePostgreSQL(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/api/historical-datasets",
		"/api/historical-import-runs",
		"/api/historical-datasets/1",
		"/api/historical-datasets/1/import-runs",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusServiceUnavailable {
			t.Errorf("%s status = %d, want 503: %s", target, response.Code, response.Body.String())
		}
	}
}

func TestHistoricalDatasetEndpointsRejectInvalidFiltersAndIDs(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/api/historical-datasets?limit=101",
		"/api/historical-datasets?offset=-1",
		"/api/historical-datasets?instrument=bad%0Asymbol",
		"/api/historical-import-runs?status=SUCCESS",
		"/api/historical-import-runs?limit=abc",
		"/api/historical-datasets/nope",
		"/api/historical-datasets/0/import-runs",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400: %s", target, response.Code, response.Body.String())
		}
	}
}

func TestResearchRunDatasetBindingsRequiresPostgreSQL(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/research/dataset-bindings", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", response.Code, response.Body.String())
	}
}

func TestResearchRunDatasetBindingsRejectsInvalidFilters(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/api/research/dataset-bindings?dataset_id=0",
		"/api/research/dataset-bindings?dataset_id=not-a-number",
		"/api/research/dataset-bindings?run_id=not-a-run-id",
		"/api/research/dataset-bindings?limit=101",
		"/api/research/dataset-bindings?offset=-1",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d, want 400: %s", target, response.Code, response.Body.String())
		}
	}
}
