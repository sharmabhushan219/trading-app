package ginapp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"trading-gate-offline-data-proof/internal/datasetselection"
	"trading-gate-offline-data-proof/internal/persistence"
)

func (s *Server) assessResearchDataset(c *gin.Context) {
	id, err := parsePositiveID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dataset id must be a positive integer"})
		return
	}
	minimumDailyBars := datasetselection.DefaultMinimumDailyBars
	if raw := strings.TrimSpace(c.Query("minimum_daily_bars")); raw != "" {
		minimumDailyBars, err = strconv.Atoi(raw)
		if err != nil || minimumDailyBars < 1 || minimumDailyBars > 100000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "minimum_daily_bars must be a whole number between 1 and 100000"})
			return
		}
	}
	if s.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL is not configured."})
		return
	}
	repository, err := persistence.NewRepository(s.db)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Historical dataset repository is unavailable."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	snapshot, err := repository.GetHistoricalDatasetResearchSnapshot(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Historical dataset was not found."})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not verify historical dataset evidence."})
		return
	}
	d := snapshot.Dataset
	report, err := datasetselection.Assess(datasetselection.Evidence{
		DatasetID: d.ID, DatasetKey: d.DatasetKey, Provider: d.Provider,
		Instrument: d.Instrument, Interval: d.Interval, DatasetStatus: d.Status,
		SourceKind: d.SourceKind, VolumeStatus: d.VolumeStatus,
		RegisteredCandleCount: d.CandleCount, StoredCandleCount: snapshot.StoredCandleCount,
		FinalCandleCount:      snapshot.FinalCandleCount,
		HistoricalSourceCount: snapshot.HistoricalSourceCount, ProvidedVolumeCount: snapshot.ProvidedVolumeCount,
		CoverageStart: d.CoverageStart,
		CoverageEnd:   d.CoverageEnd, ObservedFirstCandle: snapshot.FirstCandle,
		ObservedLastCandle: snapshot.LastCandle, CompletedImportRunCount: snapshot.CompletedImportRunCount,
	}, minimumDailyBars)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not assess historical dataset readiness."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"assessment": report})
}
