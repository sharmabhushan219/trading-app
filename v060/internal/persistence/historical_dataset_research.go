package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// HistoricalDatasetResearchSnapshot joins immutable registry metadata to the
// current durable candle rows. It is an evidence read, never a data mutation.
type HistoricalDatasetResearchSnapshot struct {
	Dataset                 HistoricalDataset
	StoredCandleCount       int64
	FinalCandleCount        int64
	HistoricalSourceCount   int64
	ProvidedVolumeCount     int64
	FirstCandle             *time.Time
	LastCandle              *time.Time
	CompletedImportRunCount int64
}

// GetHistoricalDatasetResearchSnapshot verifies the registry entry against
// the exact provider/instrument/interval partition in PostgreSQL.
func (r *Repository) GetHistoricalDatasetResearchSnapshot(ctx context.Context, id uint64) (HistoricalDatasetResearchSnapshot, error) {
	if r == nil || r.db == nil {
		return HistoricalDatasetResearchSnapshot{}, errors.New("repository is not initialized")
	}
	if ctx == nil {
		return HistoricalDatasetResearchSnapshot{}, errors.New("context must not be nil")
	}
	if id == 0 {
		return HistoricalDatasetResearchSnapshot{}, errors.New("dataset id must be positive")
	}

	var snapshot HistoricalDatasetResearchSnapshot
	if err := r.db.WithContext(ctx).First(&snapshot.Dataset, id).Error; err != nil {
		return HistoricalDatasetResearchSnapshot{}, err
	}

	var aggregate struct {
		StoredCandleCount     int64        `gorm:"column:stored_candle_count"`
		FinalCandleCount      int64        `gorm:"column:final_candle_count"`
		HistoricalSourceCount int64        `gorm:"column:historical_source_count"`
		ProvidedVolumeCount   int64        `gorm:"column:provided_volume_count"`
		FirstCandle           sql.NullTime `gorm:"column:first_candle"`
		LastCandle            sql.NullTime `gorm:"column:last_candle"`
	}
	query := r.db.WithContext(ctx).Model(&Candle{}).
		Select("COUNT(*) AS stored_candle_count, COALESCE(SUM(CASE WHEN is_final = ? THEN 1 ELSE 0 END), 0) AS final_candle_count, COALESCE(SUM(CASE WHEN source_kind = ? THEN 1 ELSE 0 END), 0) AS historical_source_count, COALESCE(SUM(CASE WHEN volume_status = ? THEN 1 ELSE 0 END), 0) AS provided_volume_count, MIN(candle_start) AS first_candle, MAX(candle_start) AS last_candle", true, "HISTORICAL_CANDLE", "PROVIDED").
		Where("provider = ? AND instrument = ? AND interval = ? AND candle_start >= ? AND candle_start <= ?", snapshot.Dataset.Provider, snapshot.Dataset.Instrument, snapshot.Dataset.Interval, snapshot.Dataset.CoverageStart, snapshot.Dataset.CoverageEnd)
	if err := query.Scan(&aggregate).Error; err != nil {
		return HistoricalDatasetResearchSnapshot{}, fmt.Errorf("aggregate registered dataset candles: %w", err)
	}
	snapshot.StoredCandleCount = aggregate.StoredCandleCount
	snapshot.FinalCandleCount = aggregate.FinalCandleCount
	snapshot.HistoricalSourceCount = aggregate.HistoricalSourceCount
	snapshot.ProvidedVolumeCount = aggregate.ProvidedVolumeCount
	if aggregate.FirstCandle.Valid {
		value := aggregate.FirstCandle.Time
		snapshot.FirstCandle = &value
	}
	if aggregate.LastCandle.Valid {
		value := aggregate.LastCandle.Time
		snapshot.LastCandle = &value
	}

	if err := r.db.WithContext(ctx).Model(&HistoricalImportRun{}).
		Where("dataset_id = ? AND status = ?", id, HistoricalImportCompleted).
		Count(&snapshot.CompletedImportRunCount).Error; err != nil {
		return HistoricalDatasetResearchSnapshot{}, fmt.Errorf("count completed import runs: %w", err)
	}
	return snapshot, nil
}
