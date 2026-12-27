// Package ingestion builds immutable, normalized local datasets from supplied
// CSV files. It performs no network requests and never contacts a broker.
package ingestion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

const ManifestVersion = 1

type Config struct {
	SourcePath          string
	DatasetPath         string
	TimestampConvention marketdata.TimestampConvention
	Location            *time.Location
}

type Manifest struct {
	SchemaVersion                int                            `json:"schema_version"`
	DatasetID                    string                         `json:"dataset_id"`
	CreatedAt                    time.Time                      `json:"created_at"`
	SourceFile                   string                         `json:"source_file"`
	SourceSizeBytes              int64                          `json:"source_size_bytes,omitempty"`
	HashAlgorithm                string                         `json:"hash_algorithm,omitempty"`
	Transformations              []string                       `json:"transformations,omitempty"`
	SourceSHA256                 string                         `json:"source_sha256"`
	DatasetSHA256                string                         `json:"dataset_sha256"`
	TimestampConvention          marketdata.TimestampConvention `json:"source_timestamp_convention"`
	CanonicalTimestampConvention marketdata.TimestampConvention `json:"canonical_timestamp_convention"`
	RowsRead                     int                            `json:"rows_read"`
	ValidRows                    int                            `json:"valid_rows"`
	DuplicateCandles             int                            `json:"duplicate_candles"`
	IssueCount                   int                            `json:"issue_count"`
	GapCount                     int                            `json:"gap_count"`
	Instruments                  []string                       `json:"instruments"`
	Intervals                    []string                       `json:"intervals"`
	FirstTimestamp               *time.Time                     `json:"first_timestamp,omitempty"`
	LastTimestamp                *time.Time                     `json:"last_timestamp,omitempty"`
}

type Result struct {
	DatasetPath  string            `json:"dataset_path"`
	ManifestPath string            `json:"manifest_path"`
	Manifest     Manifest          `json:"manifest"`
	SourceReport marketdata.Report `json:"source_report"`
}

// IngestCSV validates and normalizes a local CSV, then atomically publishes a
// new immutable dataset directory. Existing destinations are never replaced.
func IngestCSV(cfg Config) (Result, error) {
	if cfg.SourcePath == "" || cfg.DatasetPath == "" {
		return Result{}, errors.New("source path and dataset path are required")
	}
	sourceInfo, err := os.Stat(cfg.SourcePath)
	if err != nil {
		return Result{}, fmt.Errorf("stat source: %w", err)
	}
	if !sourceInfo.Mode().IsRegular() {
		return Result{}, errors.New("source must be a regular file")
	}
	if _, err := os.Lstat(cfg.DatasetPath); err == nil {
		return Result{}, fmt.Errorf("dataset destination already exists: %s", cfg.DatasetPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("inspect dataset destination: %w", err)
	}

	sourceHash, err := hashFile(cfg.SourcePath)
	if err != nil {
		return Result{}, fmt.Errorf("hash source: %w", err)
	}
	rows, report, err := marketdata.ReadCSVWithOptions(cfg.SourcePath, marketdata.CSVReadOptions{
		Location: cfg.Location, TimestampConvention: cfg.TimestampConvention,
	})
	if err != nil {
		return Result{}, fmt.Errorf("normalize source CSV: %w", err)
	}
	if len(rows) == 0 {
		return Result{}, errors.New("source contains no valid candles; refusing to publish an empty dataset")
	}

	parent := filepath.Dir(cfg.DatasetPath)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return Result{}, fmt.Errorf("create dataset parent: %w", err)
	}
	stage, err := os.MkdirTemp(parent, ".trading-gate-ingest-*")
	if err != nil {
		return Result{}, fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(stage)

	dataPath := filepath.Join(stage, "candles.csv")
	if err := marketdata.WriteNormalizedCSV(dataPath, rows); err != nil {
		return Result{}, fmt.Errorf("write normalized candles: %w", err)
	}
	datasetHash, err := hashFile(dataPath)
	if err != nil {
		return Result{}, fmt.Errorf("hash normalized dataset: %w", err)
	}

	convention := cfg.TimestampConvention
	if convention == "" {
		convention = marketdata.TimestampAtStart
	}
	manifest := Manifest{
		SchemaVersion:                ManifestVersion,
		DatasetID:                    "sha256:" + datasetHash,
		CreatedAt:                    time.Now().UTC(),
		SourceFile:                   filepath.Base(cfg.SourcePath),
		SourceSizeBytes:              sourceInfo.Size(),
		HashAlgorithm:                "SHA-256",
		Transformations:              []string{"parse_source_csv", "apply_source_timestamp_convention", "normalize_to_canonical_timestamp_start", "validate_candles", "write_canonical_csv"},
		SourceSHA256:                 sourceHash,
		DatasetSHA256:                datasetHash,
		TimestampConvention:          convention,
		CanonicalTimestampConvention: marketdata.TimestampAtStart,
		RowsRead:                     report.RowsRead,
		ValidRows:                    report.ValidRows,
		DuplicateCandles:             report.DuplicateCandles,
		IssueCount:                   len(report.Issues),
		GapCount:                     len(report.MissingIntervals),
		Instruments:                  report.Instruments,
		Intervals:                    report.Intervals,
		FirstTimestamp:               report.FirstTimestamp,
		LastTimestamp:                report.LastTimestamp,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Result{}, fmt.Errorf("encode manifest: %w", err)
	}
	manifestBytes = append(manifestBytes, '\n')
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), manifestBytes, 0644); err != nil {
		return Result{}, fmt.Errorf("write manifest: %w", err)
	}
	// Rename publishes the complete directory in one filesystem operation.
	if err := os.Rename(stage, cfg.DatasetPath); err != nil {
		return Result{}, fmt.Errorf("publish immutable dataset: %w", err)
	}
	return Result{
		DatasetPath:  cfg.DatasetPath,
		ManifestPath: filepath.Join(cfg.DatasetPath, "manifest.json"),
		Manifest:     manifest,
		SourceReport: report,
	}, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
