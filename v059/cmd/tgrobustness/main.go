// Command tgrobustness builds a controlled sensitivity report from immutable
// offline research run artifacts.
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"trading-gate-offline-data-proof/internal/reproducibility"
	"trading-gate-offline-data-proof/internal/robustness"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func main() {
	baselinePath := flag.String("baseline", "", "baseline immutable run artifact JSON")
	outputPath := flag.String("output", "", "new robustness report JSON")
	var scenarioArgs stringList
	flag.Var(&scenarioArgs, "scenario", "configuration variation LABEL=RUN_ARTIFACT_JSON (repeatable)")
	flag.Parse()
	if strings.TrimSpace(*baselinePath) == "" || strings.TrimSpace(*outputPath) == "" || len(scenarioArgs) == 0 {
		log.Fatal("--baseline, at least one --scenario LABEL=RUN_ARTIFACT_JSON, and --output are required")
	}

	baseline, err := reproducibility.ReadArtifact(*baselinePath)
	if err != nil {
		log.Fatalf("read baseline artifact: %v", err)
	}
	variants := make([]robustness.NamedArtifact, 0, len(scenarioArgs))
	for _, raw := range scenarioArgs {
		label, path, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(label) == "" || strings.TrimSpace(path) == "" {
			log.Fatalf("invalid --scenario %q; expected LABEL=RUN_ARTIFACT_JSON", raw)
		}
		artifact, readErr := reproducibility.ReadArtifact(strings.TrimSpace(path))
		if readErr != nil {
			log.Fatalf("read scenario %q artifact: %v", strings.TrimSpace(label), readErr)
		}
		variants = append(variants, robustness.NamedArtifact{Label: strings.TrimSpace(label), Artifact: artifact})
	}
	report, err := robustness.BuildReport(baseline, variants)
	if err != nil {
		log.Fatal(err)
	}
	if err := robustness.WriteReport(*outputPath, report); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Robustness report: %s | scenarios=%d | status=%s\n", *outputPath, len(report.Scenarios), report.Status)
	fmt.Printf("Baseline run: %s\n", report.Baseline.RunID)
	fmt.Printf("Sensitivity dimension: %s\n", report.ComparisonDimension)
	fmt.Printf("Net-equity-change range (paise): min=%d median=%d max=%d\n", report.MetricRanges.NetEquityChange.Minimum, report.MetricRanges.NetEquityChange.Median, report.MetricRanges.NetEquityChange.Maximum)
	fmt.Printf("Maximum observed drawdown range (%%): min=%.4f median=%.4f max=%.4f\n", report.MetricRanges.MaximumDrawdown.Minimum, report.MetricRanges.MaximumDrawdown.Median, report.MetricRanges.MaximumDrawdown.Maximum)
	fmt.Printf("Report SHA-256: %s\n", report.ReportSHA256)
	fmt.Println("DESCRIPTIVE OFFLINE RESEARCH ONLY — no configuration ranking, recommendation, broker connection, or orders.")
}
