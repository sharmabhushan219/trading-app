// Command tgresearchtrace creates a read-only, sealed traceability report for
// an already-bound offline research run and its registered historical dataset.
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
	"trading-gate-offline-data-proof/internal/researchtrace"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "verify":
		verify(os.Args[2:])
	case "inspect":
		inspect(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func inspect(args []string) {
	flags := flag.NewFlagSet("inspect", flag.ExitOnError)
	reportPath := flags.String("report", "", "previously written traceability report JSON")
	_ = flags.Parse(args)
	if flags.NArg() != 0 || *reportPath == "" {
		fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgresearchtrace inspect --report PATH")
		os.Exit(2)
	}
	report, err := researchtrace.ReadReport(*reportPath)
	if err != nil {
		fatal(fmt.Errorf("verify saved trace report: %w", err))
	}
	writeJSON(report)
}

func verify(args []string) {
	flags := flag.NewFlagSet("verify", flag.ExitOnError)
	artifactPath := flags.String("artifact", "", "immutable research run artifact JSON")
	datasetPath := flags.String("dataset-path", "", "immutable normalized dataset directory")
	sourceCSV := flags.String("source-csv", "", "original source CSV used to create the normalized dataset")
	registeredDatasetID := flags.Uint64("registered-dataset-id", 0, "registered PostgreSQL historical dataset ID")
	outputPath := flags.String("output", "", "new traceability report JSON path; existing files are never overwritten")
	_ = flags.Parse(args)
	if flags.NArg() != 0 || *artifactPath == "" || *datasetPath == "" || *sourceCSV == "" || *registeredDatasetID == 0 || *outputPath == "" {
		fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgresearchtrace verify --artifact PATH --dataset-path DIR --source-csv PATH --registered-dataset-id ID --output NEW_REPORT.json")
		os.Exit(2)
	}

	artifact, err := reproducibility.ReadArtifact(*artifactPath)
	if err != nil {
		fatal(fmt.Errorf("verify research artifact: %w", err))
	}
	artifactHash, err := hashFile(*artifactPath)
	if err != nil {
		fatal(fmt.Errorf("hash research artifact: %w", err))
	}
	provenance, err := datasetprovenance.Verify(*datasetPath, *sourceCSV)
	if err != nil {
		fatal(fmt.Errorf("verify normalized dataset provenance: %w", err))
	}
	inspection := datasetregistry.Inspect(*datasetPath)
	sourceHash, err := hashFile(*sourceCSV)
	if err != nil {
		fatal(fmt.Errorf("hash original source CSV: %w", err))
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
	binding, err := repository.GetResearchRunDatasetBinding(ctx, artifact.Manifest.RunID, *registeredDatasetID)
	if err != nil {
		fatal(fmt.Errorf("read immutable research-run dataset binding: %w", err))
	}
	snapshot, err := repository.GetHistoricalDatasetResearchSnapshot(ctx, *registeredDatasetID)
	if err != nil {
		fatal(fmt.Errorf("read current registered dataset evidence: %w", err))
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
		fatal(fmt.Errorf("assess current registered dataset integrity: %w", err))
	}

	evidence := researchtrace.Evidence{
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
		Artifact: researchtrace.ArtifactEvidence{
			IntegrityStatus: "PASS", RunID: artifact.Manifest.RunID, FileSHA256: artifactHash,
			ResultSHA256: artifact.ResultSHA256, ApprovalSHA256: artifact.Manifest.Spec.ApprovalSHA256,
			DatasetID: artifact.Manifest.Spec.DatasetID, DatasetSHA256: artifact.Manifest.Spec.DatasetSHA256,
			StrategyName: artifact.Manifest.Spec.StrategyName, StrategyConfigSHA256: artifact.Manifest.Spec.StrategyConfigSHA256,
			Mode: artifact.Manifest.Spec.Mode, CodeVersion: artifact.Manifest.Spec.CodeVersion,
			SessionDates: append([]string(nil), artifact.Manifest.Spec.SessionDates...),
			Inputs:       toInputFingerprints(artifact.Manifest.Spec.Inputs),
		},
		Dataset: researchtrace.DatasetEvidence{
			IntegrityStatus: provenance.Integrity, SourceCheck: provenance.SourceCheck,
			DatasetID: inspection.Manifest.DatasetID, DatasetSHA256: inspection.Manifest.DatasetSHA256,
			ManifestSHA256: provenance.ManifestSHA256, SourceSHA256: inspection.Manifest.SourceSHA256,
			SourceFileSHA256: sourceHash, RegistryInspectionStatus: string(inspection.Status),
			Warnings: append([]string(nil), inspection.Warnings...), Instruments: append([]string(nil), inspection.Manifest.Instruments...),
			Intervals:      append([]string(nil), inspection.Manifest.Intervals...),
			FirstTimestamp: inspection.Manifest.FirstTimestamp, LastTimestamp: inspection.Manifest.LastTimestamp,
		},
		Registry: researchtrace.RegistryEvidence{
			DatasetID: registered.ID, DatasetKey: registered.DatasetKey, Provider: registered.Provider,
			Instrument: registered.Instrument, Interval: registered.Interval, SourceSHA256: registered.SourceSHA256,
			CoverageStart: registered.CoverageStart, CoverageEnd: registered.CoverageEnd,
			CandleCount: registered.CandleCount, SourceKind: registered.SourceKind,
			VolumeStatus: registered.VolumeStatus, Status: registered.Status,
		},
		Readiness: researchtrace.ReadinessEvidence{
			RegistryIntegrity: readiness.RegistryIntegrity, ResearchEligibility: readiness.ResearchEligibility,
			StrictStrategyValidation: readiness.StrictValidation,
		},
	}
	report, err := researchtrace.Evaluate(evidence)
	if err != nil {
		fatal(fmt.Errorf("evaluate research provenance chain: %w", err))
	}
	if err := researchtrace.WriteReport(*outputPath, report); err != nil {
		fatal(fmt.Errorf("write immutable traceability report: %w", err))
	}
	writeJSON(report)
	if report.TraceStatus != "TRACE_VERIFIED" {
		fmt.Fprintf(os.Stderr, "TRACEABILITY NOT VERIFIED — report saved with status %s; inspect failed or unchecked checks.\n", report.TraceStatus)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "RESEARCH PROVENANCE TRACE VERIFIED — local artifact, normalized data, original source bytes, PostgreSQL binding, and registered candle evidence agree. This does not establish strategy validity. No records were modified and no strategy/backtest was executed.")
}

func toInputFingerprints(values []reproducibility.InputFingerprint) []researchtrace.InputFingerprint {
	out := make([]researchtrace.InputFingerprint, 0, len(values))
	for _, value := range values {
		out = append(out, researchtrace.InputFingerprint{Role: value.Role, SHA256: value.SHA256})
	}
	return out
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
	if err == nil {
		err = errors.New("unknown error")
	}
	log.Printf("research provenance trace failed: %v", err)
	os.Exit(1)
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage:")
	fmt.Fprintln(os.Stderr, "  go run ./cmd/tgresearchtrace verify --artifact PATH --dataset-path DIR --source-csv PATH --registered-dataset-id ID --output NEW_REPORT.json")
	fmt.Fprintln(os.Stderr, "  go run ./cmd/tgresearchtrace inspect --report PATH")
	fmt.Fprintln(os.Stderr, "Read-only verification of research provenance and saved trace-report integrity.")
}
