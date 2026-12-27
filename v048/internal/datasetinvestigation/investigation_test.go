package datasetinvestigation

import (
	"os"
	"path/filepath"
	"testing"
	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
)

func TestBuildReportsExactConflictValues(t *testing.T) {
	root := t.TempDir()
	a := source(t, root, "a.csv", "INFY,1d,2026-12-15T09:15:00+05:30,100,110,95,108,1000")
	b := source(t, root, "b.csv", "INFY,1d,2026-12-15T09:15:00+05:30,100,112,95,109,1000")
	pa := ingest(t, root, "a", a)
	pb := ingest(t, root, "b", b)
	r, e := Build(Config{Candidates: []Candidate{{Name: "base", DatasetPath: pa, SourcePath: a}, {Name: "alternate", DatasetPath: pb, SourcePath: b}}})
	if e != nil {
		t.Fatal(e)
	}
	if r.Summary.Conflicts != 1 || r.Summary.FieldsDiffering != 2 {
		t.Fatalf("summary=%+v", r.Summary)
	}
	c := r.Conflicts[0]
	if c.Instrument != "INFY" || c.Classification != "PRICE_FIELD_DIFFERENCE" || len(c.Differences) != 2 {
		t.Fatalf("conflict=%+v", c)
	}
	if c.Differences[0].Field != "high" || *c.Differences[0].LeftValue != 110 || *c.Differences[0].RightValue != 112 || *c.Differences[0].RightMinusLeft != 2 {
		t.Fatalf("high diff=%+v", c.Differences[0])
	}
	if c.Differences[1].Field != "close" || *c.Differences[1].RightMinusLeft != 1 {
		t.Fatalf("close diff=%+v", c.Differences[1])
	}
	if c.Conclusion == "" || r.InvestigationPolicy.DataMutation != "PROHIBITED" {
		t.Fatal("missing conservative investigation policy")
	}
}
func TestBuildBlocksTamperedDataset(t *testing.T) {
	root := t.TempDir()
	a := source(t, root, "a.csv", "INFY,1d,2026-12-15T09:15:00+05:30,100,110,95,108,1000")
	b := source(t, root, "b.csv", "INFY,1d,2026-12-15T09:15:00+05:30,100,112,95,109,1000")
	pa := ingest(t, root, "a", a)
	pb := ingest(t, root, "b", b)
	f := filepath.Join(pa, "candles.csv")
	d, e := os.ReadFile(f)
	if e != nil {
		t.Fatal(e)
	}
	d = append(d, '\n')
	if e = os.WriteFile(f, d, 0600); e != nil {
		t.Fatal(e)
	}
	r, e := Build(Config{Candidates: []Candidate{{Name: "tampered", DatasetPath: pa}, {Name: "valid", DatasetPath: pb}}})
	if e != nil {
		t.Fatal(e)
	}
	if r.Summary.BlockedDatasets != 1 || r.Summary.Conflicts != 0 {
		t.Fatalf("report=%+v", r.Summary)
	}
}
func TestWriteReportRefusesOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.json")
	r := Report{SchemaVersion: 1}
	if e := WriteReport(p, r); e != nil {
		t.Fatal(e)
	}
	if e := WriteReport(p, r); e == nil {
		t.Fatal("expected overwrite rejection")
	}
}
func source(t *testing.T, root, name, row string) string {
	t.Helper()
	p := filepath.Join(root, name)
	d := "instrument,interval,timestamp,open,high,low,close,volume\n" + row + "\n"
	if e := os.WriteFile(p, []byte(d), 0600); e != nil {
		t.Fatal(e)
	}
	return p
}
func ingest(t *testing.T, root, name, src string) string {
	t.Helper()
	p := filepath.Join(root, name)
	if _, e := ingestion.IngestCSV(ingestion.Config{SourcePath: src, DatasetPath: p, TimestampConvention: marketdata.TimestampAtStart}); e != nil {
		t.Fatal(e)
	}
	return p
}
