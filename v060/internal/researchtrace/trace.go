// Package researchtrace builds read-only provenance reports across an offline
// research artifact, its normalized dataset, the original source CSV, and the
// PostgreSQL binding/registry records. A successful trace is an integrity
// result, not a claim that the strategy is valid or profitable.
package researchtrace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const SchemaVersion = 1

const (
	StatusPass       = "PASS"
	StatusFail       = "FAIL"
	StatusNotChecked = "NOT_CHECKED"
)

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type BindingEvidence struct {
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

type InputFingerprint struct {
	Role   string `json:"role"`
	SHA256 string `json:"sha256"`
}

type ArtifactEvidence struct {
	IntegrityStatus      string             `json:"integrity_status"`
	RunID                string             `json:"run_id,omitempty"`
	FileSHA256           string             `json:"file_sha256,omitempty"`
	ResultSHA256         string             `json:"result_sha256,omitempty"`
	ApprovalSHA256       string             `json:"approval_evidence_sha256,omitempty"`
	DatasetID            string             `json:"dataset_id,omitempty"`
	DatasetSHA256        string             `json:"dataset_sha256,omitempty"`
	StrategyName         string             `json:"strategy_name,omitempty"`
	StrategyConfigSHA256 string             `json:"strategy_config_sha256,omitempty"`
	Mode                 string             `json:"mode,omitempty"`
	CodeVersion          string             `json:"code_version,omitempty"`
	SessionDates         []string           `json:"session_dates,omitempty"`
	Inputs               []InputFingerprint `json:"inputs,omitempty"`
}

type DatasetEvidence struct {
	IntegrityStatus          string     `json:"integrity_status"`
	SourceCheck              string     `json:"source_check"`
	DatasetID                string     `json:"dataset_id,omitempty"`
	DatasetSHA256            string     `json:"dataset_sha256,omitempty"`
	ManifestSHA256           string     `json:"manifest_sha256,omitempty"`
	SourceSHA256             string     `json:"source_sha256,omitempty"`
	SourceFileSHA256         string     `json:"source_file_sha256,omitempty"`
	RegistryInspectionStatus string     `json:"registry_inspection_status,omitempty"`
	Warnings                 []string   `json:"warnings,omitempty"`
	Instruments              []string   `json:"instruments,omitempty"`
	Intervals                []string   `json:"intervals,omitempty"`
	FirstTimestamp           *time.Time `json:"first_timestamp,omitempty"`
	LastTimestamp            *time.Time `json:"last_timestamp,omitempty"`
}

type RegistryEvidence struct {
	DatasetID     uint64    `json:"dataset_id"`
	DatasetKey    string    `json:"dataset_key"`
	Provider      string    `json:"provider"`
	Instrument    string    `json:"instrument"`
	Interval      string    `json:"interval"`
	SourceSHA256  string    `json:"source_sha256"`
	CoverageStart time.Time `json:"coverage_start"`
	CoverageEnd   time.Time `json:"coverage_end"`
	CandleCount   int       `json:"candle_count"`
	SourceKind    string    `json:"source_kind"`
	VolumeStatus  string    `json:"volume_status"`
	Status        string    `json:"status"`
}

type ReadinessEvidence struct {
	RegistryIntegrity        string `json:"registry_integrity"`
	ResearchEligibility      string `json:"research_eligibility"`
	StrictStrategyValidation string `json:"strict_strategy_validation"`
}

type Evidence struct {
	GeneratedAt time.Time         `json:"-"`
	Binding     BindingEvidence   `json:"binding"`
	Artifact    ArtifactEvidence  `json:"artifact"`
	Dataset     DatasetEvidence   `json:"dataset"`
	Registry    RegistryEvidence  `json:"registry"`
	Readiness   ReadinessEvidence `json:"readiness"`
}

type Report struct {
	SchemaVersion int               `json:"schema_version"`
	GeneratedAt   time.Time         `json:"generated_at_utc"`
	TraceStatus   string            `json:"trace_status"`
	Binding       BindingEvidence   `json:"binding"`
	Artifact      ArtifactEvidence  `json:"artifact"`
	Dataset       DatasetEvidence   `json:"dataset"`
	Registry      RegistryEvidence  `json:"registry"`
	Readiness     ReadinessEvidence `json:"readiness"`
	Checks        []Check           `json:"checks"`
	Limitations   []string          `json:"limitations"`
	ReportSHA256  string            `json:"report_sha256"`
}

// Evaluate compares the current read-only evidence with the immutable database
// binding. Missing local-file evidence is represented as NOT_CHECKED; it never
// silently becomes PASS. Database-only API responses therefore remain partial.
func Evaluate(e Evidence) (Report, error) {
	b := e.Binding
	if strings.TrimSpace(b.ResearchRunID) == "" || b.RegisteredDatasetID == 0 {
		return Report{}, errors.New("binding research run ID and registered dataset ID are required")
	}
	generated := e.GeneratedAt
	if generated.IsZero() {
		generated = time.Now().UTC()
	}
	r := Report{
		SchemaVersion: SchemaVersion, GeneratedAt: generated.UTC(), TraceStatus: "DATABASE_ONLY_PARTIAL",
		Binding: b, Artifact: e.Artifact, Dataset: e.Dataset, Registry: e.Registry, Readiness: e.Readiness,
		Checks: []Check{}, Limitations: []string{
			"SHA-256 verifies local byte integrity; it does not authenticate the publisher or prove market-data authority",
			"a traceability PASS confirms the recorded artifact/dataset/registry identity chain only; it does not establish strategy validity, profitability, or future performance",
			"research eligibility is reported separately; this trace does not upgrade INTERVAL_SPECIFIC_REVIEW_REQUIRED or BLOCKED states",
			"exchange-calendar completeness, corporate actions, survivorship bias, and lifetime listing history require separate evidence",
			"offline historical research and paper simulation only; no broker connection, credentials, live feed, or order API",
		},
	}

	addStatus(&r, "artifact_internal_integrity", e.Artifact.IntegrityStatus, "immutable research artifact signature fields and result digest were verified by the artifact reader")
	addEqual(&r, "artifact_file_sha256_matches_binding", e.Artifact.FileSHA256, b.ArtifactSHA256, "artifact file bytes match the SHA-256 recorded in PostgreSQL")
	addEqual(&r, "artifact_run_id_matches_binding", e.Artifact.RunID, b.ResearchRunID, "artifact run identity matches the stored binding")
	addEqual(&r, "artifact_result_sha256_matches_binding", e.Artifact.ResultSHA256, b.ResultSHA256, "canonical research result digest matches the stored binding")
	addEqual(&r, "artifact_dataset_id_matches_binding", e.Artifact.DatasetID, b.ArtifactDatasetID, "artifact dataset ID matches the database binding")
	addEqual(&r, "artifact_dataset_sha256_matches_binding", e.Artifact.DatasetSHA256, b.ArtifactDatasetSHA256, "artifact normalized-data digest matches the database binding")
	addEqual(&r, "artifact_strategy_matches_binding", e.Artifact.StrategyName, b.StrategyName, "artifact strategy name matches the database binding")
	addEqual(&r, "artifact_strategy_config_matches_binding", e.Artifact.StrategyConfigSHA256, b.StrategyConfigSHA256, "artifact strategy configuration checksum matches the database binding")
	addEqual(&r, "artifact_mode_matches_binding", e.Artifact.Mode, b.Mode, "artifact execution mode matches the database binding")
	addEqual(&r, "artifact_code_version_matches_binding", e.Artifact.CodeVersion, b.CodeVersion, "artifact code version matches the database binding")
	addStatus(&r, "normalized_dataset_integrity", e.Dataset.IntegrityStatus, "normalized candles.csv was checked against its manifest")
	addInspectionStatus(&r, e.Dataset.RegistryInspectionStatus)
	addEqual(&r, "manifest_sha256_matches_binding", e.Dataset.ManifestSHA256, b.ManifestSHA256, "manifest bytes match the manifest digest stored in PostgreSQL")
	addStatus(&r, "source_csv_verification", e.Dataset.SourceCheck, "dataset provenance verifier compared the supplied source CSV to manifest source_sha256")
	addEqual(&r, "artifact_dataset_identity_matches_manifest", e.Artifact.DatasetID, e.Dataset.DatasetID, "artifact dataset ID and manifest dataset ID agree")
	addEqual(&r, "artifact_dataset_sha256_matches_manifest", e.Artifact.DatasetSHA256, e.Dataset.DatasetSHA256, "artifact normalized-data digest and manifest digest agree")
	addEqual(&r, "source_csv_matches_manifest", e.Dataset.SourceFileSHA256, e.Dataset.SourceSHA256, "supplied original source CSV bytes match manifest source_sha256")
	addEqual(&r, "source_sha256_matches_binding", e.Dataset.SourceSHA256, b.SourceSHA256, "manifest source checksum matches the immutable database binding")
	if len(e.Dataset.Instruments) == 0 {
		addUnchecked(&r, "manifest_contains_registered_instrument", "local manifest bytes were not inspected by this interface")
	} else {
		addIdentityCheck(&r, "manifest_contains_registered_instrument", containsFold(e.Dataset.Instruments, b.Instrument), "registered instrument is declared by the normalized dataset manifest")
	}
	if len(e.Dataset.Intervals) == 0 {
		addUnchecked(&r, "manifest_contains_registered_interval", "local manifest bytes were not inspected by this interface")
	} else {
		addIdentityCheck(&r, "manifest_contains_registered_interval", containsFold(e.Dataset.Intervals, b.Interval), "registered interval is declared by the normalized dataset manifest")
	}
	addIdentityCheck(&r, "registered_dataset_identity_matches_binding", registryMatchesBinding(e.Registry, b), "current PostgreSQL registry identity still matches the immutable binding")
	addIdentityCheck(&r, "registered_coverage_matches_binding", coverageMatches(e.Registry, b), "current registry coverage still matches the immutable binding")
	if e.Dataset.FirstTimestamp == nil || e.Dataset.LastTimestamp == nil {
		addUnchecked(&r, "manifest_covers_registered_dataset", "local manifest time boundaries were not inspected by this interface")
	} else {
		addIdentityCheck(&r, "manifest_covers_registered_dataset", manifestCovers(e.Dataset, e.Registry), "registered coverage is contained by the verified manifest coverage")
	}
	addStatus(&r, "registered_candle_integrity", e.Readiness.RegistryIntegrity, "current PostgreSQL candle rows reconcile with immutable dataset registry counts and boundaries")

	failed, unchecked := false, false
	for _, check := range r.Checks {
		switch check.Status {
		case StatusFail:
			failed = true
		case StatusNotChecked:
			unchecked = true
		}
	}
	switch {
	case failed:
		r.TraceStatus = "MISMATCH_DETECTED"
	case unchecked:
		r.TraceStatus = "DATABASE_ONLY_PARTIAL"
	default:
		r.TraceStatus = "TRACE_VERIFIED"
	}
	if strings.TrimSpace(r.Readiness.StrictStrategyValidation) == "" {
		r.Readiness.StrictStrategyValidation = "NOT_ESTABLISHED"
	}
	if unchecked {
		r.Limitations = append(r.Limitations, "this report includes database-only evidence; local artifact, manifest, normalized CSV, and source CSV bytes must be verified with the local tgresearchtrace CLI")
	}
	if len(r.Dataset.Warnings) > 0 || r.Dataset.RegistryInspectionStatus == "warnings" {
		r.Limitations = append(r.Limitations, "the immutable dataset manifest records ingestion quality warnings; inspect the warning details before interpreting research results")
	}
	if err := Seal(&r); err != nil {
		return Report{}, err
	}
	return r, nil
}

func addStatus(r *Report, name, actual, detail string) {
	status := normalizeStatus(actual)
	r.Checks = append(r.Checks, Check{Name: name, Status: status, Detail: detail})
}

func addInspectionStatus(r *Report, actual string) {
	status := StatusNotChecked
	switch strings.ToLower(strings.TrimSpace(actual)) {
	case "valid", "warnings":
		status = StatusPass
	case "rejected":
		status = StatusFail
	}
	r.Checks = append(r.Checks, Check{Name: "normalized_dataset_manifest_inspection", Status: status, Detail: "dataset manifest and normalized candle file passed structural inspection; any quality warnings are retained separately"})
}

func addEqual(r *Report, name, actual, expected, detail string) {
	status := StatusNotChecked
	if actual != "" && expected != "" {
		status = StatusFail
		if strings.EqualFold(strings.TrimSpace(actual), strings.TrimSpace(expected)) {
			status = StatusPass
		}
	}
	r.Checks = append(r.Checks, Check{Name: name, Status: status, Detail: detail})
}

func addIdentityCheck(r *Report, name string, ok bool, detail string) {
	status := StatusFail
	if ok {
		status = StatusPass
	}
	r.Checks = append(r.Checks, Check{Name: name, Status: status, Detail: detail})
}

func addUnchecked(r *Report, name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Status: StatusNotChecked, Detail: detail})
}

func normalizeStatus(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case StatusPass, "MATCH", "VALID":
		return StatusPass
	case StatusFail, "REJECTED", "MISMATCH", "ERROR", "FAILURE":
		return StatusFail
	default:
		return StatusNotChecked
	}
}

func registryMatchesBinding(r RegistryEvidence, b BindingEvidence) bool {
	return r.DatasetID == b.RegisteredDatasetID && strings.EqualFold(r.DatasetKey, b.DatasetKey) &&
		r.Provider == b.Provider && strings.EqualFold(r.Instrument, b.Instrument) &&
		strings.EqualFold(r.Interval, b.Interval) && strings.EqualFold(r.SourceSHA256, b.SourceSHA256) &&
		r.Status == "REGISTERED" && r.SourceKind == "HISTORICAL_CANDLE" && r.VolumeStatus == "PROVIDED"
}

func coverageMatches(r RegistryEvidence, b BindingEvidence) bool {
	return !r.CoverageStart.IsZero() && !r.CoverageEnd.IsZero() &&
		r.CoverageStart.UTC().Equal(b.CoverageStart.UTC()) && r.CoverageEnd.UTC().Equal(b.CoverageEnd.UTC())
}

func manifestCovers(d DatasetEvidence, r RegistryEvidence) bool {
	if d.FirstTimestamp == nil || d.LastTimestamp == nil || d.FirstTimestamp.IsZero() || d.LastTimestamp.IsZero() || r.CoverageStart.IsZero() || r.CoverageEnd.IsZero() {
		return false
	}
	return !r.CoverageStart.Before(*d.FirstTimestamp) && !r.CoverageEnd.After(*d.LastTimestamp)
}

func containsFold(values []string, wanted string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(wanted)) && strings.TrimSpace(wanted) != "" {
			return true
		}
	}
	return false
}

// Seal computes a stable SHA-256 over the report with report_sha256 omitted.
func Seal(report *Report) error {
	if report == nil {
		return errors.New("report must not be nil")
	}
	if report.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported trace report schema version %d", report.SchemaVersion)
	}
	if report.GeneratedAt.IsZero() || strings.TrimSpace(report.Binding.ResearchRunID) == "" || report.Binding.RegisteredDatasetID == 0 {
		return errors.New("trace report requires a timestamp, run ID, and registered dataset ID")
	}
	report.ReportSHA256 = ""
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	report.ReportSHA256 = hex.EncodeToString(digest[:])
	return nil
}

func VerifySeal(report Report) error {
	if report.ReportSHA256 == "" {
		return errors.New("trace report SHA-256 is missing")
	}
	expected := report.ReportSHA256
	if err := Seal(&report); err != nil {
		return err
	}
	if !strings.EqualFold(expected, report.ReportSHA256) {
		return errors.New("trace report SHA-256 does not match its contents")
	}
	return nil
}

// ReadReport loads a previously written trace report with strict JSON parsing
// and verifies its embedded report SHA-256 before returning it.
func ReadReport(path string) (Report, error) {
	var report Report
	f, err := os.Open(path)
	if err != nil {
		return Report{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Report{}, err
	}
	if info.Size() > 8<<20 {
		return Report{}, errors.New("trace report exceeds the 8 MiB safety limit")
	}
	decoder := json.NewDecoder(io.LimitReader(f, 8<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		return Report{}, fmt.Errorf("decode trace report: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Report{}, errors.New("trace report contains trailing JSON data")
	}
	if err := VerifySeal(report); err != nil {
		return Report{}, err
	}
	return report, nil
}

// WriteReport writes a sealed report atomically and refuses to overwrite an
// existing evidence file.
func WriteReport(path string, report Report) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("output report path is required")
	}
	if err := VerifySeal(report); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("refusing to overwrite existing trace report: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(parent, ".tg-trace-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Link(tmpName, path); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("refusing to overwrite existing trace report: %s", path)
		}
		return err
	}
	if dir, err := os.Open(parent); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}
