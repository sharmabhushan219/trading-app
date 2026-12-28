package researchbinding

import (
	"strings"
	"testing"
	"time"
)

func validEvidence() Evidence {
	start := time.Date(2026, 12, 18, 3, 45, 0, 0, time.UTC)
	end := start.Add(15 * time.Minute)
	normalized := strings.Repeat("a", 64)
	source := strings.Repeat("b", 64)
	return Evidence{
		RunID: "sha256:" + strings.Repeat("c", 64), ArtifactSHA256: strings.Repeat("d", 64),
		ResultSHA256: strings.Repeat("e", 64), ArtifactDatasetID: "sha256:" + normalized,
		ArtifactDatasetSHA256: normalized, ManifestSHA256: strings.Repeat("2", 64), ManifestDatasetID: "sha256:" + normalized,
		ManifestDatasetSHA256: normalized, ManifestSourceSHA256: source,
		ManifestInstruments: []string{"NIFTY50"}, ManifestIntervals: []string{"15m"},
		ManifestFirstTimestamp: &start, ManifestLastTimestamp: &end,
		RegisteredDatasetID: 12, RegisteredDatasetKey: strings.Repeat("f", 64),
		RegisteredStatus: "REGISTERED", RegisteredProvider: "offline-csv-test",
		RegisteredInstrument: "NIFTY50", RegisteredInterval: "15m", RegisteredSourceSHA256: source,
		RegisteredCoverageStart: start, RegisteredCoverageEnd: end,
		StrategyName: "paper-test", StrategyConfigSHA256: strings.Repeat("1", 64),
		Mode: "OFFLINE_HISTORICAL_PAPER_SIMULATION", CodeVersion: "0.62",
	}
}

func TestBuildCreatesExactCrossLayerBinding(t *testing.T) {
	binding, err := Build(validEvidence())
	if err != nil {
		t.Fatal(err)
	}
	if binding.RegisteredDatasetID != 12 || binding.Instrument != "NIFTY50" || binding.Interval != "15m" {
		t.Fatalf("unexpected binding: %+v", binding)
	}
}

func TestBuildRejectsSourceChecksumMismatch(t *testing.T) {
	e := validEvidence()
	e.RegisteredSourceSHA256 = strings.Repeat("9", 64)
	if _, err := Build(e); err == nil {
		t.Fatal("source checksum mismatch was accepted")
	}
}

func TestBuildRejectsNormalizedDatasetMismatch(t *testing.T) {
	e := validEvidence()
	e.ManifestDatasetSHA256 = strings.Repeat("9", 64)
	if _, err := Build(e); err == nil {
		t.Fatal("normalized dataset mismatch was accepted")
	}
}

func TestBuildRejectsUnregisteredInstrumentOrInterval(t *testing.T) {
	e := validEvidence()
	e.RegisteredInstrument = "INFY"
	if _, err := Build(e); err == nil {
		t.Fatal("unlisted instrument was accepted")
	}
	e = validEvidence()
	e.RegisteredInterval = "1d"
	if _, err := Build(e); err == nil {
		t.Fatal("unlisted interval was accepted")
	}
}

func TestBuildRejectsCoverageOutsideManifest(t *testing.T) {
	e := validEvidence()
	tooLate := e.ManifestLastTimestamp.Add(time.Minute)
	e.RegisteredCoverageEnd = tooLate
	if _, err := Build(e); err == nil {
		t.Fatal("coverage outside manifest was accepted")
	}
}

func TestBuildRejectsQuarantinedDataset(t *testing.T) {
	e := validEvidence()
	e.RegisteredStatus = "QUARANTINED"
	if _, err := Build(e); err == nil {
		t.Fatal("quarantined dataset was accepted")
	}
}
