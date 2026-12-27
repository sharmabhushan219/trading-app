// Package datasetregistry inspects and verifies immutable local datasets.
// It performs no network access and never modifies a dataset.
package datasetregistry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

type Status string

const (
	StatusValid    Status = "valid"
	StatusWarnings Status = "warnings"
	StatusRejected Status = "rejected"
)

type Inspection struct {
	Path       string             `json:"path"`
	Status     Status             `json:"status"`
	Manifest   ingestion.Manifest `json:"manifest,omitempty"`
	ActualHash string             `json:"actual_dataset_sha256,omitempty"`
	RowCount   int                `json:"verified_row_count,omitempty"`
	Errors     []string           `json:"errors"`
	Warnings   []string           `json:"warnings"`
}

type Comparison struct {
	Left          Inspection `json:"left"`
	Right         Inspection `json:"right"`
	SameDataset   bool       `json:"same_dataset"`
	ChangedFields []string   `json:"changed_fields"`
}

type Reference struct {
	SchemaVersion int    `json:"schema_version"`
	DatasetID     string `json:"dataset_id"`
	DatasetPath   string `json:"dataset_path"`
	DatasetSHA256 string `json:"dataset_sha256"`
}

func Inspect(path string) Inspection {
	result := Inspection{Path: path, Status: StatusRejected, Errors: []string{}, Warnings: []string{}}
	info, err := os.Lstat(path)
	if err != nil {
		result.Errors = append(result.Errors, "dataset directory: "+err.Error())
		return result
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		result.Errors = append(result.Errors, "dataset path must be a real directory, not a symlink")
		return result
	}
	manifestPath := filepath.Join(path, "manifest.json")
	manifestInfo, err := os.Lstat(manifestPath)
	if err != nil {
		result.Errors = append(result.Errors, "manifest: "+err.Error())
		return result
	}
	if !manifestInfo.Mode().IsRegular() || manifestInfo.Mode()&os.ModeSymlink != 0 {
		result.Errors = append(result.Errors, "manifest must be a regular file")
		return result
	}
	f, err := os.Open(manifestPath)
	if err != nil {
		result.Errors = append(result.Errors, "open manifest: "+err.Error())
		return result
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var manifest ingestion.Manifest
	err = dec.Decode(&manifest)
	if err == nil {
		var extra any
		if e := dec.Decode(&extra); !errors.Is(e, io.EOF) {
			err = errors.New("manifest contains trailing JSON data")
		}
	}
	_ = f.Close()
	if err != nil {
		result.Errors = append(result.Errors, "decode manifest: "+err.Error())
		return result
	}
	result.Manifest = manifest
	if manifest.SchemaVersion != ingestion.ManifestVersion {
		result.Errors = append(result.Errors, fmt.Sprintf("unsupported manifest schema version %d", manifest.SchemaVersion))
	}
	if manifest.DatasetSHA256 == "" || manifest.DatasetID != "sha256:"+manifest.DatasetSHA256 {
		result.Errors = append(result.Errors, "dataset_id must equal sha256: plus dataset_sha256")
	}
	if !isSHA256(manifest.DatasetSHA256) {
		result.Errors = append(result.Errors, "dataset_sha256 must be 64 lowercase hexadecimal characters")
	}
	if !isSHA256(manifest.SourceSHA256) {
		result.Errors = append(result.Errors, "source_sha256 must be 64 lowercase hexadecimal characters")
	}
	if manifest.RowsRead < 0 || manifest.ValidRows <= 0 || manifest.ValidRows > manifest.RowsRead || manifest.DuplicateCandles < 0 || manifest.IssueCount < 0 || manifest.GapCount < 0 {
		result.Errors = append(result.Errors, "manifest row and quality counts are inconsistent")
	}
	if manifest.CanonicalTimestampConvention != marketdata.TimestampAtStart {
		result.Errors = append(result.Errors, "canonical timestamp convention must be start")
	}
	if len(result.Errors) > 0 {
		return result
	}

	dataPath := filepath.Join(path, "candles.csv")
	dataInfo, err := os.Lstat(dataPath)
	if err != nil {
		result.Errors = append(result.Errors, "candles.csv: "+err.Error())
		return result
	}
	if !dataInfo.Mode().IsRegular() || dataInfo.Mode()&os.ModeSymlink != 0 {
		result.Errors = append(result.Errors, "candles.csv must be a regular file")
		return result
	}
	hash, err := hashFile(dataPath)
	if err != nil {
		result.Errors = append(result.Errors, "hash candles.csv: "+err.Error())
		return result
	}
	result.ActualHash = hash
	if hash != manifest.DatasetSHA256 {
		result.Errors = append(result.Errors, "candles.csv SHA-256 does not match manifest")
		return result
	}
	rows, report, err := marketdata.ReadCSVWithOptions(dataPath, marketdata.CSVReadOptions{TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		result.Errors = append(result.Errors, "validate candles.csv: "+err.Error())
		return result
	}
	result.RowCount = len(rows)
	if len(rows) != manifest.ValidRows {
		result.Errors = append(result.Errors, fmt.Sprintf("manifest valid_rows=%d but CSV contains %d valid rows", manifest.ValidRows, len(rows)))
	}
	if report.RowsRead != manifest.ValidRows || len(report.Issues) != 0 || report.DuplicateCandles != 0 {
		result.Errors = append(result.Errors, "normalized candles.csv contains invalid or duplicate rows")
	}
	if !sameStrings(report.Instruments, manifest.Instruments) {
		result.Errors = append(result.Errors, "manifest instrument list does not match candles.csv")
	}
	if !sameStrings(report.Intervals, manifest.Intervals) {
		result.Errors = append(result.Errors, "manifest interval list does not match candles.csv")
	}
	if len(result.Errors) > 0 {
		return result
	}
	if manifest.IssueCount > 0 || manifest.GapCount > 0 || manifest.DuplicateCandles > 0 {
		result.Status = StatusWarnings
		if manifest.IssueCount > 0 {
			result.Warnings = append(result.Warnings, "source ingestion reported invalid rows or parser issues")
		}
		if manifest.GapCount > 0 {
			result.Warnings = append(result.Warnings, "source ingestion detected possible candle gaps; this is not an exchange-calendar completeness proof")
		}
		if manifest.DuplicateCandles > 0 {
			result.Warnings = append(result.Warnings, "source ingestion excluded duplicate candles")
		}
	} else {
		result.Status = StatusValid
	}
	return result
}

func List(root string) ([]Inspection, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read dataset root: %w", err)
	}
	out := make([]Inspection, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		out = append(out, Inspect(filepath.Join(root, entry.Name())))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func Compare(leftPath, rightPath string) Comparison {
	left, right := Inspect(leftPath), Inspect(rightPath)
	c := Comparison{Left: left, Right: right, SameDataset: left.Status != StatusRejected && right.Status != StatusRejected && left.Manifest.DatasetID == right.Manifest.DatasetID, ChangedFields: []string{}}
	if left.Status == StatusRejected || right.Status == StatusRejected {
		c.ChangedFields = append(c.ChangedFields, "verification_status")
		return c
	}
	if left.Manifest.DatasetSHA256 != right.Manifest.DatasetSHA256 {
		c.ChangedFields = append(c.ChangedFields, "dataset_sha256")
	}
	if left.Manifest.ValidRows != right.Manifest.ValidRows {
		c.ChangedFields = append(c.ChangedFields, "valid_rows")
	}
	if !sameStrings(left.Manifest.Instruments, right.Manifest.Instruments) {
		c.ChangedFields = append(c.ChangedFields, "instruments")
	}
	if !sameStrings(left.Manifest.Intervals, right.Manifest.Intervals) {
		c.ChangedFields = append(c.ChangedFields, "intervals")
	}
	if !sameTimestamp(left.Manifest.FirstTimestamp, right.Manifest.FirstTimestamp) {
		c.ChangedFields = append(c.ChangedFields, "first_timestamp")
	}
	if !sameTimestamp(left.Manifest.LastTimestamp, right.Manifest.LastTimestamp) {
		c.ChangedFields = append(c.ChangedFields, "last_timestamp")
	}
	if left.Manifest.IssueCount != right.Manifest.IssueCount {
		c.ChangedFields = append(c.ChangedFields, "issue_count")
	}
	if left.Manifest.GapCount != right.Manifest.GapCount {
		c.ChangedFields = append(c.ChangedFields, "gap_count")
	}
	if left.Manifest.DuplicateCandles != right.Manifest.DuplicateCandles {
		c.ChangedFields = append(c.ChangedFields, "duplicate_candles")
	}
	return c
}

func CreateReference(datasetPath, referencePath string) (Reference, error) {
	checked := Inspect(datasetPath)
	if checked.Status == StatusRejected {
		return Reference{}, fmt.Errorf("cannot reference rejected dataset: %s", strings.Join(checked.Errors, "; "))
	}
	absDataset, err := filepath.Abs(datasetPath)
	if err != nil {
		return Reference{}, err
	}
	absRef, err := filepath.Abs(referencePath)
	if err != nil {
		return Reference{}, err
	}
	rel, err := filepath.Rel(filepath.Dir(absRef), absDataset)
	if err != nil {
		return Reference{}, err
	}
	ref := Reference{SchemaVersion: 1, DatasetID: checked.Manifest.DatasetID, DatasetPath: rel, DatasetSHA256: checked.Manifest.DatasetSHA256}
	if _, err := os.Lstat(referencePath); err == nil {
		return Reference{}, errors.New("reference output already exists; refusing to overwrite")
	} else if !errors.Is(err, os.ErrNotExist) {
		return Reference{}, err
	}
	if err := os.MkdirAll(filepath.Dir(absRef), 0755); err != nil {
		return Reference{}, err
	}
	b, err := json.MarshalIndent(ref, "", "  ")
	if err != nil {
		return Reference{}, err
	}
	b = append(b, '\n')
	f, err := os.OpenFile(absRef, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return Reference{}, err
	}
	_, writeErr := f.Write(b)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(absRef)
		return Reference{}, writeErr
	}
	if closeErr != nil {
		_ = os.Remove(absRef)
		return Reference{}, closeErr
	}
	return ref, nil
}

func VerifyReference(referencePath string) (Inspection, error) {
	b, err := os.ReadFile(referencePath)
	if err != nil {
		return Inspection{}, err
	}
	var ref Reference
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ref); err != nil {
		return Inspection{}, fmt.Errorf("decode dataset reference: %w", err)
	}
	if ref.SchemaVersion != 1 || ref.DatasetPath == "" || !isSHA256(ref.DatasetSHA256) || ref.DatasetID != "sha256:"+ref.DatasetSHA256 {
		return Inspection{}, errors.New("invalid dataset reference fields")
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return Inspection{}, errors.New("dataset reference contains trailing JSON data")
	}
	path := ref.DatasetPath
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(referencePath), path)
	}
	checked := Inspect(filepath.Clean(path))
	if checked.Status != StatusRejected && (checked.Manifest.DatasetID != ref.DatasetID || checked.Manifest.DatasetSHA256 != ref.DatasetSHA256) {
		checked.Status = StatusRejected
		checked.Errors = append(checked.Errors, "dataset does not match pinned reference")
	}
	return checked, nil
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
func isSHA256(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	aa := append([]string(nil), a...)
	bb := append([]string(nil), b...)
	sort.Strings(aa)
	sort.Strings(bb)
	for i := range aa {
		if aa[i] != bb[i] {
			return false
		}
	}
	return true
}
func sameTimestamp(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}
