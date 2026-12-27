// Command tgruncompare verifies and compares two immutable offline run artifacts.
package main

import (
	"flag"
	"fmt"
	"log"

	"trading-gate-offline-data-proof/internal/reproducibility"
)

func main() {
	leftPath := flag.String("left", "", "left run artifact JSON")
	rightPath := flag.String("right", "", "right run artifact JSON")
	outputPath := flag.String("output", "", "new comparison report JSON")
	flag.Parse()
	if *leftPath == "" || *rightPath == "" || *outputPath == "" {
		log.Fatal("--left, --right, and --output are required")
	}
	left, err := reproducibility.ReadArtifact(*leftPath)
	if err != nil {
		log.Fatalf("read left artifact: %v", err)
	}
	right, err := reproducibility.ReadArtifact(*rightPath)
	if err != nil {
		log.Fatalf("read right artifact: %v", err)
	}
	comparison, err := reproducibility.Compare(left, right)
	if err != nil {
		log.Fatal(err)
	}
	if err := reproducibility.WriteComparison(*outputPath, comparison); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Run comparison: %s | same_run_identity=%t | same_result=%t\n", comparison.Outcome, comparison.SameRunIdentity, comparison.SameResult)
	fmt.Printf("Same dataset=%t strategy_config=%t sessions=%t inputs=%t\n", comparison.SameDataset, comparison.SameStrategyConfig, comparison.SameSessions, comparison.SameInputs)
	fmt.Printf("Comparison: %s\n", *outputPath)
	fmt.Println("Comparison is descriptive research evidence, not a prediction or strategy recommendation.")
}
