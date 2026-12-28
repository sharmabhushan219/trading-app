package ginapp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"trading-gate-offline-data-proof/internal/persistence"
)

func (s *Server) listResearchRunDatasetBindings(c *gin.Context) {
	filter := persistence.ResearchRunDatasetBindingFilter{ResearchRunID: c.Query("run_id"), Limit: 25}
	if raw := strings.TrimSpace(c.Query("dataset_id")); raw != "" {
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || value == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "dataset_id must be a positive integer"})
			return
		}
		filter.RegisteredDatasetID = value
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
	normalized, err := persistence.NormalizeResearchRunDatasetBindingFilter(filter)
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
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Research-run binding repository is unavailable."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	page, err := repository.ListResearchRunDatasetBindings(ctx, normalized)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not list research-run dataset bindings."})
		return
	}
	c.JSON(http.StatusOK, page)
}
