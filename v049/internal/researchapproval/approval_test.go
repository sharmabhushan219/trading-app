package researchapproval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/conflictreview"
	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func TestConflictBlocksBothWithoutExactReview(t *testing.T) {
	root := t.TempDir()
	a, b := makePair(t, root)
	ingestPair(t, a, b)
	r, err := Build(Config{Candidates: []Candidate{a, b}, MinimumDailyBars: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.BlockedDatasets != 2 || len(r.Conflicts) != 1 {
		t.Fatalf("report=%+v", r)
	}
	if r.Conflicts[0].ReviewOutcome != "UNREVIEWED" {
		t.Fatalf("conflict=%+v", r.Conflicts[0])
	}
}

func TestExactReviewSupportsOnlyNamedDataset(t *testing.T) {
	root := t.TempDir()
	a, b := makePair(t, root)
	pa, pb := ingestPair(t, a, b)
	ts := time.Date(2026, 12, 15, 9, 15, 0, 0, time.FixedZone("IST", 5*3600+1800))
	logPath := filepath.Join(root, "reviews.jsonl")
	_, err := conflictreview.Append(logPath, conflictreview.Review{
		ConflictID:    ConflictID("base", "alternate", "INFY", "1d", ts),
		LeftDatasetID: pa.Manifest.DatasetID, RightDatasetID: pb.Manifest.DatasetID,
		Instrument: "INFY", Interval: "1d", Timestamp: ts,
		Outcome:          conflictreview.OutcomeLeftSupported,
		EvidenceExamined: "Synthetic test evidence records the left-side disposition.",
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(Config{Candidates: []Candidate{a, b}, ReviewLogPath: logPath, MinimumDailyBars: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.Datasets[0].Status != StatusApproved {
		t.Fatalf("left dataset not approved: %+v", r.Datasets[0])
	}
	if r.Datasets[1].Status != StatusBlocked {
		t.Fatalf("right dataset should be blocked: %+v", r.Datasets[1])
	}
	if r.Conflicts[0].Disposition != "LEFT_DATASET_SUPPORTED" {
		t.Fatalf("conflict=%+v", r.Conflicts[0])
	}
}

func TestReviewForDifferentDatasetIDDoesNotMatch(t *testing.T) {
	root := t.TempDir()
	a, b := makePair(t, root)
	pa, pb := ingestPair(t, a, b)
	ts := time.Date(2026, 12, 15, 9, 15, 0, 0, time.FixedZone("IST", 5*3600+1800))
	logPath := filepath.Join(root, "reviews.jsonl")
	_, err := conflictreview.Append(logPath, conflictreview.Review{
		ConflictID:    ConflictID("base", "alternate", "INFY", "1d", ts),
		LeftDatasetID: "sha256:stale", RightDatasetID: pb.Manifest.DatasetID,
		Instrument: "INFY", Interval: "1d", Timestamp: ts,
		Outcome: conflictreview.OutcomeLeftSupported, EvidenceExamined: "Old dataset version review.",
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(Config{Candidates: []Candidate{a, b}, ReviewLogPath: logPath, MinimumDailyBars: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.Conflicts[0].ReviewOutcome != "UNREVIEWED" || r.BlockedDatasets != 2 {
		t.Fatalf("stale review was accepted: %+v", r)
	}
	_ = pa
}

func TestInsufficientDailyHistoryBlocks(t *testing.T) {
	root := t.TempDir()
	a, _ := makePair(t, root)
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: a.SourcePath, DatasetPath: a.DatasetPath, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}
	r, err := Build(Config{Candidates: []Candidate{a}, MinimumDailyBars: 2})
	if err != nil {
		t.Fatal(err)
	}
	if r.Datasets[0].Status != StatusBlocked || r.Datasets[0].MinimumBarsMet {
		t.Fatalf("dataset=%+v", r.Datasets[0])
	}
}

func TestWriteReportRefusesOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "approval.json")
	r := Report{SchemaVersion: 1}
	if err := WriteReport(p, r); err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(p, r); err == nil {
		t.Fatal("expected overwrite rejection")
	}
}

func ingestPair(t *testing.T, a, b Candidate) (ingestion.Result, ingestion.Result) {
	t.Helper()
	pa, err := ingestion.IngestCSV(ingestion.Config{SourcePath: a.SourcePath, DatasetPath: a.DatasetPath, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	pb, err := ingestion.IngestCSV(ingestion.Config{SourcePath: b.SourcePath, DatasetPath: b.DatasetPath, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	return pa, pb
}

func makePair(t *testing.T, root string) (Candidate, Candidate) {
	t.Helper()
	aSrc := filepath.Join(root, "base.csv")
	bSrc := filepath.Join(root, "alternate.csv")
	header := "instrument,interval,timestamp,open,high,low,close,volume\n"
	rowA := "INFY,1d,2026-12-15T09:15:00+05:30,100,110,95,108,1000\n"
	rowB := "INFY,1d,2026-12-15T09:15:00+05:30,100,112,95,109,1000\n"
	if err := os.WriteFile(aSrc, []byte(header+rowA), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bSrc, []byte(header+rowB), 0600); err != nil {
		t.Fatal(err)
	}
	return Candidate{Name: "base", DatasetPath: filepath.Join(root, "base-data"), SourcePath: aSrc}, Candidate{Name: "alternate", DatasetPath: filepath.Join(root, "alternate-data"), SourcePath: bSrc}
}

func TestTamperedReviewLogBlocksApprovalBuild(t *testing.T) {
	root := t.TempDir()
	a, b := makePair(t, root)
	pa, pb := ingestPair(t, a, b)
	ts := time.Date(2026, 12, 15, 9, 15, 0, 0, time.FixedZone("IST", 5*3600+1800))
	logPath := filepath.Join(root, "reviews.jsonl")
	_, err := conflictreview.Append(logPath, conflictreview.Review{
		ConflictID:    ConflictID("base", "alternate", "INFY", "1d", ts),
		LeftDatasetID: pa.Manifest.DatasetID, RightDatasetID: pb.Manifest.DatasetID,
		Instrument: "INFY", Interval: "1d", Timestamp: ts,
		Outcome: conflictreview.OutcomeUnresolved, EvidenceExamined: "Synthetic evidence note.",
	})
	if err != nil {
		t.Fatal(err)
	}
	logBytes, errRead := os.ReadFile(logPath)
	if errRead != nil {
		t.Fatal(errRead)
	}
	if err = os.WriteFile(logPath, []byte(strings.Replace(string(logBytes), "UNRESOLVED", "LEFT_SOURCE_SUPPORTED", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Build(Config{Candidates: []Candidate{a, b}, ReviewLogPath: logPath, MinimumDailyBars: 1}); err == nil {
		t.Fatal("expected invalid review chain to block approval build")
	}
}
