// Command tgacceptance runs the end-to-end offline acceptance profile against
// the bundled synthetic fixtures. It writes a new evidence bundle and refuses
// to overwrite an existing dataset or report.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"path/filepath"

	"trading-gate-offline-data-proof/internal/acceptance"
)

func main() {
	source := flag.String("source", "testdata/stock_backtest_daily_fixture.csv", "local synthetic daily CSV used for ingestion and approval-gate checks")
	coverage := flag.String("coverage-input", "testdata/complete_intraday_candles.csv", "local synthetic intraday CSV used for calendar coverage checks")
	calendar := flag.String("calendar", "testdata/session_calendar_fixture.json", "explicit synthetic exchange-calendar JSON")
	outputDir := flag.String("output-dir", "output/acceptance/v053-run-001", "new output directory for the acceptance evidence bundle")
	minimum := flag.Int("minimum-daily-bars", 200, "per-instrument daily-bar approval threshold")
	flag.Parse()

	report, err := acceptance.Run(context.Background(), acceptance.Config{
		SourcePath: *source, CoveragePath: *coverage, CalendarPath: *calendar,
		OutputDir: *outputDir, MinimumDailyBars: *minimum,
	})
	if err != nil {
		log.Fatal(err)
	}
	output := filepath.Join(*outputDir, "acceptance-report.json")
	if err := acceptance.WriteReport(output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Offline acceptance: %s | checks=%d | pipeline=%s | coverage=%s\n", report.Status, len(report.Checks), report.PipelineStatus, report.CoverageStatus)
	for _, check := range report.Checks {
		fmt.Printf("%s | %s | %s\n", check.Status, check.Name, check.Detail)
	}
	fmt.Printf("Consolidated status: %s | strategy validation: NOT_ESTABLISHED\n", report.ConsolidatedStatus)
	fmt.Printf("Acceptance report: %s\n", output)
	fmt.Printf("Acceptance report SHA-256: %s\n", report.ReportSHA256)
	fmt.Println("OFFLINE / SYNTHETIC / PAPER-ONLY — no broker connections, credentials, live feeds, derivatives, or external orders.")
}
