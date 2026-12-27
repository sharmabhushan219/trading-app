package researchpipeline

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"trading-gate-offline-data-proof/internal/ingestion"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/researchapproval"
)

func TestBlockedDatasetNeverReachesEvaluator(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source.csv")
	ds := filepath.Join(root, "dataset")
	data := "instrument,interval,timestamp,open,high,low,close,volume\nINFY,1d,2026-12-15T09:15:00+05:30,100,110,95,108,1000\n"
	if err := os.WriteFile(src, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: src, DatasetPath: ds, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}
	called := false
	report, err := Run(context.Background(), Config{SelectedDataset: "candidate", Approval: researchapproval.Config{Candidates: []researchapproval.Candidate{{Name: "candidate", DatasetPath: ds, SourcePath: src}}, MinimumDailyBars: 200}, Evaluator: func(context.Context, researchapproval.DatasetDecision) (json.RawMessage, error) {
		called = true
		return json.RawMessage(`{}`), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("evaluator was called for blocked dataset")
	}
	if report.Status != StatusBlocked || report.EvaluationStatus != "NOT_STARTED" {
		t.Fatalf("report=%+v", report)
	}
}

func TestApprovedDatasetInvokesEvaluatorOnce(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source.csv")
	ds := filepath.Join(root, "dataset")
	var data = "instrument,interval,timestamp,open,high,low,close,volume\n"
	for i := 0; i < 3; i++ {
		data += "INFY,1d,2026-12-15T09:15:00+05:30,100,110,95,108,1000\n"
		break
	}
	if err := os.WriteFile(src, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ingestion.IngestCSV(ingestion.Config{SourcePath: src, DatasetPath: ds, TimestampConvention: marketdata.TimestampAtStart}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	report, err := Run(context.Background(), Config{SelectedDataset: "candidate", Approval: researchapproval.Config{Candidates: []researchapproval.Candidate{{Name: "candidate", DatasetPath: ds, SourcePath: src}}, MinimumDailyBars: 1}, Evaluator: func(_ context.Context, d researchapproval.DatasetDecision) (json.RawMessage, error) {
		calls++
		if d.Status != researchapproval.StatusApproved {
			t.Fatalf("decision=%+v", d)
		}
		return json.RawMessage(`{"events":0,"mode":"synthetic-test"}`), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || report.Status != StatusEvaluated || report.EvaluationStatus != "COMPLETED" {
		t.Fatalf("calls=%d report=%+v", calls, report)
	}
}
