package acceptance

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func fixturePath(name string) string {
	return filepath.Join("..", "..", "testdata", name)
}

func TestRunEndToEndOfflineAcceptance(t *testing.T) {
	out := filepath.Join(t.TempDir(), "acceptance-run")
	report, err := Run(context.Background(), Config{
		SourcePath:   fixturePath("stock_backtest_daily_fixture.csv"),
		CoveragePath: fixturePath("complete_intraday_candles.csv"),
		CalendarPath: fixturePath("session_calendar_fixture.json"),
		OutputDir:    out, MinimumDailyBars: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(report); err != nil {
		t.Fatal(err)
	}
	if len(report.Checks) != 9 {
		t.Fatalf("expected 9 acceptance checks, got %d", len(report.Checks))
	}
	path := filepath.Join(out, "acceptance-report.json")
	if err := WriteReport(path, report); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadReport(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ReportSHA256 != report.ReportSHA256 {
		t.Fatal("acceptance report digest changed after write/read")
	}
	if err := WriteReport(path, report); err == nil {
		t.Fatal("expected acceptance report no-overwrite guard")
	}
	for _, name := range []string{"reports/pipeline.json", "reports/coverage.json", "reports/consolidated.json", "checks/tampered-dataset/candles.csv"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Fatalf("expected acceptance artifact %s: %v", name, err)
		}
	}
}

func TestRunRefusesExistingDatasetEvidence(t *testing.T) {
	out := t.TempDir()
	dataset := filepath.Join(out, "datasets", "acceptance-fixture")
	if err := os.MkdirAll(dataset, 0750); err != nil {
		t.Fatal(err)
	}
	_, err := Run(context.Background(), Config{
		SourcePath:   fixturePath("stock_backtest_daily_fixture.csv"),
		CoveragePath: fixturePath("complete_intraday_candles.csv"),
		CalendarPath: fixturePath("session_calendar_fixture.json"),
		OutputDir:    out, MinimumDailyBars: 200,
	})
	if err == nil {
		t.Fatal("expected refusal to reuse existing immutable dataset destination")
	}
}

func TestRunRequiresAllInputs(t *testing.T) {
	_, err := Run(context.Background(), Config{OutputDir: t.TempDir()})
	if err == nil {
		t.Fatal("expected required input validation")
	}
}
