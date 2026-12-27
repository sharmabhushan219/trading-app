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
	"trading-gate-offline-data-proof/internal/persistence"
)

func (s *Server) listHistoricalDatasets(c *gin.Context) {
	filter := persistence.HistoricalDatasetFilter{
		Provider: c.Query("provider"), Instrument: c.Query("instrument"),
		Interval: c.Query("interval"), Limit: 25,
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a whole number between 1 and 100"})
			return
		}
		filter.Limit = value
	}
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "offset must be a whole number between 0 and 100000"})
			return
		}
		filter.Offset = value
	}
	normalized, err := persistence.NormalizeHistoricalDatasetFilter(filter)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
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
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	page, err := repository.ListHistoricalDatasets(ctx, normalized)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not list historical datasets."})
		return
	}
	c.JSON(http.StatusOK, page)
}

func (s *Server) getHistoricalDataset(c *gin.Context) {
	id, err := parsePositiveID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dataset id must be a positive integer"})
		return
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
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	dataset, err := repository.GetHistoricalDataset(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Historical dataset was not found."})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read historical dataset."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"dataset": dataset})
}

func (s *Server) listHistoricalDatasetImportRuns(c *gin.Context) {
	id, err := parsePositiveID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dataset id must be a positive integer"})
		return
	}
	limit := 25
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		value, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a whole number between 1 and 100"})
			return
		}
		limit = value
	}
	if limit < 1 || limit > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be between 1 and 100"})
		return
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
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	if _, err := repository.GetHistoricalDataset(ctx, id); errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Historical dataset was not found."})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not verify historical dataset."})
		return
	}
	runs, err := repository.ListHistoricalImportRuns(ctx, id, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not list historical import runs."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"dataset_id": id, "items": runs})
}

func parsePositiveID(raw string) (uint64, error) {
	value, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || value == 0 {
		return 0, errors.New("id must be positive")
	}
	return value, nil
}

func (s *Server) listHistoricalImportRuns(c *gin.Context) {
	filter := persistence.HistoricalImportRunFilter{
		Provider: c.Query("provider"), Instrument: c.Query("instrument"),
		Status: c.Query("status"), Limit: 25,
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a whole number between 1 and 100"})
			return
		}
		filter.Limit = value
	}
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "offset must be a whole number between 0 and 100000"})
			return
		}
		filter.Offset = value
	}
	normalized, err := persistence.NormalizeHistoricalImportRunFilter(filter)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if s.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL is not configured."})
		return
	}
	repository, err := persistence.NewRepository(s.db)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Historical import audit repository is unavailable."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	page, err := repository.ListHistoricalImportRunPage(ctx, normalized)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not list historical import runs."})
		return
	}
	c.JSON(http.StatusOK, page)
}
