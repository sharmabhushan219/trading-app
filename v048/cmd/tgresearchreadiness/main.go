// tgresearchreadiness consolidates offline dataset integrity and historical quality evidence.
package main

import (
	"flag"
	"fmt"
	"log"

	"trading-gate-offline-data-proof/internal/researchreadiness"
)

func main() {
	dataset := flag.String("dataset", "", "verified local dataset directory")
	source := flag.String("source", "", "optional original local source file for hash comparison")
	calendar := flag.String("calendar", "", "optional explicit exchange-session calendar JSON")
	minimum := flag.Int("minimum-daily-bars", 200, "configured minimum daily bars for depth assessment")
	output := flag.String("output", "output/research/readiness.json", "new consolidated evidence report path")
	flag.Parse()
	report, err := researchreadiness.Build(researchreadiness.Config{DatasetPath: *dataset, SourcePath: *source, CalendarPath: *calendar, MinimumDailyBars: *minimum})
	if err != nil {
		log.Fatal(err)
	}
	if err := researchreadiness.WriteReport(*output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Research evidence: %s | integrity=%s | instruments=%d | daily_rows=%d\n", report.ResearchReadiness, report.IntegrityStatus, report.InstrumentCount, report.DailyRows)
	fmt.Printf("Report: %s\n", *output)
	fmt.Println("EXPLORATORY OFFLINE RESEARCH ONLY — strict strategy validation is separate; no broker connection, credentials, or orders.")
}
