// Package ginapp provides the Gin HTTP front door while temporarily delegating
// the existing dashboard routes to the already-tested net/http web application.
package ginapp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"trading-gate-offline-data-proof/internal/persistence"
	"trading-gate-offline-data-proof/internal/webapp"
)

type Server struct {
	db *gorm.DB
}

func New(projectRoot string, db *gorm.DB) (*Server, http.Handler, error) {
	legacy, err := webapp.New(projectRoot)
	if err != nil {
		return nil, nil, err
	}

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	_ = router.SetTrustedProxies(nil)
	router.Use(securityHeaders())
	s := &Server{db: db}
	router.GET("/api/platform/health", s.health)
	router.GET("/api/platform/database", s.databaseHealth)
	router.GET("/api/market-data/events", s.marketDataEvents)
	router.GET("/api/historical-datasets", s.listHistoricalDatasets)
	router.GET("/api/historical-import-runs", s.listHistoricalImportRuns)
	router.GET("/api/historical-datasets/:id", s.getHistoricalDataset)
	router.GET("/api/historical-datasets/:id/import-runs", s.listHistoricalDatasetImportRuns)
	router.GET("/api/research/datasets/:id/readiness", s.assessResearchDataset)
	router.GET("/api/research/dataset-bindings", s.listResearchRunDatasetBindings)
	router.GET("/api/research/dataset-binding-trace", s.traceResearchDatasetBinding)
	router.GET("/api/market-data/candles", s.marketDataCandles)
	router.POST("/api/market-data/candles/build", s.buildMarketDataCandles)
	// Existing routes remain available during the staged migration. New API
	// endpoints are added to Gin; unmatched requests are delegated to v0.58.
	router.NoRoute(func(c *gin.Context) {
		legacy.Handler().ServeHTTP(c.Writer, c.Request)
	})
	return s, router, nil
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

func (s *Server) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":                   "ok",
		"framework":                "gin",
		"mode":                     "OFFLINE_PAPER_ONLY",
		"broker_connected":         false,
		"live_data":                false,
		"broker_order_api_exposed": false,
	})
}

func (s *Server) databaseHealth(c *gin.Context) {
	if s.db == nil {
		c.JSON(http.StatusOK, gin.H{"status": "not_configured", "configured": false, "database": "postgresql"})
		return
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "configured": true})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "configured": true})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "connected", "configured": true, "database": "postgresql"})
}

func (s *Server) marketDataEvents(c *gin.Context) {
	filter := persistence.MarketEventFilter{Provider: c.Query("provider"), Instrument: c.Query("instrument"), Limit: 25}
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
	if filter.Limit < 1 || filter.Limit > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be between 1 and 100"})
		return
	}
	if filter.Offset < 0 || filter.Offset > 100000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "offset must be between 0 and 100000"})
		return
	}
	normalized, err := persistence.NormalizeMarketEventFilter(filter)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	filter = normalized
	if s.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL is not configured. Set TRADING_GATE_DATABASE_URL and restart tgweb with --require-database."})
		return
	}
	repository, err := persistence.NewRepository(s.db)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL market-data repository is unavailable."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	page, err := repository.ListMarketEvents(ctx, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read persisted market events. Check database health and the server log."})
		return
	}
	c.JSON(http.StatusOK, page)
}
