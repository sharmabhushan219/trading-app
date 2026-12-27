// tgdatacertify creates an offline historical-data quality assessment.
package main

import (
	"flag"
	"fmt"
	"log"

	"trading-gate-offline-data-proof/internal/datacertification"
)

func main() {
	dataset := flag.String("dataset", "", "immutable local dataset directory")
	source := flag.String("source", "", "optional original source file for byte-hash comparison")
	calendar := flag.String("calendar", "", "optional explicit exchange-session calendar JSON")
	minimum := flag.Int("minimum-daily-bars", 200, "configured minimum daily bars per instrument")
	output := flag.String("output", "output/research/data-quality-certification.json", "new JSON report path")
	flag.Parse()
	if *dataset == "" {
		log.Fatal("--dataset is required")
	}
	report, err := datacertification.Build(datacertification.Config{DatasetPath: *dataset, SourcePath: *source, CalendarPath: *calendar, MinimumDailyBars: *minimum})
	if err != nil {
		log.Fatal(err)
	}
	if err := datacertification.WriteReport(*output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Data quality certification: %s | integrity=%s | calendar=%s | instruments=%d | series=%d\n", report.CertificationStatus, report.IntegrityStatus, report.CalendarStatus, report.InstrumentCount, report.SeriesCount)
	fmt.Printf("Research eligibility: %s | corporate actions: %s / adjusted prices: %s\n", report.ResearchEligibility, report.CorporateActions.Status, report.CorporateActions.AdjustedPriceStatus)
	fmt.Printf("Report: %s\nReport SHA-256: %s\n", *output, report.ReportSHA256)
	fmt.Println("QUALITY EVIDENCE ONLY — does not grant research approval or establish strategy validity; offline local data only, no broker connections, credentials, or orders.")
}
