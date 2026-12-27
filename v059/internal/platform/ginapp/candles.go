package ginapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"trading-gate-offline-data-proof/internal/persistence"
)

type buildQuoteCandlesBody struct {
	Provider   string    `json:"provider"`
	Instrument string    `json:"instrument"`
	Interval   string    `json:"interval"`
	From       time.Time `json:"from"`
	To         time.Time `json:"to"`
}

func (s *Server) marketDataCandles(c *gin.Context) {
	filter := persistence.QuoteCandleFilter{
		Provider: c.Query("provider"), Instrument: c.Query("instrument"), Interval: c.Query("interval"), Limit: 25,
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
	normalized, err := persistence.NormalizeQuoteCandleFilter(filter)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if s.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL is not configured. Set TRADING_GATE_DATABASE_URL and restart tgweb with --require-database."})
		return
	}
	repository, err := persistence.NewRepository(s.db)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL candle repository is unavailable."})
		return
	}
	ctx, cancel := requestTimeout(c, 3*time.Second)
	defer cancel()
	page, err := repository.ListQuoteCandles(ctx, normalized)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read persisted candles. Check database health and migration version."})
		return
	}
	c.JSON(http.StatusOK, page)
}

func (s *Server) buildMarketDataCandles(c *gin.Context) {
	if !sameOriginOrNoOrigin(c.Request) {
		c.JSON(http.StatusForbidden, gin.H{"error": "cross-origin candle-build requests are not allowed"})
		return
	}
	if contentType := strings.ToLower(strings.TrimSpace(strings.Split(c.GetHeader("Content-Type"), ";")[0])); contentType != "application/json" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "Content-Type must be application/json"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var body buildQuoteCandlesBody
	if err := decoder.Decode(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid candle-build request: " + err.Error()})
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request must contain exactly one JSON object"})
		return
	}
	request, err := persistence.NormalizeQuoteCandleBuildRequest(persistence.QuoteCandleBuildRequest{
		Provider: body.Provider, Instrument: body.Instrument, Interval: body.Interval,
		From: body.From, To: body.To, AsOf: time.Now().UTC(),
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if s.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL is not configured. Start the local database and restart tgweb with --require-database."})
		return
	}
	repository, err := persistence.NewRepository(s.db)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL candle repository is unavailable."})
		return
	}
	ctx, cancel := requestTimeout(c, 8*time.Second)
	defer cancel()
	report, err := repository.BuildQuoteCandles(ctx, request)
	if errors.Is(err, persistence.ErrQuoteCandleEvidenceConflict) {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "report": report})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not build quote-snapshot candles. Check the database and server log."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"report": report})
}

func sameOriginOrNoOrigin(request *http.Request) bool {
	origin := strings.TrimSpace(request.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, request.Host) && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func requestTimeout(c *gin.Context, duration time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.Request.Context(), duration)
}
