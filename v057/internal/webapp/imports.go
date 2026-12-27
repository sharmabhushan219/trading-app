package webapp

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/instrumentimport"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
)

var importNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

type CandleImportSource struct {
	FileName       string   `json:"file_name"`
	SizeBytes      int64    `json:"size_bytes"`
	Supported      bool     `json:"supported"`
	Status         string   `json:"status"`
	RowsRead       int      `json:"rows_read"`
	ValidRows      int      `json:"valid_rows"`
	IssueCount     int      `json:"issue_count"`
	DuplicateCount int      `json:"duplicate_count"`
	GapCount       int      `json:"gap_count"`
	Instruments    []string `json:"instruments"`
	Intervals      []string `json:"intervals"`
	Message        string   `json:"message,omitempty"`
}

type DatasetImportSummary struct {
	Name        string   `json:"name"`
	DatasetID   string   `json:"dataset_id"`
	Rows        int      `json:"rows"`
	Instruments []string `json:"instruments"`
	Intervals   []string `json:"intervals"`
	Integrity   string   `json:"integrity"`
	Warnings    []string `json:"warnings,omitempty"`
	Errors      []string `json:"errors,omitempty"`
}

type ImportCatalogResponse struct {
	CandleSources     []CandleImportSource   `json:"candle_sources"`
	InstrumentSources []string               `json:"instrument_sources"`
	Datasets          []DatasetImportSummary `json:"datasets"`
}

type CandleImportRequest struct {
	SourceFile          string `json:"source_file"`
	TimestampConvention string `json:"timestamp_convention"`
	DatasetName         string `json:"dataset_name,omitempty"`
}

type InstrumentImportRequest struct {
	Provider          string `json:"provider"`
	SourceFile        string `json:"source_file"`
	DefaultUnderlying string `json:"default_underlying,omitempty"`
	OutputName        string `json:"output_name,omitempty"`
}

type InstrumentImportPreview struct {
	Provider    string                   `json:"provider"`
	SourceFile  string                   `json:"source_file"`
	Report      instrumentimport.Report  `json:"report"`
	TotalMapped int                      `json:"total_mapped"`
	Sample      []instruments.Instrument `json:"sample"`
}

func (s *Server) importCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, errors.New("GET is required"))
		return
	}
	catalog := ImportCatalogResponse{CandleSources: []CandleImportSource{}, InstrumentSources: []string{}, Datasets: []DatasetImportSummary{}}
	entries, err := os.ReadDir(filepath.Join(s.root, "testdata"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("read testdata directory: %w", err))
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if (ext == ".csv" || ext == ".json") && s.looksLikeInstrumentMaster(filepath.Join(s.root, "testdata", name), ext) {
			catalog.InstrumentSources = append(catalog.InstrumentSources, name)
		}
		if ext != ".csv" {
			continue
		}
		path, pathErr := s.localTestdataFile(name, ".csv")
		if pathErr != nil {
			continue
		}
		preview, previewErr := ingestion.PreviewCSV(ingestion.Config{SourcePath: path, TimestampConvention: marketdata.TimestampAtStart}, 0)
		fileSize := int64(0)
		if info, infoErr := entry.Info(); infoErr == nil {
			fileSize = info.Size()
		}
		source := CandleImportSource{FileName: name, SizeBytes: fileSize, Supported: previewErr == nil, Status: "READY"}
		if previewErr != nil {
			source.Status, source.Message = "UNSUPPORTED_FORMAT", previewErr.Error()
		} else {
			source.RowsRead = preview.SourceReport.RowsRead
			source.ValidRows = preview.SourceReport.ValidRows
			source.IssueCount = len(preview.SourceReport.Issues)
			source.DuplicateCount = preview.SourceReport.DuplicateCandles
			source.GapCount = len(preview.SourceReport.MissingIntervals)
			source.Instruments = preview.SourceReport.Instruments
			source.Intervals = preview.SourceReport.Intervals
			if !preview.ReadyToPublish {
				source.Status = "EMPTY"
			} else if len(preview.PublishWarnings) > 0 {
				source.Status = "REVIEW_WARNINGS"
			}
		}
		catalog.CandleSources = append(catalog.CandleSources, source)
	}
	sort.Strings(catalog.InstrumentSources)
	sort.Slice(catalog.CandleSources, func(i, j int) bool { return catalog.CandleSources[i].FileName < catalog.CandleSources[j].FileName })
	catalog.Datasets = s.discoverDatasets()
	writeJSON(w, http.StatusOK, catalog)
}

func (s *Server) previewCandleImport(w http.ResponseWriter, r *http.Request) {
	var req CandleImportRequest
	if err := s.decodeImportRequest(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid candle preview request: %w", err))
		return
	}
	path, err := s.localTestdataFile(req.SourceFile, ".csv")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	convention, err := parseImportConvention(req.TimestampConvention)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	preview, err := ingestion.PreviewCSV(ingestion.Config{SourcePath: path, TimestampConvention: convention}, 10)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) publishCandleImport(w http.ResponseWriter, r *http.Request) {
	var req CandleImportRequest
	if err := s.decodeImportRequest(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid candle import request: %w", err))
		return
	}
	path, err := s.localTestdataFile(req.SourceFile, ".csv")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !validImportName(req.DatasetName) {
		writeError(w, http.StatusBadRequest, errors.New("dataset name must be 1–64 letters, numbers, dots, underscores or hyphens, and start with a letter or number"))
		return
	}
	convention, err := parseImportConvention(req.TimestampConvention)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	destination := filepath.Join(s.root, "output", "datasets", req.DatasetName)
	result, err := ingestion.IngestCSV(ingestion.Config{SourcePath: path, DatasetPath: destination, TimestampConvention: convention})
	if err != nil {
		status := http.StatusUnprocessableEntity
		if strings.Contains(strings.ToLower(err.Error()), "already exists") {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	// Return project-relative paths instead of disclosing the server's absolute filesystem root.
	result.DatasetPath = filepath.ToSlash(filepath.Join("output", "datasets", req.DatasetName))
	result.ManifestPath = filepath.ToSlash(filepath.Join(result.DatasetPath, "manifest.json"))
	result.SourceReport.File = filepath.Base(req.SourceFile)
	writeJSON(w, http.StatusCreated, map[string]any{"result": result, "message": "Dataset published as a new immutable directory. Review quality warnings and provenance before research use."})
}

func (s *Server) previewInstrumentImport(w http.ResponseWriter, r *http.Request) {
	var req InstrumentImportRequest
	if err := s.decodeImportRequest(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid instrument preview request: %w", err))
		return
	}
	master, report, err := s.loadInstrumentImport(req)
	if err != nil {
		writeError(w, importErrorStatus(err), err)
		return
	}
	items := master.Instruments()
	limit := len(items)
	if limit > 20 {
		limit = 20
	}
	writeJSON(w, http.StatusOK, InstrumentImportPreview{Provider: report.Provider, SourceFile: filepath.Base(req.SourceFile), Report: report, TotalMapped: len(items), Sample: items[:limit]})
}

func (s *Server) publishInstrumentImport(w http.ResponseWriter, r *http.Request) {
	var req InstrumentImportRequest
	if err := s.decodeImportRequest(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid instrument import request: %w", err))
		return
	}
	if !validImportName(req.OutputName) {
		writeError(w, http.StatusBadRequest, errors.New("output name must be 1–64 letters, numbers, dots, underscores or hyphens, and start with a letter or number"))
		return
	}
	master, report, err := s.loadInstrumentImport(req)
	if err != nil {
		writeError(w, importErrorStatus(err), err)
		return
	}
	outputDir := filepath.Join(s.root, "output", "instruments")
	outputPath := filepath.Join(outputDir, req.OutputName+".csv")
	if err := instrumentimport.WriteNormalizedCSV(outputPath, master); err != nil {
		status := http.StatusUnprocessableEntity
		if errors.Is(err, os.ErrExist) || strings.Contains(strings.ToLower(err.Error()), "file exists") {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"provider": report.Provider, "source_file": filepath.Base(req.SourceFile), "report": report, "output_file": filepath.ToSlash(filepath.Join("output", "instruments", req.OutputName+".csv")), "message": "Normalized instrument master created. Existing files are never overwritten."})
}

func (s *Server) looksLikeInstrumentMaster(path, extension string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	if extension == ".csv" {
		header, err := csv.NewReader(file).Read()
		if err != nil {
			return false
		}
		columns := make(map[string]bool, len(header))
		for _, name := range header {
			columns[strings.ToLower(strings.TrimSpace(name))] = true
		}
		for _, required := range []string{"instrument_token", "tradingsymbol", "expiry", "strike", "tick_size", "lot_size", "instrument_type", "segment", "exchange"} {
			if !columns[required] {
				return false
			}
		}
		return true
	}
	if extension == ".json" {
		decoder := json.NewDecoder(file)
		var records []map[string]json.RawMessage
		if err := decoder.Decode(&records); err != nil || len(records) == 0 {
			return false
		}
		for _, required := range []string{"token", "symbol", "instrumenttype", "exch_seg", "tick_size"} {
			if _, ok := records[0][required]; !ok {
				return false
			}
		}
		var trailing json.RawMessage
		return errors.Is(decoder.Decode(&trailing), io.EOF)
	}
	return false
}

func (s *Server) decodeImportRequest(w http.ResponseWriter, r *http.Request, target any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	return decodeJSONRequest(r, target)
}

func (s *Server) localTestdataFile(name, extension string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) || !strings.EqualFold(filepath.Ext(name), extension) {
		return "", errors.New("select a supported file located directly inside the project's testdata directory")
	}
	base := filepath.Join(s.root, "testdata")
	path := filepath.Join(base, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect source file %q: %w", name, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("source must be a regular local file, not a directory or symbolic link")
	}
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(resolvedBase, resolvedPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("source file must remain inside the testdata directory")
	}
	return resolvedPath, nil
}

func parseImportConvention(value string) (marketdata.TimestampConvention, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		value = string(marketdata.TimestampAtStart)
	}
	convention := marketdata.TimestampConvention(value)
	if convention != marketdata.TimestampAtStart && convention != marketdata.TimestampAtEnd {
		return "", errors.New("timestamp convention must be start or end")
	}
	return convention, nil
}

func validImportName(value string) bool {
	return importNamePattern.MatchString(value) && value != "." && value != ".."
}

func importErrorStatus(err error) int {
	if err == nil {
		return http.StatusUnprocessableEntity
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "provider must be") || strings.Contains(message, "select a supported file") || strings.Contains(message, "source must be a regular") {
		return http.StatusBadRequest
	}
	return http.StatusUnprocessableEntity
}

func (s *Server) loadInstrumentImport(req InstrumentImportRequest) (*instruments.Master, instrumentimport.Report, error) {
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	extension := ".csv"
	if provider == "angelone" {
		extension = ".json"
	} else if provider != "zerodha" {
		return nil, instrumentimport.Report{}, errors.New("provider must be angelone or zerodha")
	}
	path, err := s.localTestdataFile(req.SourceFile, extension)
	if err != nil {
		return nil, instrumentimport.Report{}, err
	}
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return nil, instrumentimport.Report{}, fmt.Errorf("load exchange timezone: %w", err)
	}
	options := instrumentimport.Options{Provider: provider, Location: location, DefaultUnderlying: strings.TrimSpace(req.DefaultUnderlying)}
	var master *instruments.Master
	var report instrumentimport.Report
	if provider == "angelone" {
		options.Provider = "angel_one"
		master, report, err = instrumentimport.LoadAngelOneJSON(path, options)
	} else {
		master, report, err = instrumentimport.LoadZerodhaCSV(path, options)
	}
	if err != nil {
		return nil, report, err
	}
	// Return only the selected filename; never disclose the server's absolute path.
	report.Source = filepath.Base(req.SourceFile)
	return master, report, nil
}

func (s *Server) discoverDatasets() []DatasetImportSummary {
	root := filepath.Join(s.root, "output", "datasets")
	entries, err := os.ReadDir(root)
	if err != nil {
		return []DatasetImportSummary{}
	}
	items := make([]DatasetImportSummary, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(root, entry.Name())
		manifestBytes, err := os.ReadFile(filepath.Join(path, "manifest.json"))
		if err != nil {
			continue
		}
		var manifest ingestion.Manifest
		if json.Unmarshal(manifestBytes, &manifest) != nil {
			continue
		}
		verification, verifyErr := datasetprovenance.Verify(path, "")
		if verifyErr != nil {
			continue
		}
		items = append(items, DatasetImportSummary{
			Name: entry.Name(), DatasetID: manifest.DatasetID, Rows: manifest.ValidRows,
			Instruments: manifest.Instruments, Intervals: manifest.Intervals,
			Integrity: verification.Integrity, Warnings: verification.Warnings, Errors: verification.Errors,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}
