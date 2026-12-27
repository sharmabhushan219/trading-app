package reproducibility

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
)

var shaPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func BuildManifest(spec RunSpec, createdAt time.Time) (Manifest, error) {
	normalized, err := normalizeSpec(spec)
	if err != nil {
		return Manifest{}, err
	}
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	identityBytes, err := json.Marshal(normalized)
	if err != nil {
		return Manifest{}, fmt.Errorf("encode run identity: %w", err)
	}
	digest := sha256.Sum256(identityBytes)
	return Manifest{SchemaVersion: SchemaVersion, RunID: "sha256:" + hex.EncodeToString(digest[:]), CreatedAt: createdAt.UTC(), Spec: normalized}, nil
}

func normalizeSpec(spec RunSpec) (RunSpec, error) {
	spec.DatasetID = strings.TrimSpace(spec.DatasetID)
	spec.DatasetSHA256 = strings.ToLower(strings.TrimSpace(spec.DatasetSHA256))
	spec.ApprovalSHA256 = strings.ToLower(strings.TrimSpace(spec.ApprovalSHA256))
	spec.StrategyName = strings.TrimSpace(spec.StrategyName)
	spec.StrategyConfigSHA256 = strings.ToLower(strings.TrimSpace(spec.StrategyConfigSHA256))
	spec.Mode = strings.TrimSpace(spec.Mode)
	spec.CodeVersion = strings.TrimSpace(spec.CodeVersion)
	if spec.DatasetID == "" || spec.StrategyName == "" || spec.Mode == "" || spec.CodeVersion == "" {
		return RunSpec{}, errors.New("dataset ID, strategy name, mode, and code version are required")
	}
	if !shaPattern.MatchString(spec.DatasetSHA256) || !shaPattern.MatchString(spec.ApprovalSHA256) || !shaPattern.MatchString(spec.StrategyConfigSHA256) {
		return RunSpec{}, errors.New("dataset, approval evidence, and strategy configuration fingerprints must be 64-character SHA-256 hex values")
	}
	if len(spec.SessionDates) == 0 {
		return RunSpec{}, errors.New("at least one session date is required")
	}
	for i, date := range spec.SessionDates {
		parsed, err := time.Parse("2006-01-02", date)
		if err != nil || parsed.Format("2006-01-02") != date {
			return RunSpec{}, fmt.Errorf("session date %d must use YYYY-MM-DD", i+1)
		}
		if i > 0 && date <= spec.SessionDates[i-1] {
			return RunSpec{}, errors.New("session dates must be unique and strictly chronological")
		}
	}
	if len(spec.Inputs) == 0 {
		return RunSpec{}, errors.New("at least one configuration input fingerprint is required")
	}
	spec.Inputs = append([]InputFingerprint(nil), spec.Inputs...)
	spec.SessionDates = append([]string(nil), spec.SessionDates...)
	for i := range spec.Inputs {
		spec.Inputs[i].Role = strings.TrimSpace(spec.Inputs[i].Role)
		spec.Inputs[i].SHA256 = strings.ToLower(strings.TrimSpace(spec.Inputs[i].SHA256))
		if spec.Inputs[i].Role == "" || !shaPattern.MatchString(spec.Inputs[i].SHA256) {
			return RunSpec{}, fmt.Errorf("input fingerprint %d requires a role and 64-character SHA-256", i+1)
		}
	}
	sort.Slice(spec.Inputs, func(i, j int) bool {
		if spec.Inputs[i].Role == spec.Inputs[j].Role {
			return spec.Inputs[i].SHA256 < spec.Inputs[j].SHA256
		}
		return spec.Inputs[i].Role < spec.Inputs[j].Role
	})
	for i := 1; i < len(spec.Inputs); i++ {
		if spec.Inputs[i].Role == spec.Inputs[i-1].Role {
			return RunSpec{}, fmt.Errorf("duplicate input role %q", spec.Inputs[i].Role)
		}
	}
	return spec, nil
}

func FingerprintJSON(raw json.RawMessage) (string, error) {
	canonical, err := canonicalJSON(raw)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:]), nil
}

func BuildArtifact(manifest Manifest, result json.RawMessage) (Artifact, error) {
	if err := VerifyManifest(manifest); err != nil {
		return Artifact{}, err
	}
	canonical, err := canonicalJSON(result)
	if err != nil {
		return Artifact{}, fmt.Errorf("canonicalize result JSON: %w", err)
	}
	digest := sha256.Sum256(canonical)
	return Artifact{Manifest: manifest, ResultSHA256: hex.EncodeToString(digest[:]), Result: canonical}, nil
}

func VerifyManifest(manifest Manifest) error {
	if manifest.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported manifest schema version %d", manifest.SchemaVersion)
	}
	rebuilt, err := BuildManifest(manifest.Spec, manifest.CreatedAt)
	if err != nil {
		return err
	}
	if rebuilt.RunID != manifest.RunID {
		return errors.New("run ID does not match the declared inputs and configuration")
	}
	if !reflect.DeepEqual(rebuilt.Spec, manifest.Spec) {
		return errors.New("run specification is not in canonical normalized form")
	}
	if manifest.CreatedAt.IsZero() {
		return errors.New("manifest creation timestamp is required")
	}
	return nil
}

func VerifyArtifact(artifact Artifact) error {
	if err := VerifyManifest(artifact.Manifest); err != nil {
		return fmt.Errorf("manifest verification failed: %w", err)
	}
	canonical, err := canonicalJSON(artifact.Result)
	if err != nil {
		return fmt.Errorf("result JSON is invalid: %w", err)
	}
	digest := sha256.Sum256(canonical)
	if !strings.EqualFold(hex.EncodeToString(digest[:]), artifact.ResultSHA256) {
		return errors.New("result SHA-256 does not match artifact result")
	}
	return nil
}

func WriteArtifact(path string, artifact Artifact) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("artifact output path is required")
	}
	if err := VerifyArtifact(artifact); err != nil {
		return err
	}
	data, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		return err
	}
	return writeNewAtomic(path, append(data, '\n'))
}

func ReadArtifact(path string) (Artifact, error) {
	var artifact Artifact
	f, err := os.Open(path)
	if err != nil {
		return Artifact{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Artifact{}, err
	}
	if info.Size() > 64<<20 {
		return Artifact{}, errors.New("run artifact exceeds the 64 MiB safety limit")
	}
	decoder := json.NewDecoder(io.LimitReader(f, 64<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&artifact); err != nil {
		return Artifact{}, fmt.Errorf("decode run artifact: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Artifact{}, errors.New("run artifact contains trailing JSON data")
	}
	if err := VerifyArtifact(artifact); err != nil {
		return Artifact{}, err
	}
	return artifact, nil
}

func writeNewAtomic(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0750); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("refusing to overwrite existing evidence: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.CreateTemp(parent, ".tg-evidence-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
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
	// A hard link publishes the fully written file atomically and fails if the
	// destination already exists, unlike a rename that can replace evidence.
	if err := os.Link(tmpName, path); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("refusing to overwrite existing evidence: %s", path)
		}
		return err
	}
	if dir, err := os.Open(parent); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func canonicalJSON(raw json.RawMessage) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 || !json.Valid(raw) {
		return nil, errors.New("a valid, non-empty JSON value is required")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func Compare(left, right Artifact) (Comparison, error) {
	if err := VerifyArtifact(left); err != nil {
		return Comparison{}, fmt.Errorf("left artifact: %w", err)
	}
	if err := VerifyArtifact(right); err != nil {
		return Comparison{}, fmt.Errorf("right artifact: %w", err)
	}
	l, r := left.Manifest, right.Manifest
	c := Comparison{SchemaVersion: SchemaVersion, LeftRunID: l.RunID, RightRunID: r.RunID,
		SameRunIdentity:      l.RunID == r.RunID,
		SameDataset:          l.Spec.DatasetID == r.Spec.DatasetID && l.Spec.DatasetSHA256 == r.Spec.DatasetSHA256,
		SameApprovalEvidence: l.Spec.ApprovalSHA256 == r.Spec.ApprovalSHA256,
		SameStrategy:         l.Spec.StrategyName == r.Spec.StrategyName,
		SameStrategyConfig:   l.Spec.StrategyConfigSHA256 == r.Spec.StrategyConfigSHA256,
		SameMode:             l.Spec.Mode == r.Spec.Mode, SameCodeVersion: l.Spec.CodeVersion == r.Spec.CodeVersion,
		SameSessions: equalStrings(l.Spec.SessionDates, r.Spec.SessionDates),
		SameInputs:   equalInputs(l.Spec.Inputs, r.Spec.Inputs), SameResult: left.ResultSHA256 == right.ResultSHA256,
		ChangedDimensions: []string{},
		Limitations: []string{
			"SHA-256 verifies local byte integrity, not who supplied or authenticated the historical source",
			"matching run identity and result hashes support reproducibility checks but do not prove strategy validity or future performance",
			"reported attribution metrics are descriptive and depend on the simulator's stated cost, fill, and marking assumptions",
		}}
	if c.SameRunIdentity && c.SameResult {
		c.Outcome = "REPRODUCIBLE_MATCH"
	} else if c.SameRunIdentity {
		c.Outcome = "SAME_INPUTS_DIFFERENT_OUTPUT"
	} else {
		c.Outcome = "DIFFERENT_INPUTS_OR_CONFIGURATION"
	}
	if !c.SameDataset {
		c.ChangedDimensions = append(c.ChangedDimensions, "dataset")
	}
	if !c.SameApprovalEvidence {
		c.ChangedDimensions = append(c.ChangedDimensions, "approval_policy_or_evidence")
	}
	if !c.SameStrategy {
		c.ChangedDimensions = append(c.ChangedDimensions, "strategy")
	}
	if !c.SameStrategyConfig {
		c.ChangedDimensions = append(c.ChangedDimensions, "strategy_or_simulation_configuration")
	}
	if !c.SameMode {
		c.ChangedDimensions = append(c.ChangedDimensions, "mode")
	}
	if !c.SameCodeVersion {
		c.ChangedDimensions = append(c.ChangedDimensions, "code_version")
	}
	if !c.SameSessions {
		c.ChangedDimensions = append(c.ChangedDimensions, "session_dates")
	}
	if !c.SameInputs {
		c.ChangedDimensions = append(c.ChangedDimensions, "configuration_input_files")
	}
	if !c.SameResult {
		c.ChangedDimensions = append(c.ChangedDimensions, "result_evidence")
	}
	c.LeftSummary = extractSummary(left.Result)
	c.RightSummary = extractSummary(right.Result)
	if c.LeftSummary.Available && c.RightSummary.Available {
		c.MetricDelta = MetricDelta{Available: true,
			SessionCount:                c.RightSummary.SessionCount - c.LeftSummary.SessionCount,
			StartingCashPaise:           c.RightSummary.StartingCashPaise - c.LeftSummary.StartingCashPaise,
			DecisionCandidateCount:      c.RightSummary.DecisionCandidateCount - c.LeftSummary.DecisionCandidateCount,
			OrderCount:                  c.RightSummary.OrderCount - c.LeftSummary.OrderCount,
			FillCount:                   c.RightSummary.FillCount - c.LeftSummary.FillCount,
			CompletedTradeCount:         c.RightSummary.CompletedTradeCount - c.LeftSummary.CompletedTradeCount,
			RejectedOrderCount:          c.RightSummary.RejectedOrderCount - c.LeftSummary.RejectedOrderCount,
			EndingEquityPaise:           c.RightSummary.EndingEquityPaise - c.LeftSummary.EndingEquityPaise,
			NetEquityChangePaise:        c.RightSummary.NetEquityChangePaise - c.LeftSummary.NetEquityChangePaise,
			RealisedPnLPaise:            c.RightSummary.RealisedPnLPaise - c.LeftSummary.RealisedPnLPaise,
			UnrealisedPnLPaise:          c.RightSummary.UnrealisedPnLPaise - c.LeftSummary.UnrealisedPnLPaise,
			MaxDrawdownPercentagePoints: c.RightSummary.MaxDrawdownPercent - c.LeftSummary.MaxDrawdownPercent}
	}
	return c, nil
}

func WriteComparison(path string, comparison Comparison) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("comparison output path is required")
	}
	data, err := json.MarshalIndent(comparison, "", "  ")
	if err != nil {
		return err
	}
	return writeNewAtomic(path, append(data, '\n'))
}

func extractSummary(raw json.RawMessage) ResultSummary {
	var root struct {
		PaperSimulation struct {
			Attribution ResultSummary `json:"performance_attribution"`
		} `json:"paper_simulation"`
		Evaluation struct {
			PaperSimulation struct {
				Attribution ResultSummary `json:"performance_attribution"`
			} `json:"paper_simulation"`
		} `json:"evaluation"`
	}
	if json.Unmarshal(raw, &root) != nil {
		return ResultSummary{}
	}
	s := root.PaperSimulation.Attribution
	if s.SessionCount == 0 && s.MetricBasis == "" {
		s = root.Evaluation.PaperSimulation.Attribution
	}
	if s.SessionCount == 0 && s.StartingCashPaise == 0 && s.MetricBasis == "" {
		return ResultSummary{}
	}
	s.Available = true
	return s
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalInputs(a, b []InputFingerprint) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
