// tgconflictinvestigate reports exact differences between verified local datasets.
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"
	"trading-gate-offline-data-proof/internal/datasetinvestigation"
)

type pairs []string

func (p *pairs) String() string { return strings.Join(*p, ",") }
func (p *pairs) Set(v string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("empty value")
	}
	*p = append(*p, v)
	return nil
}
func parse(v string) (string, string, error) {
	n, p, ok := strings.Cut(v, "=")
	n = strings.TrimSpace(n)
	p = strings.TrimSpace(p)
	if !ok || n == "" || p == "" {
		return "", "", fmt.Errorf("expected name=path, got %q", v)
	}
	return n, p, nil
}
func main() {
	var ds, ss pairs
	flag.Var(&ds, "dataset", "dataset as name=directory (repeat at least twice)")
	flag.Var(&ss, "source", "optional source file as name=file")
	out := flag.String("output", "output/research/conflict-investigation.json", "new report path")
	flag.Parse()
	if len(ds) < 2 {
		log.Fatal("provide at least two --dataset name=directory arguments")
	}
	sources := map[string]string{}
	for _, v := range ss {
		n, p, e := parse(v)
		if e != nil {
			log.Fatal(e)
		}
		if _, ok := sources[n]; ok {
			log.Fatalf("duplicate source name %q", n)
		}
		sources[n] = p
	}
	cs := []datasetinvestigation.Candidate{}
	for _, v := range ds {
		n, p, e := parse(v)
		if e != nil {
			log.Fatal(e)
		}
		cs = append(cs, datasetinvestigation.Candidate{Name: n, DatasetPath: p, SourcePath: sources[n]})
	}
	r, e := datasetinvestigation.Build(datasetinvestigation.Config{Candidates: cs})
	if e != nil {
		log.Fatal(e)
	}
	if e = datasetinvestigation.WriteReport(*out, r); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("Conflict investigation: BUILT | datasets=%d | conflicts=%d | differing_fields=%d\n", r.Summary.Datasets, r.Summary.Conflicts, r.Summary.FieldsDiffering)
	for _, c := range r.Conflicts {
		fmt.Printf("%s %s %s | %s vs %s | fields=%d | %s\n", c.Instrument, c.Interval, c.Timestamp.Format("2006-01-02"), c.LeftDataset, c.RightDataset, len(c.Differences), c.Classification)
	}
	fmt.Printf("Report: %s\n", *out)
	fmt.Println("INVESTIGATION EVIDENCE ONLY — conflicts remain unresolved; no data is changed or selected.")
}
