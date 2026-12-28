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
	"trading-gate-offline-data-proof/internal/researchtrace"
)

// traceResearchDatasetBinding returns a database-only provenance view. It
// deliberately marks local artifact/manifest/source-file checks NOT_CHECKED;
// those byte-level checks require the local tgresearchtrace CLI.
func (s *Server) traceResearchDatasetBinding(c *gin.Context) {
	runID := strings.TrimSpace(c.Query("run_id"))
	if len(runID) != 71 || !strings.HasPrefix(runID, "sha256:") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "run_id must be sha256 followed by a 64-character digest"})
		return
	}
	for _, value := range strings.TrimPrefix(runID, "sha256:") {
		if !(value >= '0' && value <= '9' || value >= 'a' && value <= 'f') {
			c.JSON(http.StatusBadRequest, gin.H{"error": "run_id must be sha256 followed by a 64-character lowercase digest"})
			return
		}
	}
	datasetID, err := strconv.ParseUint(strings.TrimSpace(c.Query("dataset_id")), 10, 64)
	if err != nil || datasetID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dataset_id must be a positive integer"})
		return
	}
	if s.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "PostgreSQL is not configured."})
		return
	}
	repository, err := persistence.NewRepository(s.db)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Research provenance repository is unavailable."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	binding, err := repository.GetResearchRunDatasetBinding(ctx, runID, datasetID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Research-run dataset binding was not found."})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read research-run dataset binding."})
		return
	}
	snapshot, err := repository.GetHistoricalDatasetResearchSnapshot(ctx, datasetID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read current registered dataset evidence."})
		return
	}
	dataset := snapshot.Dataset
	readiness, err := datasetselection.Assess(datasetselection.Evidence{
		DatasetID: dataset.ID, DatasetKey: dataset.DatasetKey, Provider: dataset.Provider,
		Instrument: dataset.Instrument, Interval: dataset.Interval, DatasetStatus: dataset.Status,
		SourceKind: dataset.SourceKind, VolumeStatus: dataset.VolumeStatus,
		RegisteredCandleCount: dataset.CandleCount, StoredCandleCount: snapshot.StoredCandleCount,
		FinalCandleCount: snapshot.FinalCandleCount, HistoricalSourceCount: snapshot.HistoricalSourceCount,
		ProvidedVolumeCount: snapshot.ProvidedVolumeCount, CoverageStart: dataset.CoverageStart,
		CoverageEnd: dataset.CoverageEnd, ObservedFirstCandle: snapshot.FirstCandle,
		ObservedLastCandle: snapshot.LastCandle, CompletedImportRunCount: snapshot.CompletedImportRunCount,
	}, datasetselection.DefaultMinimumDailyBars)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not assess current registered dataset integrity."})
		return
	}
	report, err := researchtrace.Evaluate(researchtrace.Evidence{
		GeneratedAt: time.Now().UTC(),
		Binding: researchtrace.BindingEvidence{
			ResearchRunID: binding.ResearchRunID, ArtifactSHA256: binding.ArtifactSHA256,
			ResultSHA256: binding.ResultSHA256, ArtifactDatasetID: binding.ArtifactDatasetID,
			ArtifactDatasetSHA256: binding.ArtifactDatasetSHA256, ManifestSHA256: binding.ManifestSHA256,
			RegisteredDatasetID: binding.RegisteredDatasetID, DatasetKey: binding.DatasetKey,
			Provider: binding.Provider, Instrument: binding.Instrument, Interval: binding.Interval,
			SourceSHA256: binding.SourceSHA256, CoverageStart: binding.CoverageStart, CoverageEnd: binding.CoverageEnd,
			StrategyName: binding.StrategyName, StrategyConfigSHA256: binding.StrategyConfigSHA256,
			Mode: binding.Mode, CodeVersion: binding.CodeVersion,
		},
		Registry: researchtrace.RegistryEvidence{
			DatasetID: dataset.ID, DatasetKey: dataset.DatasetKey, Provider: dataset.Provider,
			Instrument: dataset.Instrument, Interval: dataset.Interval, SourceSHA256: dataset.SourceSHA256,
			CoverageStart: dataset.CoverageStart, CoverageEnd: dataset.CoverageEnd,
			CandleCount: dataset.CandleCount, SourceKind: dataset.SourceKind,
			VolumeStatus: dataset.VolumeStatus, Status: dataset.Status,
		},
		Readiness: researchtrace.ReadinessEvidence{
			RegistryIntegrity: readiness.RegistryIntegrity, ResearchEligibility: readiness.ResearchEligibility,
			StrictStrategyValidation: readiness.StrictValidation,
		},
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not build research provenance trace."})
		return
	}
	c.JSON(http.StatusOK, report)
}
