// tgresearchapproval evaluates local dataset candidates for exploratory
// research eligibility. It does not alter or select candle data.
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"trading-gate-offline-data-proof/internal/researchapproval"
)

type pairs []string

func (p *pairs) String() string     { return strings.Join(*p, ",") }
func (p *pairs) Set(v string) error { *p = append(*p, v); return nil }

func parsePair(value string) (string, string, error) {
	name, path, ok := strings.Cut(value, "=")
	name, path = strings.TrimSpace(name), strings.TrimSpace(path)
	if !ok || name == "" || path == "" {
		return "", "", fmt.Errorf("expected name=path, got %q", value)
	}
	return name, path, nil
}

func main() {
	var datasets, sources pairs
	flag.Var(&datasets, "dataset", "dataset candidate name=directory (repeatable)")
	flag.Var(&sources, "source", "original source name=file (repeatable; required for each dataset)")
	reviews := flag.String("reviews", "", "optional v0.42 append-only review JSONL log")
	minimum := flag.Int("minimum-daily-bars", 200, "minimum daily bars required for every instrument")
	output := flag.String("output", "output/research/approval-v043.json", "new JSON approval report path")
	flag.Parse()
	if len(datasets) == 0 {
		log.Fatal("at least one --dataset name=directory is required")
	}
	if len(sources) != len(datasets) {
		log.Fatal("provide exactly one --source name=file for every --dataset")
	}
	if *minimum <= 0 {
		log.Fatal("--minimum-daily-bars must be greater than zero")
	}

	sourceByName := map[string]string{}
	for _, item := range sources {
		name, path, err := parsePair(item)
		if err != nil {
			log.Fatal(err)
		}
		if _, exists := sourceByName[name]; exists {
			log.Fatalf("duplicate source name %q", name)
		}
		sourceByName[name] = path
	}
	cfg := researchapproval.Config{ReviewLogPath: *reviews, MinimumDailyBars: *minimum}
	for _, item := range datasets {
		name, path, err := parsePair(item)
		if err != nil {
			log.Fatal(err)
		}
		source, ok := sourceByName[name]
		if !ok {
			log.Fatalf("missing --source %s=...", name)
		}
		cfg.Candidates = append(cfg.Candidates, researchapproval.Candidate{Name: name, DatasetPath: path, SourcePath: source})
	}
	report, err := researchapproval.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := researchapproval.WriteReport(*output, report); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Research approval: BUILT | datasets=%d | approved=%d | blocked=%d | conflicts=%d\n", len(report.Datasets), report.ApprovedDatasets, report.BlockedDatasets, len(report.Conflicts))
	for _, d := range report.Datasets {
		fmt.Printf("%s | %s | daily_rows=%d | instruments=%d | reasons=%d\n", d.Name, d.Status, d.DailyRows, d.InstrumentCount, len(d.Reasons))
	}
	for _, c := range report.Conflicts {
		fmt.Printf("%s | %s | review=%s | disposition=%s\n", c.ConflictID, c.Instrument, c.ReviewOutcome, c.Disposition)
	}
	fmt.Printf("Report: %s\n", *output)
	fmt.Println("RESEARCH ELIGIBILITY ONLY — no candle values were changed, merged, or automatically selected; strict strategy validation remains NOT_ESTABLISHED.")
}
