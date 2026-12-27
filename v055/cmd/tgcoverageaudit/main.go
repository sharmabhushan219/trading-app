// tgcoverageaudit audits candle coverage against an explicit offline exchange calendar.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"trading-gate-offline-data-proof/internal/coverageaudit"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

func main() {
	input := flag.String("input", "", "normalized candle CSV")
	calendar := flag.String("calendar", "", "explicit exchange calendar JSON")
	output := flag.String("output", "output/research/coverage-audit.json", "report JSON output")
	flag.Parse()
	if *input == "" || *calendar == "" {
		log.Fatal("--input and --calendar are required")
	}
	rows, q, e := marketdata.ReadCSV(*input)
	if e != nil {
		log.Fatal(e)
	}
	if len(q.Issues) > 0 {
		log.Fatalf("input has %d parsing/validation issue(s); refusing partial audit", len(q.Issues))
	}
	cal, e := sessioncalendar.LoadJSON(*calendar)
	if e != nil {
		log.Fatal(e)
	}
	r, e := coverageaudit.Audit(rows, coverageaudit.Config{Calendar: cal})
	if e != nil {
		log.Fatal(e)
	}
	if d := filepath.Dir(*output); d != "." {
		if e = os.MkdirAll(d, 0750); e != nil {
			log.Fatal(e)
		}
	}
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile(*output, append(b, '\n'), 0600); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("Coverage audit: BUILT | instruments=%d | series=%d | issues=%d\n", r.Instruments, r.SeriesCount, r.IssueCount)
	for _, s := range r.Series {
		fmt.Printf("%s | %s | observed=%d | expected=%d | missing=%d | unexpected=%d | %s\n", s.Instrument, s.Interval, s.Observed, s.Expected, s.Missing, s.Unexpected, s.Status)
	}
	fmt.Printf("Report: %s\n", *output)
	fmt.Println("OFFLINE DATA COVERAGE AUDIT ONLY — no broker connections, credentials, or orders.")
}
