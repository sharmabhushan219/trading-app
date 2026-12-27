// tgstockquality produces offline per-instrument historical-data quality reports.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
	"trading-gate-offline-data-proof/internal/stockquality"
)

func main() {
	input := flag.String("input", "testdata/stock_backtest_daily_fixture.csv", "daily candle CSV")
	calPath := flag.String("calendar", "", "optional explicit session calendar JSON")
	provPath := flag.String("provenance", "", "optional caller-declared provenance JSON keyed by instrument")
	output := flag.String("output", "output/research/data-quality.json", "output JSON")
	min := flag.Int("minimum-daily-bars", 200, "minimum daily bars required for configured depth status")
	flag.Parse()
	rows, q, e := marketdata.ReadCSV(*input)
	if e != nil {
		log.Fatal(e)
	}
	if len(q.Issues) > 0 {
		log.Fatalf("input has %d CSV quality issue(s)", len(q.Issues))
	}
	var cal *sessioncalendar.Calendar
	if *calPath != "" {
		cal, e = sessioncalendar.LoadJSON(*calPath)
		if e != nil {
			log.Fatal(e)
		}
	}
	provenance := map[string]stockquality.Provenance{}
	if *provPath != "" {
		b, err := os.ReadFile(*provPath)
		if err != nil {
			log.Fatal(err)
		}
		if err = json.Unmarshal(b, &provenance); err != nil {
			log.Fatal(err)
		}
	}
	report, e := stockquality.Assess(rows, cal, provenance, stockquality.Config{MinimumDailyBars: *min})
	if e != nil {
		log.Fatal(e)
	}
	if d := filepath.Dir(*output); d != "." {
		if e = os.MkdirAll(d, 0750); e != nil {
			log.Fatal(e)
		}
	}
	b, e := json.MarshalIndent(report, "", "  ")
	if e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile(*output, append(b, '\n'), 0600); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("Historical data quality: BUILT | instruments=%d\n", report.InstrumentCount)
	for _, a := range report.Assessments {
		fmt.Printf("%s | depth=%s | calendar=%s | provenance=%s | eligibility=%s\n", a.Instrument, a.HistoricalDepthStatus, a.CalendarStatus, a.ProvenanceStatus, a.StrategyEligibility)
	}
	fmt.Printf("Report: %s\n", *output)
	fmt.Println("OFFLINE HISTORICAL DATA QUALITY ONLY — no broker connection, credentials, or orders.")
}
