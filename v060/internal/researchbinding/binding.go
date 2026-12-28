// Package researchbinding validates the identity link between an immutable
// offline research artifact and a PostgreSQL-registered historical dataset.
// It deliberately keeps the normalized-dataset hash distinct from the source
// CSV hash: the dataset manifest is the bridge between those two hashes.
package researchbinding

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Evidence struct {
	RunID                   string
	ArtifactSHA256          string
	ResultSHA256            string
	ArtifactDatasetID       string
	ArtifactDatasetSHA256   string
	ManifestDatasetID       string
	ManifestDatasetSHA256   string
	ManifestSourceSHA256    string
	ManifestSHA256          string
	ManifestInstruments     []string
	ManifestIntervals       []string
	ManifestFirstTimestamp  *time.Time
	ManifestLastTimestamp   *time.Time
	RegisteredDatasetID     uint64
	RegisteredDatasetKey    string
	RegisteredStatus        string
	RegisteredProvider      string
	RegisteredInstrument    string
	RegisteredInterval      string
	RegisteredSourceSHA256  string
	RegisteredCoverageStart time.Time
	RegisteredCoverageEnd   time.Time
	StrategyName            string
	StrategyConfigSHA256    string
	Mode                    string
	CodeVersion             string
}

type Binding struct {
	ResearchRunID         string    `json:"research_run_id"`
	ArtifactSHA256        string    `json:"artifact_sha256"`
	ResultSHA256          string    `json:"result_sha256"`
	ArtifactDatasetID     string    `json:"artifact_dataset_id"`
	ArtifactDatasetSHA256 string    `json:"artifact_dataset_sha256"`
	ManifestSHA256        string    `json:"manifest_sha256"`
	RegisteredDatasetID   uint64    `json:"registered_dataset_id"`
	DatasetKey            string    `json:"dataset_key"`
	Provider              string    `json:"provider"`
	Instrument            string    `json:"instrument"`
	Interval              string    `json:"interval"`
	SourceSHA256          string    `json:"source_sha256"`
	CoverageStart         time.Time `json:"coverage_start"`
	CoverageEnd           time.Time `json:"coverage_end"`
	StrategyName          string    `json:"strategy_name"`
	StrategyConfigSHA256  string    `json:"strategy_config_sha256"`
	Mode                  string    `json:"mode"`
	CodeVersion           string    `json:"code_version"`
}

// Build validates all cross-layer identities and produces a database-ready,
// immutable binding. The caller must first verify the artifact and dataset
// files with their respective verification packages.
func Build(e Evidence) (Binding, error) {
	e.RunID = strings.TrimSpace(e.RunID)
	e.ArtifactSHA256 = strings.ToLower(strings.TrimSpace(e.ArtifactSHA256))
	e.ResultSHA256 = strings.ToLower(strings.TrimSpace(e.ResultSHA256))
	e.ArtifactDatasetID = strings.TrimSpace(e.ArtifactDatasetID)
	e.ArtifactDatasetSHA256 = strings.ToLower(strings.TrimSpace(e.ArtifactDatasetSHA256))
	e.ManifestDatasetID = strings.TrimSpace(e.ManifestDatasetID)
	e.ManifestDatasetSHA256 = strings.ToLower(strings.TrimSpace(e.ManifestDatasetSHA256))
	e.ManifestSourceSHA256 = strings.ToLower(strings.TrimSpace(e.ManifestSourceSHA256))
	e.ManifestSHA256 = strings.ToLower(strings.TrimSpace(e.ManifestSHA256))
	e.RegisteredDatasetKey = strings.ToLower(strings.TrimSpace(e.RegisteredDatasetKey))
	e.RegisteredStatus = strings.ToUpper(strings.TrimSpace(e.RegisteredStatus))
	e.RegisteredProvider = strings.TrimSpace(e.RegisteredProvider)
	e.RegisteredInstrument = strings.ToUpper(strings.TrimSpace(e.RegisteredInstrument))
	e.RegisteredInterval = strings.ToLower(strings.TrimSpace(e.RegisteredInterval))
	e.RegisteredSourceSHA256 = strings.ToLower(strings.TrimSpace(e.RegisteredSourceSHA256))
	e.StrategyName = strings.TrimSpace(e.StrategyName)
	e.StrategyConfigSHA256 = strings.ToLower(strings.TrimSpace(e.StrategyConfigSHA256))
	e.Mode = strings.TrimSpace(e.Mode)
	e.CodeVersion = strings.TrimSpace(e.CodeVersion)

	if !strings.HasPrefix(e.RunID, "sha256:") || !sha256Pattern.MatchString(strings.TrimPrefix(e.RunID, "sha256:")) {
		return Binding{}, errors.New("research run ID must be sha256 followed by a 64-character digest")
	}
	for name, value := range map[string]string{
		"artifact SHA-256":               e.ArtifactSHA256,
		"result SHA-256":                 e.ResultSHA256,
		"artifact dataset SHA-256":       e.ArtifactDatasetSHA256,
		"manifest dataset SHA-256":       e.ManifestDatasetSHA256,
		"manifest source SHA-256":        e.ManifestSourceSHA256,
		"registered source SHA-256":      e.RegisteredSourceSHA256,
		"registered dataset key":         e.RegisteredDatasetKey,
		"strategy configuration SHA-256": e.StrategyConfigSHA256,
	} {
		if !sha256Pattern.MatchString(value) {
			return Binding{}, fmt.Errorf("%s must be 64 lowercase hexadecimal characters", name)
		}
	}
	if e.RegisteredDatasetID == 0 || e.RegisteredStatus != "REGISTERED" {
		return Binding{}, errors.New("registered dataset must exist and have REGISTERED status")
	}
	if e.ArtifactDatasetID == "" || e.ManifestDatasetID == "" || e.ArtifactDatasetID != e.ManifestDatasetID {
		return Binding{}, errors.New("research artifact dataset ID does not match the verified dataset manifest")
	}
	if e.ArtifactDatasetSHA256 != e.ManifestDatasetSHA256 || e.ArtifactDatasetID != "sha256:"+e.ArtifactDatasetSHA256 {
		return Binding{}, errors.New("research artifact normalized-dataset fingerprint does not match the verified dataset manifest")
	}
	if e.ManifestSourceSHA256 != e.RegisteredSourceSHA256 {
		return Binding{}, errors.New("verified dataset source checksum does not match the registered PostgreSQL source checksum")
	}
	if e.RegisteredProvider == "" || len(e.RegisteredProvider) > 32 || e.RegisteredInstrument == "" || len(e.RegisteredInstrument) > 100 || e.RegisteredInterval == "" || len(e.RegisteredInterval) > 12 {
		return Binding{}, errors.New("registered dataset provider, instrument, or interval is invalid")
	}
	if !containsFold(e.ManifestInstruments, e.RegisteredInstrument) {
		return Binding{}, errors.New("registered instrument is not present in the verified dataset manifest")
	}
	if !containsFold(e.ManifestIntervals, e.RegisteredInterval) {
		return Binding{}, errors.New("registered interval is not present in the verified dataset manifest")
	}
	if e.ManifestFirstTimestamp == nil || e.ManifestLastTimestamp == nil || e.ManifestFirstTimestamp.IsZero() || e.ManifestLastTimestamp.IsZero() {
		return Binding{}, errors.New("verified dataset manifest must declare first and last candle timestamps")
	}
	if e.RegisteredCoverageStart.IsZero() || e.RegisteredCoverageEnd.IsZero() || e.RegisteredCoverageEnd.Before(e.RegisteredCoverageStart) {
		return Binding{}, errors.New("registered dataset coverage range is invalid")
	}
	if e.RegisteredCoverageStart.Before(*e.ManifestFirstTimestamp) || e.RegisteredCoverageEnd.After(*e.ManifestLastTimestamp) {
		return Binding{}, errors.New("registered dataset coverage is outside the verified dataset manifest coverage")
	}
	if e.StrategyName == "" || e.Mode == "" || e.CodeVersion == "" {
		return Binding{}, errors.New("research strategy name, mode, and code version are required")
	}
	return Binding{
		ResearchRunID: e.RunID, ArtifactSHA256: e.ArtifactSHA256, ResultSHA256: e.ResultSHA256,
		ArtifactDatasetID: e.ArtifactDatasetID, ArtifactDatasetSHA256: e.ArtifactDatasetSHA256, ManifestSHA256: e.ManifestSHA256,
		RegisteredDatasetID: e.RegisteredDatasetID, DatasetKey: e.RegisteredDatasetKey,
		Provider: e.RegisteredProvider, Instrument: e.RegisteredInstrument, Interval: e.RegisteredInterval,
		SourceSHA256: e.RegisteredSourceSHA256, CoverageStart: e.RegisteredCoverageStart.UTC(),
		CoverageEnd: e.RegisteredCoverageEnd.UTC(), StrategyName: e.StrategyName,
		StrategyConfigSHA256: e.StrategyConfigSHA256, Mode: e.Mode, CodeVersion: e.CodeVersion,
	}, nil
}

func containsFold(values []string, wanted string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), wanted) {
			return true
		}
	}
	return false
}
