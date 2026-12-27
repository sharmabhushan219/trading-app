package reproducibility

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validSpec() RunSpec {
	return RunSpec{DatasetID: "sha256:dataset-a", DatasetSHA256: strings.Repeat("a", 64), ApprovalSHA256: strings.Repeat("c", 64),
		StrategyName: "stock-ath-breakout-1510", StrategyConfigSHA256: strings.Repeat("b", 64),
		Mode: "OFFLINE_HISTORICAL_MULTI_SESSION_PAPER_SIMULATION", CodeVersion: "0.50",
		SessionDates: []string{"2026-12-18", "2026-12-21"}, Inputs: []InputFingerprint{
			{Role: "weekly_history", SHA256: strings.Repeat("e", 64)},
			{Role: "daily_history", SHA256: strings.Repeat("d", 64)},
			{Role: "monthly_history", SHA256: strings.Repeat("f", 64)},
			{Role: "instrument_master", SHA256: strings.Repeat("c", 64)},
		}}
}

func TestRunIdentityStableAcrossCreationTimesAndInputOrder(t *testing.T) {
	spec := validSpec()
	first, err := BuildManifest(spec, time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(spec.Inputs)-1; i < j; i, j = i+1, j-1 {
		spec.Inputs[i], spec.Inputs[j] = spec.Inputs[j], spec.Inputs[i]
	}
	second, err := BuildManifest(spec, time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if first.RunID != second.RunID {
		t.Fatalf("creation time/input ordering changed run ID: %s != %s", first.RunID, second.RunID)
	}
	if err := VerifyManifest(first); err != nil {
		t.Fatal(err)
	}
}

func TestBuildManifestRejectsInvalidIdentity(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*RunSpec)
	}{
		{"bad dataset hash", func(s *RunSpec) { s.DatasetSHA256 = "bad" }},
		{"bad strategy hash", func(s *RunSpec) { s.StrategyConfigSHA256 = "bad" }},
		{"bad approval hash", func(s *RunSpec) { s.ApprovalSHA256 = "bad" }},
		{"unordered sessions", func(s *RunSpec) { s.SessionDates = []string{"2026-12-21", "2026-12-18"} }},
		{"duplicate input role", func(s *RunSpec) { s.Inputs = append(s.Inputs, s.Inputs[0]) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := validSpec()
			tc.mutate(&spec)
			if _, err := BuildManifest(spec, time.Now()); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestArtifactCanonicalizationRoundTripAndNoOverwrite(t *testing.T) {
	manifest, err := BuildManifest(validSpec(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	first, err := BuildArtifact(manifest, json.RawMessage(`{"z":2,"paper_simulation":{"performance_attribution":{"session_count":2,"decision_candidate_count":3,"order_count":2,"fill_count":1,"completed_trade_count":0,"rejected_order_count":1,"starting_cash_paise":10000,"ending_equity_paise":9900,"net_equity_change_paise":-100,"realised_pnl_paise":0,"unrealised_pnl_paise":-100,"max_drawdown_percent":1.5,"metric_basis":"marked equity"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildArtifact(manifest, json.RawMessage(`{ "paper_simulation" : {"performance_attribution":{"session_count":2,"decision_candidate_count":3,"order_count":2,"fill_count":1,"completed_trade_count":0,"rejected_order_count":1,"starting_cash_paise":10000,"ending_equity_paise":9900,"net_equity_change_paise":-100,"realised_pnl_paise":0,"unrealised_pnl_paise":-100,"max_drawdown_percent":1.5,"metric_basis":"marked equity"}}, "z":2 }`))
	if err != nil {
		t.Fatal(err)
	}
	if first.ResultSHA256 != second.ResultSHA256 {
		t.Fatal("JSON whitespace or object-key ordering changed canonical result hash")
	}
	path := filepath.Join(t.TempDir(), "run.json")
	if err := WriteArtifact(path, first); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadArtifact(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.RunID != manifest.RunID || loaded.ResultSHA256 != first.ResultSHA256 {
		t.Fatal("round-trip artifact changed identity or result hash")
	}
	if err := WriteArtifact(path, first); err == nil {
		t.Fatal("expected immutable no-overwrite behavior")
	}
}

func TestArtifactTamperingIsDetected(t *testing.T) {
	manifest, err := BuildManifest(validSpec(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := BuildArtifact(manifest, json.RawMessage(`{"result":"original"}`))
	if err != nil {
		t.Fatal(err)
	}
	artifact.Result = json.RawMessage(`{"result":"tampered"}`)
	if err := VerifyArtifact(artifact); err == nil {
		t.Fatal("expected result tampering to be detected")
	}
	artifact, err = BuildArtifact(manifest, json.RawMessage(`{"result":"original"}`))
	if err != nil {
		t.Fatal(err)
	}
	artifact.Manifest.Spec.DatasetSHA256 = strings.Repeat("9", 64)
	if err := VerifyArtifact(artifact); err == nil {
		t.Fatal("expected manifest tampering to be detected")
	}
}

func TestCompareDistinguishesReproducibleAndNondeterministicResults(t *testing.T) {
	manifest, err := BuildManifest(validSpec(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	left, err := BuildArtifact(manifest, json.RawMessage(`{"paper_simulation":{"performance_attribution":{"session_count":2,"decision_candidate_count":1,"order_count":1,"fill_count":1,"completed_trade_count":0,"rejected_order_count":0,"starting_cash_paise":10000,"ending_equity_paise":10100,"net_equity_change_paise":100,"realised_pnl_paise":0,"unrealised_pnl_paise":100,"max_drawdown_percent":0.0,"metric_basis":"marked equity"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := BuildArtifact(manifest, left.Result)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Compare(left, repeat)
	if err != nil {
		t.Fatal(err)
	}
	if c.Outcome != "REPRODUCIBLE_MATCH" || !c.SameRunIdentity || !c.SameResult || !c.MetricDelta.Available {
		t.Fatalf("unexpected identical comparison: %+v", c)
	}
	different, err := BuildArtifact(manifest, json.RawMessage(`{"paper_simulation":{"performance_attribution":{"session_count":2,"decision_candidate_count":2,"order_count":2,"fill_count":1,"completed_trade_count":0,"rejected_order_count":1,"starting_cash_paise":10000,"ending_equity_paise":9900,"net_equity_change_paise":-100,"realised_pnl_paise":0,"unrealised_pnl_paise":-100,"max_drawdown_percent":1.0,"metric_basis":"marked equity"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	c, err = Compare(left, different)
	if err != nil {
		t.Fatal(err)
	}
	if c.Outcome != "SAME_INPUTS_DIFFERENT_OUTPUT" || !c.SameRunIdentity || c.SameResult || c.MetricDelta.NetEquityChangePaise != -200 {
		t.Fatalf("unexpected nondeterminism comparison: %+v", c)
	}
}

func TestCompareDetectsDifferentDataset(t *testing.T) {
	leftSpec := validSpec()
	rightSpec := validSpec()
	rightSpec.DatasetID = "sha256:dataset-b"
	rightSpec.DatasetSHA256 = strings.Repeat("9", 64)
	leftManifest, err := BuildManifest(leftSpec, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rightManifest, err := BuildManifest(rightSpec, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	left, err := BuildArtifact(leftManifest, json.RawMessage(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	right, err := BuildArtifact(rightManifest, json.RawMessage(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Compare(left, right)
	if err != nil {
		t.Fatal(err)
	}
	if c.Outcome != "DIFFERENT_INPUTS_OR_CONFIGURATION" || c.SameDataset || len(c.ChangedDimensions) == 0 {
		t.Fatalf("unexpected changed-input comparison: %+v", c)
	}
}

func TestApprovalEvidenceParticipatesInRunIdentity(t *testing.T) {
	leftSpec := validSpec()
	rightSpec := validSpec()
	rightSpec.ApprovalSHA256 = strings.Repeat("8", 64)
	leftManifest, err := BuildManifest(leftSpec, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rightManifest, err := BuildManifest(rightSpec, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	left, err := BuildArtifact(leftManifest, json.RawMessage(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	right, err := BuildArtifact(rightManifest, json.RawMessage(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Compare(left, right)
	if err != nil {
		t.Fatal(err)
	}
	if c.SameDataset == false || c.SameApprovalEvidence || c.SameRunIdentity || !strings.Contains(strings.Join(c.ChangedDimensions, ","), "approval_policy_or_evidence") {
		t.Fatalf("approval evidence did not participate in identity: %+v", c)
	}
}

func TestFingerprintJSONIgnoresWhitespaceAndObjectKeyOrder(t *testing.T) {
	a, err := FingerprintJSON(json.RawMessage(`{"a":1,"b":{"x":2,"y":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := FingerprintJSON(json.RawMessage(`{ "b" : { "y":3, "x":2 }, "a":1 }`))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("canonical JSON fingerprints differ: %s != %s", a, b)
	}
}

func TestReadArtifactRejectsMalformedJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte(`{"manifest":`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadArtifact(path); err == nil {
		t.Fatal("expected malformed JSON error")
	}
}
