package datasetcompare

import (
	"os"
	"path/filepath"
	"testing"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func TestBuildComparesCoverageAndConflictingCandles(t *testing.T) {
	root := t.TempDir()
	leftSource := writeSource(t, root, "left.csv", []string{
		"RELIANCE,1d,2026-12-14T09:15:00+05:30,100,110,90,105,1000",
		"RELIANCE,1d,2026-12-15T09:15:00+05:30,105,112,101,110,1200",
	})
	rightSource := writeSource(t, root, "right.csv", []string{
		"RELIANCE,1d,2026-12-14T09:15:00+05:30,100,110,90,104,1000",
		"RELIANCE,1d,2026-12-15T09:15:00+05:30,105,112,101,110,1200",
		"RELIANCE,1d,2026-12-16T09:15:00+05:30,110,115,108,113,1400",
	})
	leftPath := ingestFixture(t, root, "left-dataset", leftSource)
	rightPath := ingestFixture(t, root, "right-dataset", rightSource)

	report, err := Build(Config{Candidates: []Candidate{
		{Name: "left", DatasetPath: leftPath, SourcePath: leftSource},
		{Name: "right", DatasetPath: rightPath, SourcePath: rightSource},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if report.Selection.AutomaticSelection != "NONE" || report.Selection.DatasetMerging != "DISABLED" {
		t.Fatalf("selection/merging policy was not conservative: %+v", report.Selection)
	}
	if len(report.Datasets) != 2 || len(report.Comparisons) != 1 {
		t.Fatalf("unexpected report sizes: datasets=%d comparisons=%d", len(report.Datasets), len(report.Comparisons))
	}
	pair := report.Comparisons[0]
	if pair.ComparisonStatus != "COMPARABLE" {
		t.Fatalf("comparison status=%s", pair.ComparisonStatus)
	}
	if pair.Summary.SharedTimestamps != 2 || pair.Summary.LeftOnlyTimestamps != 0 || pair.Summary.RightOnlyTimestamps != 1 || pair.Summary.IdenticalOverlaps != 1 || pair.Summary.ConflictingOverlaps != 1 {
		t.Fatalf("unexpected overlap totals: %+v", pair.Summary)
	}
	if pair.Summary.ConflictingOverlaps != 1 {
		t.Fatalf("expected one conflict, got %+v", pair.Summary)
	}
	if len(pair.Series) != 1 || pair.Series[0].RangeRelation != "RIGHT_RANGE_WIDER" {
		t.Fatalf("unexpected range comparison: %+v", pair.Series)
	}
	if len(pair.Series[0].ConflictSamples) != 1 {
		t.Fatalf("expected one conflict sample: %+v", pair.Series[0].ConflictSamples)
	}
	fields := pair.Series[0].ConflictSamples[0].DifferingFields
	if len(fields) != 1 || fields[0] != "close" {
		t.Fatalf("unexpected differing fields: %v", fields)
	}
	if report.Datasets[0].SourceCheck != "MATCH" || report.Datasets[1].SourceCheck != "MATCH" {
		t.Fatalf("source hashes should match fixture files: %q %q", report.Datasets[0].SourceCheck, report.Datasets[1].SourceCheck)
	}
}

func TestBuildBlocksTamperedDatasetButReportsCandidate(t *testing.T) {
	root := t.TempDir()
	sourceA := writeSource(t, root, "a.csv", []string{"INFY,1d,2026-12-14T09:15:00+05:30,100,110,90,105,100"})
	sourceB := writeSource(t, root, "b.csv", []string{"INFY,1d,2026-12-14T09:15:00+05:30,100,110,90,105,100"})
	datasetA := ingestFixture(t, root, "a-dataset", sourceA)
	datasetB := ingestFixture(t, root, "b-dataset", sourceB)
	dataPath := filepath.Join(datasetA, "candles.csv")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\n")...)
	if err := os.WriteFile(dataPath, data, 0600); err != nil {
		t.Fatal(err)
	}

	report, err := Build(Config{Candidates: []Candidate{
		{Name: "tampered", DatasetPath: datasetA},
		{Name: "valid", DatasetPath: datasetB},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if report.Datasets[0].IntegrityStatus == "PASS" {
		t.Fatal("tampered dataset must not pass integrity")
	}
	if report.Datasets[0].ComparisonStatus != "BLOCKED_INTEGRITY" {
		t.Fatalf("candidate status=%s", report.Datasets[0].ComparisonStatus)
	}
	if report.Comparisons[0].ComparisonStatus != "BLOCKED_INTEGRITY" {
		t.Fatalf("pair status=%s", report.Comparisons[0].ComparisonStatus)
	}
	if len(report.Comparisons[0].Series) != 0 {
		t.Fatal("blocked pair must not compare candle content")
	}
}

func TestBuildDetectsSameDatasetAndManifestedSourceHash(t *testing.T) {
	root := t.TempDir()
	source := writeSource(t, root, "source.csv", []string{"TCS,1d,2026-12-14T09:15:00+05:30,100,110,90,105,100"})
	dataset := ingestFixture(t, root, "dataset", source)
	report, err := Build(Config{Candidates: []Candidate{
		{Name: "copy-a", DatasetPath: dataset},
		{Name: "copy-b", DatasetPath: dataset},
	}})
	if err != nil {
		t.Fatal(err)
	}
	pair := report.Comparisons[0]
	if !pair.SameDataset || !pair.SameManifestedSourceSHA256 {
		t.Fatalf("same dataset/source hash not detected: %+v", pair)
	}
	if pair.Summary.SharedTimestamps != 1 || pair.Summary.IdenticalOverlaps != 1 || pair.Summary.ConflictingOverlaps != 0 {
		t.Fatalf("unexpected identical comparison: %+v", pair.Summary)
	}
}

func TestBuildRequiresTwoDistinctCandidateNames(t *testing.T) {
	_, err := Build(Config{Candidates: []Candidate{{Name: "same", DatasetPath: "a"}, {Name: "same", DatasetPath: "b"}}})
	if err == nil {
		t.Fatal("expected duplicate candidate name to fail")
	}
}

func TestWriteReportRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	report := Report{SchemaVersion: 1, Limitations: []string{}}
	if err := WriteReport(path, report); err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(path, report); err == nil {
		t.Fatal("expected overwrite to fail")
	}
}

func writeSource(t *testing.T, root, name string, rows []string) string {
	t.Helper()
	path := filepath.Join(root, name)
	content := "instrument,interval,timestamp,open,high,low,close,volume\n"
	for _, row := range rows {
		content += row + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func ingestFixture(t *testing.T, root, name, source string) string {
	t.Helper()
	path := filepath.Join(root, name)
	_, err := ingestion.IngestCSV(ingestion.Config{SourcePath: source, DatasetPath: path, TimestampConvention: marketdata.TimestampAtStart})
	if err != nil {
		t.Fatal(err)
	}
	return path
}
