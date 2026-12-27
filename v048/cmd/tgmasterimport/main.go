package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instrumentimport"
	"trading-gate-offline-data-proof/internal/instruments"
)

func main() {
	provider := flag.String("provider", "", "source format: angelone or zerodha")
	input := flag.String("input", "", "path to a local instrument-master file")
	output := flag.String("output", "output/normalized-instrument-master.csv", "normalized Trading Gate CSV output")
	defaultUnderlying := flag.String("default-underlying", "", "explicit underlying for option rows whose source name is blank")
	timezone := flag.String("timezone", "Asia/Kolkata", "exchange timezone")
	reportPath := flag.String("report-json", "output/instrument-import-report.json", "JSON report output")
	flag.Parse()

	if strings.TrimSpace(*input) == "" {
		fail("--input is required")
	}
	loc, err := time.LoadLocation(*timezone)
	if err != nil {
		fail("load timezone: %v", err)
	}
	options := instrumentimport.Options{Provider: *provider, Location: loc, DefaultUnderlying: *defaultUnderlying}

	var master *instruments.Master
	var report instrumentimport.Report
	switch strings.ToLower(strings.TrimSpace(*provider)) {
	case "angelone":
		options.Provider = "angel_one"
		loaded, importedReport, err := instrumentimport.LoadAngelOneJSON(*input, options)
		if err != nil {
			fail("import Angel One master: %v", err)
		}
		master, report = loaded, importedReport
	case "zerodha":
		options.Provider = "zerodha"
		loaded, importedReport, err := instrumentimport.LoadZerodhaCSV(*input, options)
		if err != nil {
			fail("import Zerodha master: %v", err)
		}
		master, report = loaded, importedReport
	default:
		fail("unsupported provider %q (use angelone or zerodha)", *provider)
	}
	if err := instrumentimport.WriteNormalizedCSV(*output, master); err != nil {
		fail("write normalized master: %v", err)
	}

	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fail("marshal import report: %v", err)
	}
	if err := os.MkdirAll(directory(*reportPath), 0755); err != nil {
		fail("create report directory: %v", err)
	}
	if err := os.WriteFile(*reportPath, encoded, 0600); err != nil {
		fail("write import report: %v", err)
	}

	fmt.Printf("Offline instrument import: %s\n", report.Provider)
	fmt.Printf("Source: %s\nRows read: %d\nImported: %d\nSkipped unsupported: %d\n", report.Source, report.RowsRead, report.Imported, report.SkippedUnsupported)
	fmt.Printf("Normalized master: %s\nImport report: %s\n", *output, *reportPath)
	fmt.Println("Offline file import only; no network, credentials, quotes, or orders are used.")
}

func directory(path string) string {
	idx := strings.LastIndexAny(path, "/\\")
	if idx < 0 {
		return "."
	}
	if idx == 0 {
		return path[:1]
	}
	return path[:idx]
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
