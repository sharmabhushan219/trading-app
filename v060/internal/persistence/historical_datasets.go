package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	HistoricalDatasetRegistered  = "REGISTERED"
	HistoricalDatasetQuarantined = "QUARANTINED"

	HistoricalImportStarted   = "STARTED"
	HistoricalImportCompleted = "COMPLETED"
	HistoricalImportRejected  = "REJECTED"
	HistoricalImportFailed    = "FAILED"
)

// HistoricalDataset is an immutable registration of one captured CSV slice.
// The checksum identifies the source bytes; coverage describes the candles
// actually published, not merely the requested range.
type HistoricalDataset struct {
	ID             uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	DatasetKey     string    `json:"dataset_key" gorm:"size:64;not null;uniqueIndex"`
	Provider       string    `json:"provider" gorm:"size:32;not null;index:idx_historical_datasets_provider,priority:1"`
	Instrument     string    `json:"instrument" gorm:"size:100;not null;index:idx_historical_datasets_symbol_interval,priority:1"`
	Interval       string    `json:"interval" gorm:"size:12;not null;index:idx_historical_datasets_symbol_interval,priority:2"`
	SourceFilename string    `json:"source_filename" gorm:"size:255;not null"`
	SourceSHA256   string    `json:"source_sha256" gorm:"type:char(64);not null;index:idx_historical_datasets_checksum"`
	CoverageStart  time.Time `json:"coverage_start" gorm:"not null;index:idx_historical_datasets_symbol_interval,priority:3,sort:desc"`
	CoverageEnd    time.Time `json:"coverage_end" gorm:"not null"`
	CandleCount    int       `json:"candle_count" gorm:"not null"`
	SourceKind     string    `json:"source_kind" gorm:"size:32;not null"`
	VolumeStatus   string    `json:"volume_status" gorm:"size:24;not null"`
	Status         string    `json:"status" gorm:"size:24;not null;default:REGISTERED"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (HistoricalDataset) TableName() string { return "historical_datasets" }

// HistoricalImportRun records every capture attempt, including rejected
// duplicates. A failed/rejected run has no dataset_id because no new dataset
// was successfully published by that attempt.
type HistoricalImportRun struct {
	ID              uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RunKey          string     `json:"run_key" gorm:"size:64;not null;uniqueIndex"`
	DatasetID       *uint64    `json:"dataset_id,omitempty" gorm:"index:idx_historical_import_runs_dataset,priority:1"`
	Provider        string     `json:"provider" gorm:"size:32;not null"`
	Instrument      string     `json:"instrument" gorm:"size:100;not null;index:idx_historical_import_runs_symbol_status,priority:1"`
	Interval        string     `json:"interval" gorm:"size:12;not null"`
	SourceFilename  string     `json:"source_filename" gorm:"size:255;not null"`
	SourceSHA256    string     `json:"source_sha256" gorm:"type:char(64);not null"`
	RequestedFrom   time.Time  `json:"requested_from" gorm:"not null"`
	RequestedTo     time.Time  `json:"requested_to" gorm:"not null"`
	CSVValidRows    int        `json:"csv_valid_rows" gorm:"not null;default:0"`
	EventsRead      int        `json:"events_read" gorm:"not null;default:0"`
	EventsPublished int        `json:"events_published" gorm:"not null;default:0"`
	Status          string     `json:"status" gorm:"size:24;not null;index:idx_historical_import_runs_symbol_status,priority:2"`
	ErrorMessage    string     `json:"error_message" gorm:"type:text;not null;default:''"`
	StartedAt       time.Time  `json:"started_at" gorm:"not null;index:idx_historical_import_runs_dataset,priority:2,sort:desc"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

func (HistoricalImportRun) TableName() string { return "historical_import_runs" }

type HistoricalImportStart struct {
	RunKey         string
	Provider       string
	Instrument     string
	Interval       string
	SourceFilename string
	SourceSHA256   string
	RequestedFrom  time.Time
	RequestedTo    time.Time
	CSVValidRows   int
}

type HistoricalImportCompletion struct {
	EventsRead      int
	EventsPublished int
	CoverageStart   time.Time
	CoverageEnd     time.Time
}

type HistoricalDatasetFilter struct {
	Provider   string `json:"provider,omitempty"`
	Instrument string `json:"instrument,omitempty"`
	Interval   string `json:"interval,omitempty"`
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
}

type HistoricalDatasetPage struct {
	Items  []HistoricalDataset `json:"items"`
	Total  int64               `json:"total"`
	Limit  int                 `json:"limit"`
	Offset int                 `json:"offset"`
}

func (r *Repository) StartHistoricalImport(ctx context.Context, input HistoricalImportStart) (HistoricalImportRun, error) {
	if r == nil || r.db == nil {
		return HistoricalImportRun{}, errors.New("repository is not initialized")
	}
	if ctx == nil {
		return HistoricalImportRun{}, errors.New("context must not be nil")
	}
	run, err := normalizeHistoricalImportStart(input)
	if err != nil {
		return HistoricalImportRun{}, err
	}
	if err := r.db.WithContext(ctx).Create(&run).Error; err != nil {
		return HistoricalImportRun{}, fmt.Errorf("create historical import audit: %w", err)
	}
	return run, nil
}

func normalizeHistoricalImportStart(input HistoricalImportStart) (HistoricalImportRun, error) {
	input.RunKey = strings.TrimSpace(input.RunKey)
	input.Provider = strings.TrimSpace(input.Provider)
	input.Instrument = strings.ToUpper(strings.TrimSpace(input.Instrument))
	input.Interval = strings.ToLower(strings.TrimSpace(input.Interval))
	input.SourceFilename = strings.TrimSpace(input.SourceFilename)
	input.SourceSHA256 = strings.ToLower(strings.TrimSpace(input.SourceSHA256))
	if len(input.RunKey) < 16 || len(input.RunKey) > 64 {
		return HistoricalImportRun{}, errors.New("run key must contain between 16 and 64 characters")
	}
	if input.Provider == "" || len(input.Provider) > 32 || hasControl(input.Provider) {
		return HistoricalImportRun{}, errors.New("provider must contain 1 to 32 printable characters")
	}
	if input.Instrument == "" || len(input.Instrument) > 100 || hasControl(input.Instrument) {
		return HistoricalImportRun{}, errors.New("instrument must contain 1 to 100 printable characters")
	}
	if input.Interval == "" || len(input.Interval) > 12 || hasControl(input.Interval) {
		return HistoricalImportRun{}, errors.New("interval must contain 1 to 12 printable characters")
	}
	if input.SourceFilename == "" || len(input.SourceFilename) > 255 || hasControl(input.SourceFilename) {
		return HistoricalImportRun{}, errors.New("source filename must contain 1 to 255 printable characters")
	}
	if len(input.SourceSHA256) != 64 {
		return HistoricalImportRun{}, errors.New("source SHA-256 must contain 64 hexadecimal characters")
	}
	if _, err := hex.DecodeString(input.SourceSHA256); err != nil {
		return HistoricalImportRun{}, errors.New("source SHA-256 must be hexadecimal")
	}
	if input.RequestedFrom.IsZero() || input.RequestedTo.IsZero() || !input.RequestedTo.After(input.RequestedFrom) {
		return HistoricalImportRun{}, errors.New("requested end must be after requested start")
	}
	if input.CSVValidRows < 0 {
		return HistoricalImportRun{}, errors.New("CSV valid row count must not be negative")
	}
	now := time.Now().UTC()
	return HistoricalImportRun{
		RunKey: input.RunKey, Provider: input.Provider, Instrument: input.Instrument,
		Interval: input.Interval, SourceFilename: input.SourceFilename,
		SourceSHA256: input.SourceSHA256, RequestedFrom: input.RequestedFrom,
		RequestedTo: input.RequestedTo, CSVValidRows: input.CSVValidRows,
		Status: HistoricalImportStarted, StartedAt: now,
	}, nil
}

func (r *Repository) CompleteHistoricalImport(ctx context.Context, runKey string, result HistoricalImportCompletion) (HistoricalDataset, error) {
	if r == nil || r.db == nil {
		return HistoricalDataset{}, errors.New("repository is not initialized")
	}
	if ctx == nil {
		return HistoricalDataset{}, errors.New("context must not be nil")
	}
	if err := validateHistoricalImportCompletion(result); err != nil {
		return HistoricalDataset{}, err
	}
	var dataset HistoricalDataset
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var run HistoricalImportRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("run_key = ?", strings.TrimSpace(runKey)).First(&run).Error; err != nil {
			return fmt.Errorf("find historical import run: %w", err)
		}
		if run.Status != HistoricalImportStarted {
			return fmt.Errorf("historical import run is %s, not STARTED", run.Status)
		}
		keyInput := strings.Join([]string{
			run.Provider, run.Instrument, run.Interval, run.SourceSHA256,
			run.RequestedFrom.UTC().Format(time.RFC3339Nano),
			run.RequestedTo.UTC().Format(time.RFC3339Nano),
		}, "|")
		key := sha256.Sum256([]byte(keyInput))
		dataset = HistoricalDataset{
			DatasetKey: hex.EncodeToString(key[:]), Provider: run.Provider,
			Instrument: run.Instrument, Interval: run.Interval,
			SourceFilename: run.SourceFilename, SourceSHA256: run.SourceSHA256,
			CoverageStart: result.CoverageStart, CoverageEnd: result.CoverageEnd,
			CandleCount: result.EventsPublished, SourceKind: "HISTORICAL_CANDLE",
			VolumeStatus: "PROVIDED", Status: HistoricalDatasetRegistered,
		}
		if err := tx.Create(&dataset).Error; err != nil {
			return fmt.Errorf("register historical dataset: %w", err)
		}
		now := time.Now().UTC()
		run.DatasetID = &dataset.ID
		run.EventsRead = result.EventsRead
		run.EventsPublished = result.EventsPublished
		run.Status = HistoricalImportCompleted
		run.CompletedAt = &now
		if err := tx.Save(&run).Error; err != nil {
			return fmt.Errorf("complete historical import audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return HistoricalDataset{}, err
	}
	return dataset, nil
}

func (r *Repository) FailHistoricalImport(ctx context.Context, runKey, status, message string, counts ...int) error {
	if r == nil || r.db == nil {
		return errors.New("repository is not initialized")
	}
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	if status != HistoricalImportRejected && status != HistoricalImportFailed {
		return errors.New("failure status must be REJECTED or FAILED")
	}
	if len(counts) != 0 && len(counts) != 2 {
		return errors.New("failure event counts must contain events_read and events_published")
	}
	updates := map[string]any{}
	message = strings.TrimSpace(message)
	if len(message) > 2000 {
		message = message[:2000]
	}
	now := time.Now().UTC()
	updates["status"] = status
	updates["error_message"] = message
	updates["completed_at"] = now
	if len(counts) == 2 {
		if counts[0] < 0 || counts[1] < 0 || counts[1] > counts[0] {
			return errors.New("failure event counts are invalid")
		}
		updates["events_read"] = counts[0]
		updates["events_published"] = counts[1]
	}
	result := r.db.WithContext(ctx).Model(&HistoricalImportRun{}).
		Where("run_key = ? AND status = ?", strings.TrimSpace(runKey), HistoricalImportStarted).
		Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("record historical import failure: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return errors.New("historical import run was not found in STARTED state")
	}
	return nil
}

func NormalizeHistoricalDatasetFilter(filter HistoricalDatasetFilter) (HistoricalDatasetFilter, error) {
	filter.Provider = strings.TrimSpace(filter.Provider)
	filter.Instrument = strings.ToUpper(strings.TrimSpace(filter.Instrument))
	filter.Interval = strings.ToLower(strings.TrimSpace(filter.Interval))
	if filter.Provider != "" && (len(filter.Provider) > 32 || hasControl(filter.Provider)) {
		return HistoricalDatasetFilter{}, errors.New("provider filter is invalid")
	}
	if filter.Instrument != "" && (len(filter.Instrument) > 100 || hasControl(filter.Instrument)) {
		return HistoricalDatasetFilter{}, errors.New("instrument filter is invalid")
	}
	if filter.Interval != "" && (len(filter.Interval) > 12 || hasControl(filter.Interval)) {
		return HistoricalDatasetFilter{}, errors.New("interval filter is invalid")
	}
	if filter.Limit == 0 {
		filter.Limit = 25
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || filter.Offset > 100000 {
		return HistoricalDatasetFilter{}, errors.New("limit must be 1..100 and offset must be 0..100000")
	}
	return filter, nil
}

func (r *Repository) ListHistoricalDatasets(ctx context.Context, filter HistoricalDatasetFilter) (HistoricalDatasetPage, error) {
	if r == nil || r.db == nil {
		return HistoricalDatasetPage{}, errors.New("repository is not initialized")
	}
	normalized, err := NormalizeHistoricalDatasetFilter(filter)
	if err != nil {
		return HistoricalDatasetPage{}, err
	}
	countQuery := r.db.WithContext(ctx).Model(&HistoricalDataset{})
	listQuery := r.db.WithContext(ctx).Model(&HistoricalDataset{})
	if normalized.Provider != "" {
		countQuery = countQuery.Where("provider = ?", normalized.Provider)
		listQuery = listQuery.Where("provider = ?", normalized.Provider)
	}
	if normalized.Instrument != "" {
		countQuery = countQuery.Where("instrument = ?", normalized.Instrument)
		listQuery = listQuery.Where("instrument = ?", normalized.Instrument)
	}
	if normalized.Interval != "" {
		countQuery = countQuery.Where("interval = ?", normalized.Interval)
		listQuery = listQuery.Where("interval = ?", normalized.Interval)
	}
	var total int64
	if err := countQuery.Count(&total).Error; err != nil {
		return HistoricalDatasetPage{}, err
	}
	var items []HistoricalDataset
	err = listQuery.Order("created_at DESC, id DESC").Limit(normalized.Limit).Offset(normalized.Offset).Find(&items).Error
	if err != nil {
		return HistoricalDatasetPage{}, err
	}
	if items == nil {
		items = []HistoricalDataset{}
	}
	return HistoricalDatasetPage{Items: items, Total: total, Limit: normalized.Limit, Offset: normalized.Offset}, nil
}

func (r *Repository) GetHistoricalDataset(ctx context.Context, id uint64) (HistoricalDataset, error) {
	if r == nil || r.db == nil {
		return HistoricalDataset{}, errors.New("repository is not initialized")
	}
	if id == 0 {
		return HistoricalDataset{}, errors.New("dataset id must be positive")
	}
	var dataset HistoricalDataset
	err := r.db.WithContext(ctx).First(&dataset, id).Error
	return dataset, err
}

func (r *Repository) ListHistoricalImportRuns(ctx context.Context, datasetID uint64, limit int) ([]HistoricalImportRun, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository is not initialized")
	}
	if datasetID == 0 {
		return nil, errors.New("dataset id must be positive")
	}
	if limit == 0 {
		limit = 25
	}
	if limit < 1 || limit > 100 {
		return nil, errors.New("limit must be between 1 and 100")
	}
	var runs []HistoricalImportRun
	err := r.db.WithContext(ctx).Where("dataset_id = ?", datasetID).Order("started_at DESC, id DESC").Limit(limit).Find(&runs).Error
	if runs == nil {
		runs = []HistoricalImportRun{}
	}
	return runs, err
}

func hasControl(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func (r *Repository) GetHistoricalImportRun(ctx context.Context, runKey string) (HistoricalImportRun, error) {
	if r == nil || r.db == nil {
		return HistoricalImportRun{}, errors.New("repository is not initialized")
	}
	runKey = strings.TrimSpace(runKey)
	if runKey == "" {
		return HistoricalImportRun{}, errors.New("run key is required")
	}
	var run HistoricalImportRun
	err := r.db.WithContext(ctx).Where("run_key = ?", runKey).First(&run).Error
	return run, err
}

type HistoricalImportRunFilter struct {
	Provider   string `json:"provider,omitempty"`
	Instrument string `json:"instrument,omitempty"`
	Status     string `json:"status,omitempty"`
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
}

type HistoricalImportRunPage struct {
	Items  []HistoricalImportRun `json:"items"`
	Total  int64                 `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

func NormalizeHistoricalImportRunFilter(filter HistoricalImportRunFilter) (HistoricalImportRunFilter, error) {
	filter.Provider = strings.TrimSpace(filter.Provider)
	filter.Instrument = strings.ToUpper(strings.TrimSpace(filter.Instrument))
	filter.Status = strings.ToUpper(strings.TrimSpace(filter.Status))
	if filter.Provider != "" && (len(filter.Provider) > 32 || hasControl(filter.Provider)) {
		return HistoricalImportRunFilter{}, errors.New("provider filter is invalid")
	}
	if filter.Instrument != "" && (len(filter.Instrument) > 100 || hasControl(filter.Instrument)) {
		return HistoricalImportRunFilter{}, errors.New("instrument filter is invalid")
	}
	if filter.Status != "" && filter.Status != HistoricalImportStarted && filter.Status != HistoricalImportCompleted && filter.Status != HistoricalImportRejected && filter.Status != HistoricalImportFailed {
		return HistoricalImportRunFilter{}, errors.New("status filter is invalid")
	}
	if filter.Limit == 0 {
		filter.Limit = 25
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || filter.Offset > 100000 {
		return HistoricalImportRunFilter{}, errors.New("limit must be 1..100 and offset must be 0..100000")
	}
	return filter, nil
}

func (r *Repository) ListHistoricalImportRunPage(ctx context.Context, filter HistoricalImportRunFilter) (HistoricalImportRunPage, error) {
	if r == nil || r.db == nil {
		return HistoricalImportRunPage{}, errors.New("repository is not initialized")
	}
	normalized, err := NormalizeHistoricalImportRunFilter(filter)
	if err != nil {
		return HistoricalImportRunPage{}, err
	}
	countQuery := r.db.WithContext(ctx).Model(&HistoricalImportRun{})
	listQuery := r.db.WithContext(ctx).Model(&HistoricalImportRun{})
	if normalized.Provider != "" {
		countQuery = countQuery.Where("provider = ?", normalized.Provider)
		listQuery = listQuery.Where("provider = ?", normalized.Provider)
	}
	if normalized.Instrument != "" {
		countQuery = countQuery.Where("instrument = ?", normalized.Instrument)
		listQuery = listQuery.Where("instrument = ?", normalized.Instrument)
	}
	if normalized.Status != "" {
		countQuery = countQuery.Where("status = ?", normalized.Status)
		listQuery = listQuery.Where("status = ?", normalized.Status)
	}
	var total int64
	if err := countQuery.Count(&total).Error; err != nil {
		return HistoricalImportRunPage{}, err
	}
	var items []HistoricalImportRun
	if err := listQuery.Order("started_at DESC, id DESC").Limit(normalized.Limit).Offset(normalized.Offset).Find(&items).Error; err != nil {
		return HistoricalImportRunPage{}, err
	}
	if items == nil {
		items = []HistoricalImportRun{}
	}
	return HistoricalImportRunPage{Items: items, Total: total, Limit: normalized.Limit, Offset: normalized.Offset}, nil
}

func validateHistoricalImportCompletion(result HistoricalImportCompletion) error {
	if result.EventsRead < 1 || result.EventsPublished < 1 || result.EventsPublished > result.EventsRead {
		return errors.New("historical import completion has invalid event counts")
	}
	if result.CoverageStart.IsZero() || result.CoverageEnd.IsZero() || result.CoverageEnd.Before(result.CoverageStart) {
		return errors.New("historical import completion has invalid coverage")
	}
	return nil
}
