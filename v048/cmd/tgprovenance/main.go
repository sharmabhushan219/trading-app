// tgprovenance verifies local dataset hashes and reproducibility metadata.
package main

import (
	"flag"
	"fmt"
	"log"
	"trading-gate-offline-data-proof/internal/datasetprovenance"
)

func main() {
	dataset := flag.String("dataset", "output/datasets/sample", "local normalized dataset directory")
	source := flag.String("source", "", "optional original local source file to compare against source_sha256")
	output := flag.String("output", "output/research/provenance-audit.json", "new audit report path (must not exist)")
	flag.Parse()
	report, err := datasetprovenance.Verify(*dataset, *source)
	if err != nil {
		log.Fatal(err)
	}
	if err := datasetprovenance.WriteReport(*output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Dataset provenance: %s | source_check=%s | rows=%d\n", report.Integrity, report.SourceCheck, report.VerifiedRows)
	fmt.Printf("Report: %s\n", *output)
	fmt.Println("LOCAL HASH VERIFICATION ONLY — hashes are not signatures; no broker connection, credentials, or orders.")
	if report.Integrity != "PASS" {
		log.Fatal("dataset integrity verification failed")
	}
}
