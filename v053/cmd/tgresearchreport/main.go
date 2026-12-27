// Command tgresearchreport consolidates approval, coverage, immutable-run,
// comparison, and robustness evidence into one sealed offline report.
package main

import (
	"flag"
	"fmt"
	"log"

	"trading-gate-offline-data-proof/internal/researchreport"
)

func main() {
	pipeline := flag.String("pipeline", "", "required research-pipeline report JSON")
	coverage := flag.String("coverage", "", "optional v0.49 coverage-audit report JSON")
	run := flag.String("run", "", "optional verified v0.50 immutable run artifact JSON")
	robustness := flag.String("robustness", "", "optional v0.51 robustness report JSON; requires --run")
	comparison := flag.String("comparison", "", "optional v0.50 run-comparison report JSON; requires --run")
	output := flag.String("output", "", "new consolidated report JSON; existing files are never overwritten")
	flag.Parse()
	if *pipeline == "" || *output == "" {
		log.Fatal("--pipeline and --output are required")
	}
	report, err := researchreport.Build(researchreport.Config{
		PipelinePath: *pipeline, CoveragePath: *coverage, RunPath: *run,
		RobustnessPath: *robustness, ComparisonPath: *comparison,
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := researchreport.WriteReport(*output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Consolidated research report: %s | status=%s | validation=%s\n", *output, report.Status, report.Validation)
	fmt.Printf("Selected dataset: %s | approval=%s | evaluation=%s\n", report.PipelineData.SelectedDataset, report.PipelineData.Approval.SelectedStatus, report.PipelineData.EvaluationStatus)
	if report.Coverage != nil {
		fmt.Printf("Coverage: %s | series=%d | complete=%d | incomplete=%d | issues=%d\n", report.Coverage.Status, report.Coverage.SeriesCount, report.Coverage.CompleteSeries, report.Coverage.IncompleteSeries, report.Coverage.IssueCount)
	}
	if report.Run.Available {
		fmt.Printf("Run: %s | fills=%d | net_equity_change_paise=%d\n", report.Run.RunID, report.Run.Metrics.FillCount, report.Run.Metrics.NetEquityChangePaise)
	}
	if report.Robustness.Available {
		fmt.Printf("Robustness: %s | scenarios=%d\n", report.Robustness.Status, report.Robustness.ScenarioCount)
	}
	fmt.Printf("Report SHA-256: %s\n", report.ReportSHA256)
	fmt.Println("DESCRIPTIVE OFFLINE RESEARCH EVIDENCE ONLY — no strategy validation, recommendations, broker connections, credentials, live data, derivatives, or orders.")
}
