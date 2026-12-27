// tgdatasetcompare compares verified local historical datasets. It does not
// merge candles, select a preferred source, or contact external services.
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"trading-gate-offline-data-proof/internal/datasetcompare"
)

type pairsFlag []string

func (p *pairsFlag) String() string { return strings.Join(*p, ",") }
func (p *pairsFlag) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("value must not be empty")
	}
	*p = append(*p, value)
	return nil
}

func parsePair(value string) (string, string, error) {
	name, path, ok := strings.Cut(value, "=")
	name, path = strings.TrimSpace(name), strings.TrimSpace(path)
	if !ok || name == "" || path == "" {
		return "", "", fmt.Errorf("expected name=path, got %q", value)
	}
	return name, path, nil
}

func main() {
	var datasets, sources pairsFlag
	flag.Var(&datasets, "dataset", "dataset candidate as name=directory (repeat at least twice)")
	flag.Var(&sources, "source", "optional original source as name=file for hash comparison (repeatable)")
	output := flag.String("output", "output/research/dataset-comparison.json", "new comparison report path")
	flag.Parse()
	if len(datasets) < 2 {
		log.Fatal("provide at least two --dataset name=directory arguments")
	}

	sourceByName := make(map[string]string, len(sources))
	for _, raw := range sources {
		name, path, err := parsePair(raw)
		if err != nil {
			log.Fatal(err)
		}
		if _, exists := sourceByName[name]; exists {
			log.Fatalf("duplicate --source name %q", name)
		}
		sourceByName[name] = path
	}
	candidates := make([]datasetcompare.Candidate, 0, len(datasets))
	for _, raw := range datasets {
		name, path, err := parsePair(raw)
		if err != nil {
			log.Fatal(err)
		}
		candidates = append(candidates, datasetcompare.Candidate{Name: name, DatasetPath: path, SourcePath: sourceByName[name]})
	}
	for name := range sourceByName {
		found := false
		for _, candidate := range candidates {
			if candidate.Name == name {
				found = true
				break
			}
		}
		if !found {
			log.Fatalf("--source references unknown dataset name %q", name)
		}
	}

	report, err := datasetcompare.Build(datasetcompare.Config{Candidates: candidates})
	if err != nil {
		log.Fatal(err)
	}
	if err := datasetcompare.WriteReport(*output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Dataset comparison: BUILT | datasets=%d | pairwise_comparisons=%d\n", len(report.Datasets), len(report.Comparisons))
	for _, pair := range report.Comparisons {
		fmt.Printf("%s vs %s | shared=%d | identical=%d | conflicts=%d | same_source_bytes=%t\n", pair.Left, pair.Right, pair.Summary.SharedTimestamps, pair.Summary.IdenticalOverlaps, pair.Summary.ConflictingOverlaps, pair.SameManifestedSourceSHA256)
	}
	fmt.Printf("Report: %s\n", *output)
	fmt.Println("COMPARISON EVIDENCE ONLY — no automatic selection, no merging, no broker connection, credentials, or orders.")
}
