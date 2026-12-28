// Command tgresearchbinding binds a verified immutable local research artifact
// to the exact registered PostgreSQL dataset whose source bytes it consumed.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"trading-gate-offline-data-proof/internal/datasetprovenance"
	"trading-gate-offline-data-proof/internal/datasetregistry"
	"trading-gate-offline-data-proof/internal/datasetselection"
	"trading-gate-offline-data-proof/internal/persistence"
	"trading-gate-offline-data-proof/internal/reproducibility"
	"trading-gate-offline-data-proof/internal/researchbinding"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "bind":
		bind(os.Args[2:])
	case "show":
		show(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func bind(args []string) {
	flags := flag.NewFlagSet("bind", flag.ExitOnError)
	artifactPath := flags.String("artifact", "", "verified immutable research run artifact JSON")
	datasetPath := flags.String("dataset-path", "", "verified immutable dataset directory used by the run")
	sourceCSV := flags.String("source-csv", "", "original source CSV used to create the normalized dataset")
	datasetID := flags.Uint64("registered-dataset-id", 0, "PostgreSQL registered historical dataset ID")
	_ = flags.Parse(args)
	if flags.NArg() != 0 || *artifactPath == "" || *datasetPath == "" || *sourceCSV == "" || *datasetID == 0 {
		fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgresearchbinding bind --artifact PATH --dataset-path PATH --source-csv PATH --registered-dataset-id ID")
		os.Exit(2)
	}

	artifact, err := reproducibility.ReadArtifact(*artifactPath)
	if err != nil {
		fatal(fmt.Errorf("verify research artifact: %w", err))
	}
	provenance, err := datasetprovenance.Verify(*datasetPath, *sourceCSV)
	if err != nil {
		fatal(fmt.Errorf("verify dataset provenance: %w", err))
	}
	if provenance.Integrity != "PASS" || provenance.SourceCheck != "MATCH" {
		fatal(errors.New("dataset provenance or original source CSV verification did not pass; refusing to create a binding"))
	}
	inspection := datasetregistry.Inspect(*datasetPath)
	if inspection.Status == datasetregistry.StatusRejected {
		fatal(errors.New("dataset registry inspection rejected the supplied dataset"))
	}
	artifactHash, err := hashFile(*artifactPath)
	if err != nil {
		fatal(fmt.Errorf("fingerprint research artifact: %w", err))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := persistence.ConfigFromEnvironment()
	if err != nil {
		fatal(err)
	}
	db, err := persistence.Open(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()
	repository, err := persistence.NewRepository(db)
	if err != nil {
		fatal(err)
	}
	snapshot, err := repository.GetHistoricalDatasetResearchSnapshot(ctx, *datasetID)
	if err != nil {
		fatal(fmt.Errorf("read registered historical dataset evidence: %w", err))
	}
	registered := snapshot.Dataset
	readiness, err := datasetselection.Assess(datasetselection.Evidence{
		DatasetID: registered.ID, DatasetKey: registered.DatasetKey, Provider: registered.Provider,
		Instrument: registered.Instrument, Interval: registered.Interval, DatasetStatus: registered.Status,
		SourceKind: registered.SourceKind, VolumeStatus: registered.VolumeStatus,
		RegisteredCandleCount: registered.CandleCount, StoredCandleCount: snapshot.StoredCandleCount,
		FinalCandleCount: snapshot.FinalCandleCount, HistoricalSourceCount: snapshot.HistoricalSourceCount,
		ProvidedVolumeCount: snapshot.ProvidedVolumeCount, CoverageStart: registered.CoverageStart,
		CoverageEnd: registered.CoverageEnd, ObservedFirstCandle: snapshot.FirstCandle,
		ObservedLastCandle: snapshot.LastCandle, CompletedImportRunCount: snapshot.CompletedImportRunCount,
	}, datasetselection.DefaultMinimumDailyBars)
	if err != nil {
		fatal(fmt.Errorf("assess registered dataset integrity: %w", err))
	}
	if readiness.RegistryIntegrity != "PASS" {
		fatal(errors.New("registered dataset integrity did not pass; refusing to create a research-run binding"))
	}

	binding, err := researchbinding.Build(researchbinding.Evidence{
		RunID: artifact.Manifest.RunID, ArtifactSHA256: artifactHash,
		ResultSHA256:           artifact.ResultSHA256,
		ArtifactDatasetID:      artifact.Manifest.Spec.DatasetID,
		ArtifactDatasetSHA256:  artifact.Manifest.Spec.DatasetSHA256,
		ManifestDatasetID:      inspection.Manifest.DatasetID,
		ManifestDatasetSHA256:  inspection.Manifest.DatasetSHA256,
		ManifestSourceSHA256:   inspection.Manifest.SourceSHA256,
		ManifestSHA256:         provenance.ManifestSHA256,
		ManifestInstruments:    inspection.Manifest.Instruments,
		ManifestIntervals:      inspection.Manifest.Intervals,
		ManifestFirstTimestamp: inspection.Manifest.FirstTimestamp,
		ManifestLastTimestamp:  inspection.Manifest.LastTimestamp,
		RegisteredDatasetID:    registered.ID, RegisteredDatasetKey: registered.DatasetKey,
		RegisteredStatus: registered.Status, RegisteredProvider: registered.Provider,
		RegisteredInstrument: registered.Instrument, RegisteredInterval: registered.Interval,
		RegisteredSourceSHA256:  registered.SourceSHA256,
		RegisteredCoverageStart: registered.CoverageStart, RegisteredCoverageEnd: registered.CoverageEnd,
		StrategyName:         artifact.Manifest.Spec.StrategyName,
		StrategyConfigSHA256: artifact.Manifest.Spec.StrategyConfigSHA256,
		Mode:                 artifact.Manifest.Spec.Mode, CodeVersion: artifact.Manifest.Spec.CodeVersion,
	})
	if err != nil {
		fatal(fmt.Errorf("cross-check research run and registered dataset: %w", err))
	}
	stored, err := repository.CreateResearchRunDatasetBinding(ctx, persistence.ResearchRunDatasetBindingInput{
		ResearchRunID: binding.ResearchRunID, ArtifactSHA256: binding.ArtifactSHA256,
		ResultSHA256: binding.ResultSHA256, ArtifactDatasetID: binding.ArtifactDatasetID,
		ArtifactDatasetSHA256: binding.ArtifactDatasetSHA256,
		ManifestSHA256:        binding.ManifestSHA256, RegisteredDatasetID: binding.RegisteredDatasetID, DatasetKey: binding.DatasetKey,
		Provider: binding.Provider, Instrument: binding.Instrument, Interval: binding.Interval,
		SourceSHA256: binding.SourceSHA256, CoverageStart: binding.CoverageStart,
		CoverageEnd: binding.CoverageEnd, StrategyName: binding.StrategyName,
		StrategyConfigSHA256: binding.StrategyConfigSHA256, Mode: binding.Mode,
		CodeVersion: binding.CodeVersion,
	})
	if err != nil {
		fatal(err)
	}
	writeJSON(struct {
		Binding          persistence.ResearchRunDatasetBinding `json:"binding"`
		DatasetReadiness datasetselection.Report               `json:"dataset_readiness"`
	}{Binding: stored, DatasetReadiness: readiness})
	fmt.Fprintln(os.Stderr, "RESEARCH DATASET BINDING CREATED — artifact, manifest, source bytes, and registered candle evidence verified; binding is immutable. No strategy or backtest was executed.")
}

func show(args []string) {
	flags := flag.NewFlagSet("show", flag.ExitOnError)
	runID := flags.String("run-id", "", "research run ID (sha256:<64 hex>)")
	datasetID := flags.Uint64("registered-dataset-id", 0, "PostgreSQL registered historical dataset ID")
	_ = flags.Parse(args)
	if flags.NArg() != 0 || *runID == "" || *datasetID == 0 {
		fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgresearchbinding show --run-id sha256:<64-hex> --registered-dataset-id ID")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg, err := persistence.ConfigFromEnvironment()
	if err != nil {
		fatal(err)
	}
	db, err := persistence.Open(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()
	repository, err := persistence.NewRepository(db)
	if err != nil {
		fatal(err)
	}
	binding, err := repository.GetResearchRunDatasetBinding(ctx, *runID, *datasetID)
	if err != nil {
		fatal(err)
	}
	writeJSON(binding)
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func writeJSON(value any) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	log.Printf("research dataset binding failed: %v", err)
	os.Exit(1)
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgresearchbinding <bind|show> [flags]")
	fmt.Fprintln(os.Stderr, "Requires TRADING_GATE_DATABASE_URL. Binding requires a verified run artifact, dataset directory, and registered dataset ID.")
}
