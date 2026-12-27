package papersimulation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveReportAtRefusesToOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	first := Report{Status: "FIRST"}
	if err := SaveReportAt(path, first); err != nil {
		t.Fatalf("SaveReportAt(first): %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveReportAt(path, Report{Status: "SECOND"}); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("SaveReportAt(second) error = %v, want overwrite refusal", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("existing report changed after rejected overwrite\nbefore: %s\nafter: %s", before, after)
	}
}

func TestSaveMultiSessionReportAtRefusesToOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi-session.json")
	if err := SaveMultiSessionReportAt(path, MultiSessionReport{Status: "FIRST"}); err != nil {
		t.Fatalf("SaveMultiSessionReportAt(first): %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveMultiSessionReportAt(path, MultiSessionReport{Status: "SECOND"}); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("SaveMultiSessionReportAt(second) error = %v, want overwrite refusal", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("existing multi-session report changed after rejected overwrite\nbefore: %s\nafter: %s", before, after)
	}
}

func TestSaveReportUsesDistinctPathsForRapidRuns(t *testing.T) {
	directory := t.TempDir()
	first, err := SaveReport(directory, Report{Status: "FIRST"})
	if err != nil {
		t.Fatalf("SaveReport(first): %v", err)
	}
	second, err := SaveReport(directory, Report{Status: "SECOND"})
	if err != nil {
		t.Fatalf("SaveReport(second): %v", err)
	}
	if first == second {
		t.Fatalf("rapid report runs reused the same path %q", first)
	}
	for _, path := range []string{first, second} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected report %q: %v", path, err)
		}
	}
}

func TestSavedReportUsesPrivateFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private.json")
	if err := SaveReportAt(path, Report{Status: "PRIVATE"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got&0o077 != 0 {
		t.Fatalf("report permissions = %o, group/other access should be absent", got)
	}
}
