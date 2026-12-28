package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ResearchRunDatasetBinding is an immutable link between one verified local
// research artifact and one registered PostgreSQL historical dataset.
type ResearchRunDatasetBinding struct {
	ID                    uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	ResearchRunID         string    `json:"research_run_id" gorm:"size:80;not null;uniqueIndex:ux_research_run_dataset_binding_identity,priority:1"`
	ArtifactSHA256        string    `json:"artifact_sha256" gorm:"type:char(64);not null"`
	ResultSHA256          string    `json:"result_sha256" gorm:"type:char(64);not null"`
	ArtifactDatasetID     string    `json:"artifact_dataset_id" gorm:"size:80;not null"`
	ArtifactDatasetSHA256 string    `json:"artifact_dataset_sha256" gorm:"type:char(64);not null"`
	ManifestSHA256        string    `json:"manifest_sha256" gorm:"type:char(64);not null"`
	RegisteredDatasetID   uint64    `json:"registered_dataset_id" gorm:"not null;uniqueIndex:ux_research_run_dataset_binding_identity,priority:2;index:idx_research_run_dataset_binding_dataset"`
	DatasetKey            string    `json:"dataset_key" gorm:"type:char(64);not null"`
	Provider              string    `json:"provider" gorm:"size:32;not null"`
	Instrument            string    `json:"instrument" gorm:"size:100;not null"`
	Interval              string    `json:"interval" gorm:"size:12;not null"`
	SourceSHA256          string    `json:"source_sha256" gorm:"type:char(64);not null"`
	CoverageStart         time.Time `json:"coverage_start" gorm:"not null"`
	CoverageEnd           time.Time `json:"coverage_end" gorm:"not null"`
	StrategyName          string    `json:"strategy_name" gorm:"size:120;not null"`
	StrategyConfigSHA256  string    `json:"strategy_config_sha256" gorm:"type:char(64);not null"`
	Mode                  string    `json:"mode" gorm:"size:80;not null"`
	CodeVersion           string    `json:"code_version" gorm:"size:32;not null"`
	CreatedAt             time.Time `json:"created_at"`
}

func (ResearchRunDatasetBinding) TableName() string { return "research_run_dataset_bindings" }

type ResearchRunDatasetBindingInput struct {
	ResearchRunID         string
	ArtifactSHA256        string
	ResultSHA256          string
	ArtifactDatasetID     string
	ArtifactDatasetSHA256 string
	ManifestSHA256        string
	RegisteredDatasetID   uint64
	DatasetKey            string
	Provider              string
	Instrument            string
	Interval              string
	SourceSHA256          string
	CoverageStart         time.Time
	CoverageEnd           time.Time
	StrategyName          string
	StrategyConfigSHA256  string
	Mode                  string
	CodeVersion           string
}

type ResearchRunDatasetBindingFilter struct {
	ResearchRunID       string `json:"research_run_id,omitempty"`
	RegisteredDatasetID uint64 `json:"registered_dataset_id,omitempty"`
	Limit               int    `json:"limit"`
	Offset              int    `json:"offset"`
}

type ResearchRunDatasetBindingPage struct {
	Items  []ResearchRunDatasetBinding `json:"items"`
	Total  int64                       `json:"total"`
	Limit  int                         `json:"limit"`
	Offset int                         `json:"offset"`
}

// CreateResearchRunDatasetBinding verifies the registered dataset again inside
// the same transaction that inserts the binding. It never updates or upserts.
func (r *Repository) CreateResearchRunDatasetBinding(ctx context.Context, input ResearchRunDatasetBindingInput) (ResearchRunDatasetBinding, error) {
	if r == nil || r.db == nil {
		return ResearchRunDatasetBinding{}, errors.New("repository is not initialized")
	}
	if ctx == nil {
		return ResearchRunDatasetBinding{}, errors.New("context must not be nil")
	}
	binding, err := normalizeResearchRunDatasetBinding(input)
	if err != nil {
		return ResearchRunDatasetBinding{}, err
	}
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var dataset HistoricalDataset
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&dataset, binding.RegisteredDatasetID).Error; err != nil {
			return fmt.Errorf("read registered historical dataset: %w", err)
		}
		if dataset.Status != HistoricalDatasetRegistered {
			return errors.New("registered historical dataset is not in REGISTERED status")
		}
		if dataset.DatasetKey != binding.DatasetKey || dataset.Provider != binding.Provider ||
			dataset.Instrument != binding.Instrument || dataset.Interval != binding.Interval ||
			!strings.EqualFold(dataset.SourceSHA256, binding.SourceSHA256) ||
			!dataset.CoverageStart.Equal(binding.CoverageStart) || !dataset.CoverageEnd.Equal(binding.CoverageEnd) {
			return errors.New("binding evidence no longer matches the registered historical dataset")
		}
		if err := tx.Create(&binding).Error; err != nil {
			return fmt.Errorf("create immutable research-run dataset binding: %w", err)
		}
		return nil
	})
	if err != nil {
		return ResearchRunDatasetBinding{}, err
	}
	return binding, nil
}

func normalizeResearchRunDatasetBinding(input ResearchRunDatasetBindingInput) (ResearchRunDatasetBinding, error) {
	input.ResearchRunID = strings.TrimSpace(input.ResearchRunID)
	input.ArtifactSHA256 = strings.ToLower(strings.TrimSpace(input.ArtifactSHA256))
	input.ResultSHA256 = strings.ToLower(strings.TrimSpace(input.ResultSHA256))
	input.ArtifactDatasetID = strings.TrimSpace(input.ArtifactDatasetID)
	input.ArtifactDatasetSHA256 = strings.ToLower(strings.TrimSpace(input.ArtifactDatasetSHA256))
	input.ManifestSHA256 = strings.ToLower(strings.TrimSpace(input.ManifestSHA256))
	input.DatasetKey = strings.ToLower(strings.TrimSpace(input.DatasetKey))
	input.Provider = strings.TrimSpace(input.Provider)
	input.Instrument = strings.ToUpper(strings.TrimSpace(input.Instrument))
	input.Interval = strings.ToLower(strings.TrimSpace(input.Interval))
	input.SourceSHA256 = strings.ToLower(strings.TrimSpace(input.SourceSHA256))
	input.StrategyName = strings.TrimSpace(input.StrategyName)
	input.StrategyConfigSHA256 = strings.ToLower(strings.TrimSpace(input.StrategyConfigSHA256))
	input.Mode = strings.TrimSpace(input.Mode)
	input.CodeVersion = strings.TrimSpace(input.CodeVersion)
	for name, value := range map[string]string{
		"artifact SHA-256": input.ArtifactSHA256, "result SHA-256": input.ResultSHA256,
		"artifact dataset SHA-256": input.ArtifactDatasetSHA256, "dataset manifest SHA-256": input.ManifestSHA256, "dataset key": input.DatasetKey,
		"source SHA-256": input.SourceSHA256, "strategy configuration SHA-256": input.StrategyConfigSHA256,
	} {
		if !isPersistenceSHA256(value) {
			return ResearchRunDatasetBinding{}, fmt.Errorf("%s must be a 64-character SHA-256", name)
		}
	}
	if !validResearchRunID(input.ResearchRunID) {
		return ResearchRunDatasetBinding{}, errors.New("research run ID must be sha256 followed by a 64-character digest")
	}
	if input.ArtifactDatasetID != "sha256:"+input.ArtifactDatasetSHA256 {
		return ResearchRunDatasetBinding{}, errors.New("artifact dataset ID does not match its normalized dataset checksum")
	}
	if input.RegisteredDatasetID == 0 || input.Provider == "" || len(input.Provider) > 32 || input.Instrument == "" || len(input.Instrument) > 100 || input.Interval == "" || len(input.Interval) > 12 || hasControl(input.Provider) || hasControl(input.Instrument) || hasControl(input.Interval) {
		return ResearchRunDatasetBinding{}, errors.New("registered dataset identity is incomplete, invalid, or exceeds its limits")
	}
	if input.CoverageStart.IsZero() || input.CoverageEnd.IsZero() || input.CoverageEnd.Before(input.CoverageStart) {
		return ResearchRunDatasetBinding{}, errors.New("registered dataset coverage is invalid")
	}
	if input.StrategyName == "" || len(input.StrategyName) > 120 || input.Mode == "" || len(input.Mode) > 80 || input.CodeVersion == "" || len(input.CodeVersion) > 32 || hasControl(input.StrategyName) || hasControl(input.Mode) || hasControl(input.CodeVersion) {
		return ResearchRunDatasetBinding{}, errors.New("research run strategy, mode, or code version is invalid")
	}
	return ResearchRunDatasetBinding{
		ResearchRunID: input.ResearchRunID, ArtifactSHA256: input.ArtifactSHA256,
		ResultSHA256: input.ResultSHA256, ArtifactDatasetID: input.ArtifactDatasetID,
		ArtifactDatasetSHA256: input.ArtifactDatasetSHA256, ManifestSHA256: input.ManifestSHA256, RegisteredDatasetID: input.RegisteredDatasetID,
		DatasetKey: input.DatasetKey, Provider: input.Provider, Instrument: input.Instrument,
		Interval: input.Interval, SourceSHA256: input.SourceSHA256,
		CoverageStart: input.CoverageStart.UTC(), CoverageEnd: input.CoverageEnd.UTC(),
		StrategyName: input.StrategyName, StrategyConfigSHA256: input.StrategyConfigSHA256,
		Mode: input.Mode, CodeVersion: input.CodeVersion,
	}, nil
}

func validResearchRunID(value string) bool {
	value = strings.TrimSpace(value)
	return len(value) == 71 && strings.HasPrefix(value, "sha256:") && isPersistenceSHA256(strings.TrimPrefix(value, "sha256:"))
}

func isPersistenceSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

func (r *Repository) GetResearchRunDatasetBinding(ctx context.Context, runID string, registeredDatasetID uint64) (ResearchRunDatasetBinding, error) {
	if r == nil || r.db == nil {
		return ResearchRunDatasetBinding{}, errors.New("repository is not initialized")
	}
	if ctx == nil {
		return ResearchRunDatasetBinding{}, errors.New("context must not be nil")
	}
	runID = strings.TrimSpace(runID)
	if !validResearchRunID(runID) {
		return ResearchRunDatasetBinding{}, errors.New("research run ID must be sha256 followed by a 64-character digest")
	}
	if registeredDatasetID == 0 {
		return ResearchRunDatasetBinding{}, errors.New("registered dataset ID must be positive")
	}
	var binding ResearchRunDatasetBinding
	err := r.db.WithContext(ctx).Where("research_run_id = ? AND registered_dataset_id = ?", runID, registeredDatasetID).First(&binding).Error
	return binding, err
}

func NormalizeResearchRunDatasetBindingFilter(filter ResearchRunDatasetBindingFilter) (ResearchRunDatasetBindingFilter, error) {
	filter.ResearchRunID = strings.TrimSpace(filter.ResearchRunID)
	if filter.ResearchRunID != "" && !validResearchRunID(filter.ResearchRunID) {
		return ResearchRunDatasetBindingFilter{}, errors.New("research run ID filter must be sha256 followed by a 64-character digest")
	}
	if filter.Limit == 0 {
		filter.Limit = 25
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || filter.Offset > 100000 {
		return ResearchRunDatasetBindingFilter{}, errors.New("limit must be 1..100 and offset must be 0..100000")
	}
	return filter, nil
}

func (r *Repository) ListResearchRunDatasetBindings(ctx context.Context, filter ResearchRunDatasetBindingFilter) (ResearchRunDatasetBindingPage, error) {
	if r == nil || r.db == nil {
		return ResearchRunDatasetBindingPage{}, errors.New("repository is not initialized")
	}
	if ctx == nil {
		return ResearchRunDatasetBindingPage{}, errors.New("context must not be nil")
	}
	normalized, err := NormalizeResearchRunDatasetBindingFilter(filter)
	if err != nil {
		return ResearchRunDatasetBindingPage{}, err
	}
	countQuery := r.db.WithContext(ctx).Model(&ResearchRunDatasetBinding{})
	listQuery := r.db.WithContext(ctx).Model(&ResearchRunDatasetBinding{})
	if normalized.ResearchRunID != "" {
		countQuery = countQuery.Where("research_run_id = ?", normalized.ResearchRunID)
		listQuery = listQuery.Where("research_run_id = ?", normalized.ResearchRunID)
	}
	if normalized.RegisteredDatasetID != 0 {
		countQuery = countQuery.Where("registered_dataset_id = ?", normalized.RegisteredDatasetID)
		listQuery = listQuery.Where("registered_dataset_id = ?", normalized.RegisteredDatasetID)
	}
	var total int64
	if err := countQuery.Count(&total).Error; err != nil {
		return ResearchRunDatasetBindingPage{}, err
	}
	var items []ResearchRunDatasetBinding
	if err := listQuery.Order("created_at DESC, id DESC").Limit(normalized.Limit).Offset(normalized.Offset).Find(&items).Error; err != nil {
		return ResearchRunDatasetBindingPage{}, err
	}
	if items == nil {
		items = []ResearchRunDatasetBinding{}
	}
	return ResearchRunDatasetBindingPage{Items: items, Total: total, Limit: normalized.Limit, Offset: normalized.Offset}, nil
}
