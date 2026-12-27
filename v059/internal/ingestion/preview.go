package ingestion

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"trading-gate-offline-data-proof/internal/marketdata"
)

// Preview describes the result of validating a candle CSV without publishing
// a dataset. A preview is diagnostic only; it does not create files.
type Preview struct {
	SourceFile      string              `json:"source_file"`
	SourceSizeBytes int64               `json:"source_size_bytes"`
	SourceSHA256    string              `json:"source_sha256"`
	SourceReport    marketdata.Report   `json:"source_report"`
	Sample          []marketdata.Candle `json:"sample"`
	ReadyToPublish  bool                `json:"ready_to_publish"`
	PublishWarnings []string            `json:"publish_warnings"`
	BlockingReasons []string            `json:"blocking_reasons"`
}

// PreviewCSV runs the same parser and validation used by IngestCSV, but does
// not create a dataset directory or modify the source file.
func PreviewCSV(cfg Config, sampleLimit int) (Preview, error) {
	if strings.TrimSpace(cfg.SourcePath) == "" {
		return Preview{}, fmt.Errorf("source path is required")
	}
	info, err := os.Stat(cfg.SourcePath)
	if err != nil {
		return Preview{}, fmt.Errorf("stat source: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Preview{}, fmt.Errorf("source must be a regular file")
	}
	rows, report, err := marketdata.ReadCSVWithOptions(cfg.SourcePath, marketdata.CSVReadOptions{
		Location: cfg.Location, TimestampConvention: cfg.TimestampConvention,
	})
	if err != nil {
		return Preview{}, fmt.Errorf("validate source CSV: %w", err)
	}
	hash, err := hashFile(cfg.SourcePath)
	if err != nil {
		return Preview{}, fmt.Errorf("hash source: %w", err)
	}
	if sampleLimit <= 0 {
		sampleLimit = 10
	}
	if sampleLimit > 50 {
		sampleLimit = 50
	}
	if len(rows) < sampleLimit {
		sampleLimit = len(rows)
	}
	result := Preview{
		SourceFile: filepath.Base(cfg.SourcePath), SourceSizeBytes: info.Size(),
		SourceSHA256: hash, SourceReport: report,
		Sample:         append([]marketdata.Candle(nil), rows[:sampleLimit]...),
		ReadyToPublish: len(rows) > 0, PublishWarnings: []string{}, BlockingReasons: []string{},
	}
	// Do not expose an absolute server path in a response.
	result.SourceReport.File = filepath.Base(cfg.SourcePath)
	if len(rows) == 0 {
		result.BlockingReasons = append(result.BlockingReasons, "No valid candle rows were found; an empty dataset cannot be published.")
	}
	if report.DuplicateCandles > 0 {
		result.PublishWarnings = append(result.PublishWarnings, fmt.Sprintf("%d duplicate candle rows were skipped.", report.DuplicateCandles))
	}
	if len(report.Issues) > 0 {
		result.PublishWarnings = append(result.PublishWarnings, fmt.Sprintf("%d source-row validation issues were found. Invalid rows will not be included in the normalized dataset.", len(report.Issues)))
	}
	if len(report.MissingIntervals) > 0 {
		result.PublishWarnings = append(result.PublishWarnings, fmt.Sprintf("%d intraday gap ranges were detected. Calendar completeness requires a separate exchange-session audit.", len(report.MissingIntervals)))
	}
	return result, nil
}
