package papersimulation

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// SaveReportAt persists a report to an exact local path without replacing an
// existing artifact. Report files are historical evidence, so a repeated run
// must use a new path rather than silently overwrite an earlier result.
func SaveReportAt(path string, report Report) error {
	if path == "" {
		return fmt.Errorf("report path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	encoded, err := marshalReport(report)
	if err != nil {
		return err
	}
	return writeNewReport(path, encoded)
}

// SaveReport persists an offline paper-simulation report under a unique name.
// The name includes nanoseconds to reduce collisions between rapid runs.
func SaveReport(directory string, report Report) (string, error) {
	if directory == "" {
		return "", fmt.Errorf("report directory is required")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}
	name := report.Pipeline.Audit.SessionDate
	if name == "" {
		name = time.Now().UTC().Format("20060102T150405.000000000Z")
	} else {
		name = name + "-" + time.Now().UTC().Format("150405.000000000Z")
	}
	path := filepath.Join(directory, "paper-simulation-"+name+".json")
	if err := SaveReportAt(path, report); err != nil {
		return "", err
	}
	return path, nil
}

// SaveMultiSessionReportAt persists a multi-session offline paper report
// without replacing an existing artifact.
func SaveMultiSessionReportAt(path string, report MultiSessionReport) error {
	if path == "" {
		return fmt.Errorf("report path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	encoded, err := marshalMultiSessionReport(report)
	if err != nil {
		return err
	}
	return writeNewReport(path, encoded)
}

func marshalReport(report Report) ([]byte, error) {
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode report: %w", err)
	}
	return append(encoded, '\n'), nil
}

func marshalMultiSessionReport(report MultiSessionReport) ([]byte, error) {
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode multi-session report: %w", err)
	}
	return append(encoded, '\n'), nil
}

// writeNewReport uses O_EXCL so a pre-existing report can never be silently
// replaced. On a failed write it removes the incomplete file.
func writeNewReport(path string, contents []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("refusing to overwrite existing report %q", path)
		}
		return fmt.Errorf("create report %q: %w", path, err)
	}
	if _, err := file.Write(contents); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write report %q: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("sync report %q: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("close report %q: %w", path, err)
	}
	return nil
}
