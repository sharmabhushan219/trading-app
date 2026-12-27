package papersimulation

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// SaveReportAt persists a report to an exact local path.
func SaveReportAt(path string, report Report) error {
	if path == "" {
		return fmt.Errorf("report path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(path, encoded, 0644); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

// SaveReport persists an offline paper-simulation report as a JSON artifact.
// It is deliberately local and never transmits simulation data externally.
func SaveReport(directory string, report Report) (string, error) {
	if directory == "" {
		return "", fmt.Errorf("report directory is required")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}
	name := report.Pipeline.Audit.SessionDate
	if name == "" {
		name = time.Now().UTC().Format("20060102T150405Z")
	} else {
		name = name + "-" + time.Now().UTC().Format("150405Z")
	}
	path := filepath.Join(directory, "paper-simulation-"+name+".json")
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode report: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(path, encoded, 0644); err != nil {
		return "", fmt.Errorf("write report: %w", err)
	}
	return path, nil
}

// SaveMultiSessionReportAt persists a multi-session offline paper report.
func SaveMultiSessionReportAt(path string, report MultiSessionReport) error {
	if path == "" {
		return fmt.Errorf("report path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode multi-session report: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(path, encoded, 0644); err != nil {
		return fmt.Errorf("write multi-session report: %w", err)
	}
	return nil
}
