// Package datasetprovenance verifies the local integrity and reproducibility
// metadata of an offline historical dataset. Hashes provide integrity checks,
// not signatures or independent proof of the source's authenticity.
package datasetprovenance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetregistry"
)

type Report struct {
	SchemaVersion  int       `json:"schema_version"`
	GeneratedAt    time.Time `json:"generated_at"`
	DatasetPath    string    `json:"dataset_path"`
	DatasetID      string    `json:"dataset_id,omitempty"`
	DatasetSHA256  string    `json:"dataset_sha256,omitempty"`
	ManifestSHA256 string    `json:"manifest_sha256,omitempty"`
	SourceSHA256   string    `json:"source_sha256,omitempty"`
	SourceCheck    string    `json:"source_check"`
	Integrity      string    `json:"integrity"`
	Timestamp      struct {
		Source    string `json:"source_convention"`
		Canonical string `json:"canonical_convention"`
	} `json:"timestamp_conventions"`
	SourceFile      string   `json:"source_file,omitempty"`
	SourceSizeBytes int64    `json:"source_size_bytes,omitempty"`
	Transformations []string `json:"transformations"`
	VerifiedRows    int      `json:"verified_rows"`
	Errors          []string `json:"errors"`
	Warnings        []string `json:"warnings"`
	Limitations     []string `json:"limitations"`
}

// Verify checks manifest and normalized-data integrity. If sourcePath is given,
// it additionally compares the current local source bytes with source_sha256.
func Verify(datasetPath, sourcePath string) (Report, error) {
	now := time.Now().UTC()
	r := Report{SchemaVersion: 1, GeneratedAt: now, DatasetPath: datasetPath,
		SourceCheck: "NOT_PERFORMED", Integrity: "REJECTED", Transformations: []string{},
		Errors: []string{}, Warnings: []string{}, Limitations: []string{
			"SHA-256 detects byte changes but does not authenticate who supplied or created a file",
			"the manifest is not digitally signed; an attacker able to replace both data and manifest can recompute hashes",
			"source matching proves byte equality with the supplied local file only, not that the source is authoritative or complete",
			"calendar completeness and lifetime listing history require separate evidence",
			"offline historical dataset verification only; no broker connection, credentials, or orders",
		}}
	inspection := datasetregistry.Inspect(datasetPath)
	r.Errors = append(r.Errors, inspection.Errors...)
	r.Warnings = append(r.Warnings, inspection.Warnings...)
	if inspection.Status == datasetregistry.StatusRejected {
		return r, nil
	}
	m := inspection.Manifest
	r.DatasetID, r.DatasetSHA256 = m.DatasetID, m.DatasetSHA256
	r.SourceSHA256, r.SourceFile, r.SourceSizeBytes = m.SourceSHA256, m.SourceFile, m.SourceSizeBytes
	r.Timestamp.Source, r.Timestamp.Canonical = string(m.TimestampConvention), string(m.CanonicalTimestampConvention)
	r.Transformations = append(r.Transformations, m.Transformations...)
	r.VerifiedRows = inspection.RowCount
	manifestPath := filepath.Join(datasetPath, "manifest.json")
	manifestHash, err := hashFile(manifestPath)
	if err != nil {
		r.Errors = append(r.Errors, "hash manifest: "+err.Error())
		return r, nil
	}
	r.ManifestSHA256 = manifestHash
	if m.HashAlgorithm != "" && m.HashAlgorithm != "SHA-256" {
		r.Errors = append(r.Errors, "unsupported manifest hash algorithm: "+m.HashAlgorithm)
	}
	if len(m.Transformations) == 0 {
		r.Warnings = append(r.Warnings, "manifest does not record transformation steps; dataset may predate provenance metadata")
	}
	if sourcePath != "" {
		actual, err := hashFile(sourcePath)
		if err != nil {
			r.SourceCheck = "ERROR"
			r.Errors = append(r.Errors, "hash supplied source: "+err.Error())
		} else if !strings.EqualFold(actual, m.SourceSHA256) {
			r.SourceCheck = "MISMATCH"
			r.Errors = append(r.Errors, fmt.Sprintf("supplied source SHA-256 %s does not match manifest source_sha256 %s", actual, m.SourceSHA256))
		} else {
			r.SourceCheck = "MATCH"
		}
	}
	if len(r.Errors) == 0 {
		r.Integrity = "PASS"
	}
	return r, nil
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

// WriteReport creates a new report file and refuses to overwrite an existing one.
func WriteReport(path string, report Report) error {
	if path == "" {
		return fmt.Errorf("report path is required")
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("report already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
