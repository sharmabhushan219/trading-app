package ginapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResearchDatasetBindingTraceRequiresPostgreSQL(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	runID := "sha256:" + strings.Repeat("a", 64)
	request := httptest.NewRequest(http.MethodGet, "/api/research/dataset-binding-trace?run_id="+runID+"&dataset_id=1", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", response.Code, response.Body.String())
	}
}

func TestResearchDatasetBindingTraceRejectsInvalidIdentity(t *testing.T) {
	_, handler, err := New(projectRoot(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/api/research/dataset-binding-trace",
		"/api/research/dataset-binding-trace?run_id=bad&dataset_id=1",
		"/api/research/dataset-binding-trace?run_id=sha256%3A" + strings.Repeat("A", 64) + "&dataset_id=1",
		"/api/research/dataset-binding-trace?run_id=sha256%3A" + strings.Repeat("a", 64) + "&dataset_id=0",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d, want 400: %s", target, response.Code, response.Body.String())
		}
	}
}
