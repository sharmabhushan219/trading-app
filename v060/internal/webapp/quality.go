package webapp

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datacertification"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

type QualityCatalogResponse struct {
	Datasets  []DatasetImportSummary `json:"datasets"`
	Calendars []string               `json:"calendars"`
	Sources   []string               `json:"sources"`
}

type QualityCertificationRequest struct {
	DatasetName  string `json:"dataset_name"`
	SourceFile   string `json:"source_file,omitempty"`
	CalendarFile string `json:"calendar_file,omitempty"`
}

func (s *Server) qualityCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, errors.New("GET is required"))
		return
	}
	response := QualityCatalogResponse{Datasets: s.discoverDatasets(), Calendars: []string{}, Sources: []string{}}
	entries, err := os.ReadDir(filepath.Join(s.root, "testdata"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("read local testdata catalogue: %w", err))
		return
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		switch strings.ToLower(filepath.Ext(name)) {
		case ".json":
			path, pathErr := s.localTestdataFile(name, ".json")
			if pathErr == nil {
				if _, calendarErr := sessioncalendar.LoadJSON(path); calendarErr == nil {
					response.Calendars = append(response.Calendars, name)
				}
			}
		case ".csv":
			if _, sourceErr := s.localTestdataFile(name, ".csv"); sourceErr == nil {
				response.Sources = append(response.Sources, name)
			}
		}
	}
	sort.Strings(response.Calendars)
	sort.Strings(response.Sources)
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) certifyDatasetQuality(w http.ResponseWriter, r *http.Request) {
	var request QualityCertificationRequest
	if err := s.decodeImportRequest(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid data-quality request: %w", err))
		return
	}
	if !validImportName(request.DatasetName) {
		writeError(w, http.StatusBadRequest, errors.New("dataset_name must identify an existing immutable dataset"))
		return
	}
	datasetPath := filepath.Join(s.root, "output", "datasets", request.DatasetName)
	sourcePath := ""
	if strings.TrimSpace(request.SourceFile) != "" {
		var err error
		sourcePath, err = s.localTestdataFile(request.SourceFile, ".csv")
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	calendarPath := ""
	if strings.TrimSpace(request.CalendarFile) != "" {
		var err error
		calendarPath, err = s.localTestdataFile(request.CalendarFile, ".json")
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	report, err := datacertification.Build(datacertification.Config{
		DatasetPath: datasetPath, SourcePath: sourcePath, CalendarPath: calendarPath, MinimumDailyBars: 200,
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	fileName := fmt.Sprintf("%s-%s.json", request.DatasetName, time.Now().UTC().Format("20060102T150405.000000000Z"))
	relative := filepath.Join("output", "research", "quality-certifications", fileName)
	outputPath := filepath.Join(s.root, relative)
	if err := datacertification.WriteReport(outputPath, report); err != nil {
		writeError(w, http.StatusConflict, fmt.Errorf("write new immutable quality report: %w", err))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"report":      report,
		"report_path": filepath.ToSlash(relative),
		"message":     "Quality assessment saved. It does not grant research approval; review coverage, historical depth, source evidence and corporate-action limitations separately.",
	})
}
